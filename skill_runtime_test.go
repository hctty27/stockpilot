package main

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestLoadSkillRegistryAndCustomOverride(t *testing.T) {
	dir := t.TempDir()
	override := `name: bull_trend
version: "2.0.0"
display_name: 自定义趋势策略
description: 自定义覆盖内置策略的测试定义。
category: trend
enabled: true
user_invocable: true
default_active: true
default_router: true
default_priority: 1
market_regimes: [trending_up]
required_evidence: [daily_bars, technical]
aliases: [自定义趋势]
instructions: |
  只使用输入的证据，不生成交易指令。
`
	if err := os.WriteFile(filepath.Join(dir, "bull_trend.yaml"), []byte(override), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "invalid.yaml"), []byte("name: [broken"), 0600); err != nil {
		t.Fatal(err)
	}
	registry, diagnostics, err := loadSkillRegistry(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(registry.List()) != 20 {
		t.Fatalf("expected 20 registered skills, got %d", len(registry.List()))
	}
	skill, ok := registry.Get("bull_trend")
	if !ok || skill.DisplayName != "自定义趋势策略" || skill.Version != "2.0.0" {
		t.Fatalf("custom skill did not override built-in: %+v", skill)
	}
	if len(diagnostics) != 1 || diagnostics[0].Reason != "custom_skill_invalid" {
		t.Fatalf("unexpected custom skill diagnostics: %+v", diagnostics)
	}
}

func TestSkillRouterRegimeAndExplicitAlias(t *testing.T) {
	registry, _, err := loadSkillRegistry("")
	if err != nil {
		t.Fatal(err)
	}
	selected, diagnostics := registry.Router().Select(SkillRouteRequest{Regime: "trending_up", MaxCount: 4})
	if len(diagnostics) != 0 || len(selected) != 4 {
		t.Fatalf("unexpected route: selected=%v diagnostics=%v", selected, diagnostics)
	}
	if selected[0].Name != "bull_trend" || selected[1].Name != "turtle_donchian" {
		t.Fatalf("unexpected priority order: %+v", selected)
	}
	explicit, diagnostics := registry.Router().Select(SkillRouteRequest{
		RequestedIDs: []string{"唐奇安通道", "missing_skill"}, MaxCount: 4,
	})
	if len(explicit) != 1 || explicit[0].Name != "turtle_donchian" || len(diagnostics) != 1 {
		t.Fatalf("explicit route failed: %+v %+v", explicit, diagnostics)
	}
}

func TestParseSkillAgentOpinionStrictValidation(t *testing.T) {
	registry, _, err := loadSkillRegistry("")
	if err != nil {
		t.Fatal(err)
	}
	skill, _ := registry.Get("bull_trend")
	good := `{"skill_id":"bull_trend","signal":"strong_buy","confidence":0.82,"summary":"趋势与量能支持顺势观察。","evidence":["MA5 高于 MA10"],"risks":["短线波动仍需关注"]}`
	opinion, err := parseSkillAgentOpinion(good, skill)
	if err != nil || opinion.Signal != "strong_buy" || opinion.Confidence != 0.82 {
		t.Fatalf("valid opinion rejected: %+v %v", opinion, err)
	}
	for _, raw := range []string{
		good + `{}`,
		strings.Replace(good, `"confidence":0.82`, `"confidence":1.2`, 1),
		strings.Replace(good, `"signal":"strong_buy"`, `"signal":"maybe"`, 1),
		strings.Replace(good, `"summary":"趋势与量能支持顺势观察。"`, `"summary":"趋势与量能支持顺势观察。","extra":true`, 1),
	} {
		if _, err := parseSkillAgentOpinion(raw, skill); err == nil {
			t.Fatalf("invalid opinion accepted: %s", raw)
		}
	}
	if err := validateSkillOpinion(SkillOpinion{
		SkillID: "bull_trend", Signal: "buy", Confidence: math.NaN(), Summary: "bad",
	}); err == nil {
		t.Fatal("NaN confidence accepted")
	}
}

func TestSynthesizeSkillOpinionsConsensusAndConflict(t *testing.T) {
	aligned := synthesizeSkillOpinions([]SkillOpinion{
		{SkillID: "skill_a", Signal: "strong_buy", Confidence: .8, Summary: "a"},
		{SkillID: "skill_b", Signal: "buy", Confidence: .9, Summary: "b"},
		{SkillID: "skill_c", Signal: "hold", Confidence: .4, Summary: "c"},
	}, 3, 0)
	if aligned.Status != "ready" || aligned.FinalSignal != "buy" || aligned.ConsensusLevel != "high" || aligned.ValidCount != 3 {
		t.Fatalf("unexpected aligned synthesis: %+v", aligned)
	}
	conflict := synthesizeSkillOpinions([]SkillOpinion{
		{SkillID: "skill_a", Signal: "strong_buy", Confidence: .8, Summary: "a"},
		{SkillID: "skill_b", Signal: "buy", Confidence: .7, Summary: "b"},
		{SkillID: "skill_c", Signal: "strong_sell", Confidence: .9, Summary: "c"},
	}, 3, 0)
	if conflict.Status != "conflict" || conflict.FinalSignal != "hold" || conflict.ConflictSeverity != "high" || conflict.ConsensusLevel != "low" {
		t.Fatalf("high conflict was not isolated: %+v", conflict)
	}
	insufficient := synthesizeSkillOpinions([]SkillOpinion{
		{SkillID: "skill_a", Signal: "buy", Confidence: 0, Summary: "a"},
	}, 2, 1)
	if insufficient.Status != "insufficient" || insufficient.FinalSignal != "hold" || insufficient.Confidence != 0 {
		t.Fatalf("insufficient evidence was not fail-closed: %+v", insufficient)
	}
}

func TestRunSkillReviewConcurrencyAndOrdering(t *testing.T) {
	t.Setenv("AGENT_SKILL_DIR", "")
	t.Setenv("AGENT_SKILL_MAX", "4")
	t.Setenv("AGENT_SKILL_CONCURRENCY", "2")
	t.Setenv("AGENT_SKILL_AGENT_TIMEOUT_S", "5")

	report := decisionFixture()
	report.Stock = Stock{Code: "600000", Name: "测试股票"}
	report.Decision = &DecisionDashboard{
		Technical: &TechnicalContext{},
		QuantFactors: &QuantFactorResult{SufficientData: true, QuantRegime: "trending_bullish"},
		RiskLevel: "常规波动提示",
		Risks: []string{},
		Missing: []string{},
	}
	report.Market = &MarketContext{Indices: []MarketQuote{{Code: "000001", Change: numptr(1)}}}

	var active, peak atomic.Int32
	caller := func(ctx context.Context, _ AIConfig, task SkillTask) (SkillOpinion, error) {
		current := active.Add(1)
		defer active.Add(-1)
		for {
			old := peak.Load()
			if old >= current || peak.CompareAndSwap(old, current) {
				break
			}
		}
		select {
		case <-ctx.Done():
			return SkillOpinion{}, ctx.Err()
		case <-time.After(10 * time.Millisecond):
		}
		return SkillOpinion{
			SkillID: task.Skill.Name, Signal: "buy", Confidence: .8,
			Summary: "证据支持顺势观察。", Evidence: []string{"量价条件满足"},
			Risks: []string{"仍需观察后续交易日"},
		}, nil
	}
	trace := runSkillReview(context.Background(), report, AIConfig{Model: "test"}, caller)
	if len(trace.SelectedIDs) != 4 || trace.Completed != 4 || trace.Failed != 0 || peak.Load() > 2 || peak.Load() < 2 {
		t.Fatalf("unexpected runtime trace: %+v peak=%d", trace, peak.Load())
	}
	if trace.Stages[0].SkillID != "bull_trend" || trace.Stages[1].SkillID != "turtle_donchian" {
		t.Fatalf("execution results lost route order: %+v", trace.Stages)
	}
	if trace.Synthesis == nil || trace.Synthesis.Status != "ready" || trace.Synthesis.FinalSignal != "buy" {
		t.Fatalf("unexpected synthesis: %+v", trace.Synthesis)
	}
}

func TestRunSkillReviewMissingEvidenceDoesNotCallModel(t *testing.T) {
	t.Setenv("AGENT_SKILL_DIR", "")
	report := decisionFixture()
	report.Decision = &DecisionDashboard{QuantFactors: &QuantFactorResult{SufficientData: false}}
	var calls atomic.Int32
	trace := runSkillReview(context.Background(), report, AIConfig{}, func(context.Context, AIConfig, SkillTask) (SkillOpinion, error) {
		calls.Add(1)
		return SkillOpinion{}, errors.New("must not be called")
	})
	if calls.Load() != 0 || trace.Completed != 0 || trace.Failed == 0 || trace.Synthesis == nil || trace.Synthesis.Status != "insufficient" {
		t.Fatalf("missing evidence did not fail closed: %+v calls=%d", trace, calls.Load())
	}
}

func TestCallSkillAgentUsesScopedEvidenceAndStrictOutput(t *testing.T) {
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer test-key" {
			t.Errorf("unexpected authorization header")
		}
		var request map[string]any
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			t.Errorf("decode request: %v", err)
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		messages, ok := request["messages"].([]any)
		if !ok || len(messages) != 2 {
			t.Errorf("unexpected messages: %#v", request["messages"])
		}
		user := messages[1].(map[string]any)["content"].(string)
		if !strings.Contains(user, `"code":"600000"`) || strings.Contains(user, "position_context") {
			t.Errorf("unexpected or over-scoped evidence: %s", user)
		}
		calls.Add(1)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"choices":[{"finish_reason":"stop","message":{"content":"{\"skill_id\":\"bull_trend\",\"signal\":\"buy\",\"confidence\":0.75,\"summary\":\"趋势条件支持观察。\",\"evidence\":[\"均线结构有效\"],\"risks\":[\"注意波动\"]}"}}]}`))
	}))
	defer server.Close()

	registry, _, err := loadSkillRegistry("")
	if err != nil {
		t.Fatal(err)
	}
	skill, _ := registry.Get("bull_trend")
	opinion, err := callSkillAgent(context.Background(), AIConfig{
		BaseURL: server.URL, Model: "test-model", APIKey: "test-key",
	}, SkillTask{Skill: skill, Data: map[string]any{
		"stock": Stock{Code: "600000", Name: "测试股票"},
	}})
	if err != nil || calls.Load() != 1 || opinion.Signal != "buy" {
		t.Fatalf("Skill call failed: %+v %v calls=%d", opinion, err, calls.Load())
	}
}

func TestBuiltinSkillCatalogAndExplicitRouting(t *testing.T) {
	registry, diagnostics, err := loadSkillRegistry("")
	if err != nil || len(diagnostics) != 0 {
		t.Fatalf("registry: %v %v", err, diagnostics)
	}
	ids := []string{"bottom_volume", "box_oscillation", "chan_theory", "dragon_head", "emotion_cycle", "event_driven", "expectation_repricing", "growth_quality", "hot_theme", "ma_golden_cross", "momentum_quality", "one_yang_three_yin", "shrink_pullback", "volume_breakout", "wave_theory", "bull_trend", "turtle_donchian", "bollinger_squeeze", "rsi_mean_reversion", "vcp_breakout"}
	if len(registry.List()) != len(ids) {
		t.Fatalf("catalog size: %d", len(registry.List()))
	}
	for _, id := range ids {
		selected, diags := registry.Router().Select(SkillRouteRequest{RequestedIDs: []string{id}, MaxCount: 1})
		if len(diags) != 0 || len(selected) != 1 || selected[0].Name != id {
			t.Fatalf("unroutable built-in %s: %v %v", id, selected, diags)
		}
	}
	t.Setenv("AGENT_SKILL_DIR", "")
	t.Setenv("AGENT_SKILL_IDS", " ma_golden_cross, ,unknown_skill ")
	t.Setenv("AGENT_SKILL_MAX", "4")
	trace := runSkillReview(context.Background(), Report{}, AIConfig{}, func(context.Context, AIConfig, SkillTask) (SkillOpinion, error) {
		t.Fatal("missing evidence must not call model")
		return SkillOpinion{}, nil
	})
	if len(trace.SelectedIDs) != 1 || trace.SelectedIDs[0] != "ma_golden_cross" || trace.Failed != 1 {
		t.Fatalf("explicit routing not applied: %+v", trace)
	}
	found := false
	for _, d := range trace.Diagnostics {
		if d.Reason == "unknown_requested_skill" { found = true }
	}
	if !found { t.Fatal("unknown skill diagnostic missing") }
}
