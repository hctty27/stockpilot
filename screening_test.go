package main

import (
	"encoding/json"
	"math"
	"path/filepath"
	"testing"
	"time"
)

func screeningTestRow(values map[string]any) map[string]json.RawMessage {
	raw, _ := json.Marshal(values)
	var row map[string]json.RawMessage
	_ = json.Unmarshal(raw, &row)
	return row
}

func screeningTestCandidate(code string, amount float64) screeningSnapshotCandidate {
	return screeningSnapshotCandidate{
		Stock: Stock{Code: code, Name: "测试股票"},
		Price: 10, ChangePct: 1, AmountCNY: amount,
	}
}

func TestScreeningSnapshotHardFilters(t *testing.T) {
	base := map[string]any{
		"f12": "600000", "f14": "浦发银行", "f2": 10.1, "f18": 10.0,
		"f3": 1.0, "f6": 100000000.0, "f8": 4.0, "f9": 8.0,
		"f20": 10000000000.0, "f23": 1.0,
	}
	candidate, reason := screeningSnapshotFromRow(screeningTestRow(base), 50000000)
	if reason != "" || candidate.Stock.Code != "600000" || candidate.AmountCNY != 100000000 {
		t.Fatalf("valid candidate rejected: %+v %s", candidate, reason)
	}
	st := map[string]any{}
	for k, v := range base {
		st[k] = v
	}
	st["f14"] = "*ST 示例"
	if _, reason = screeningSnapshotFromRow(screeningTestRow(st), 50000000); reason != "st_or_delisted" {
		t.Fatalf("ST filter reason = %q", reason)
	}
	beijing := map[string]any{}
	for k, v := range base {
		beijing[k] = v
	}
	beijing["f12"] = "830001"
	if _, reason = screeningSnapshotFromRow(screeningTestRow(beijing), 50000000); reason != "unsupported_market" {
		t.Fatalf("unsupported market reason = %q", reason)
	}
	low := map[string]any{}
	for k, v := range base {
		low[k] = v
	}
	low["f6"] = 1000000.0
	if _, reason = screeningSnapshotFromRow(screeningTestRow(low), 50000000); reason != "low_liquidity" {
		t.Fatalf("low liquidity reason = %q", reason)
	}
	noTrade := map[string]any{}
	for k, v := range base {
		noTrade[k] = v
	}
	noTrade["f6"] = 0.0
	if _, reason = screeningSnapshotFromRow(screeningTestRow(noTrade), 50000000); reason != "no_trade_or_invalid_amount" {
		t.Fatalf("no trade reason = %q", reason)
	}
}

func TestScreeningPercentileScoresWithTies(t *testing.T) {
	items := []screeningSnapshotCandidate{
		screeningTestCandidate("600001", 10),
		screeningTestCandidate("600002", 20),
		screeningTestCandidate("600003", 20),
		screeningTestCandidate("600004", 40),
	}
	higher := screeningPercentileScores(items, func(v screeningSnapshotCandidate) *float64 {
		return &v.AmountCNY
	}, true)
	if higher["600001"] != 0 || higher["600002"] != 50 || higher["600003"] != 50 || higher["600004"] != 100 {
		t.Fatalf("unexpected higher-is-better ranks: %+v", higher)
	}
	lower := screeningPercentileScores(items, func(v screeningSnapshotCandidate) *float64 {
		return &v.AmountCNY
	}, false)
	if lower["600001"] != 100 || lower["600002"] != 50 || lower["600003"] != 50 || lower["600004"] != 0 {
		t.Fatalf("unexpected lower-is-better ranks: %+v", lower)
	}
}

func TestScreeningWeightedScoreRenormalizesMissingFactors(t *testing.T) {
	got := screeningWeightedScore(
		map[string]float64{"technical": 80, "liquidity": 60},
		map[string]float64{"technical": .4, "momentum": .25, "liquidity": .2, "value": .1, "activity": .05},
	)
	want := 44.0 / .6
	if math.Abs(got-want) > 1e-9 {
		t.Fatalf("got %.8f want %.8f", got, want)
	}
}

func TestValidateScreeningRowsIdentity(t *testing.T) {
	rows := []map[string]json.RawMessage{
		screeningTestRow(map[string]any{"f12": "600000", "f14": "浦发银行"}),
		screeningTestRow(map[string]any{"f12": "000001", "f14": "平安银行"}),
		screeningTestRow(map[string]any{"f12": "830001", "f14": "北交所样本"}),
	}
	if err := validateScreeningRowsIdentity(rows); err != nil {
		t.Fatalf("valid universe rejected: %v", err)
	}
	rows[2] = screeningTestRow(map[string]any{"f12": "000001", "f14": "重复代码"})
	if err := validateScreeningRowsIdentity(rows); err == nil {
		t.Fatal("duplicate code accepted")
	}
	rows[2] = screeningTestRow(map[string]any{"f12": "ABC001", "f14": "非数字代码"})
	if err := validateScreeningRowsIdentity(rows); err == nil {
		t.Fatal("non-numeric code accepted")
	}
}

func TestValidateScreeningSnapshotTime(t *testing.T) {
	loc := shanghaiNow().Location()
	now := time.Date(2026, 11, 30, 16, 0, 0, 0, loc)
	stamp := float64(time.Date(2026, 11, 30, 15, 0, 0, 0, loc).Unix())
	rows := make([]map[string]json.RawMessage, 10)
	for i := range rows {
		values := map[string]any{"f2": 10.0, "f5": 1000.0, "f6": 1000000.0, "f124": stamp}
		if i == 9 {
			delete(values, "f124")
		}
		rows[i] = screeningTestRow(values)
	}
	if got, err := validateScreeningSnapshotTime(rows, now); err != nil || got.Format("2006-01-02 15:04") != "2026-11-30 15:00" {
		t.Fatalf("valid 90%% timestamp coverage rejected: %v %v", got, err)
	}
	rows[8] = screeningTestRow(map[string]any{"f2": 10.0, "f5": 1000.0, "f6": 1000000.0})
	if _, err := validateScreeningSnapshotTime(rows, now); err == nil {
		t.Fatal("less than 90% timestamp coverage accepted")
	}
	rows = make([]map[string]json.RawMessage, 2)
	rows[0] = screeningTestRow(map[string]any{"f2": 10.0, "f5": 1000.0, "f6": 1000000.0, "f124": stamp})
	rows[1] = screeningTestRow(map[string]any{"f2": 10.0, "f5": 1000.0, "f6": 1000000.0, "f124": float64(time.Date(2026, 11, 29, 15, 0, 0, 0, loc).Unix())})
	if _, err := validateScreeningSnapshotTime(rows, now); err == nil {
		t.Fatal("mixed trading dates accepted")
	}
}

func TestBuildScreeningCandidateExplainsFactorsAndRisks(t *testing.T) {
	roc20, roc60, dd := 12.0, 22.0, -25.0
	item := screeningTestCandidate("600000", 300000000)
	item.LiquidityScore = screeningTestFloatPtr(90)
	item.ValueScore = screeningTestFloatPtr(75)
	item.ActivityScore = screeningTestFloatPtr(80)
	item.TurnoverPct = screeningTestFloatPtr(16)
	q := &QuantFactorResult{
		QuantCompositeScore: 82, QuantRegime: "trending_bearish",
		ROC20Pct: &roc20, ROC60Pct: &roc60, MaxDrawdown60Pct: &dd,
		ATRPercent: 7, DataDate: "2026-11-27",
		FactorSignals: []string{"突破20日唐奇安上轨"},
	}
	got := buildScreeningCandidate(item, "Tencent", q, "日线数据较预期交易日滞后")
	if got.Score <= 70 || got.FactorCoverage != 5 {
		t.Fatalf("unexpected score/coverage: %+v", got)
	}
	if len(got.Reasons) < 2 || len(got.Risks) < 4 {
		t.Fatalf("missing explanations: reasons=%v risks=%v", got.Reasons, got.Risks)
	}
}

func TestScreeningRunPersistence(t *testing.T) {
	dir := t.TempDir()
	db, _, err := openState(filepath.Join(dir, "stockpilot.db"), filepath.Join(dir, "legacy.json"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	now := time.Date(2026, 11, 30, 10, 0, 0, 0, shanghaiNow().Location())
	run := ScreeningRun{
		ID: "screen-test", Status: "running", Stage: "daily_factors", CreatedAt: now,
		Excluded: map[string]int{"low_liquidity": 3},
		Candidates: []ScreeningCandidate{}, Warnings: []string{},
	}
	if err := saveScreeningRun(db, run); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("UPDATE screening_runs SET status='interrupted' WHERE id=?", run.ID); err != nil {
		t.Fatal(err)
	}
	loaded, err := loadScreeningRun(db, run.ID)
	if err != nil || loaded.Status != "interrupted" || loaded.Excluded["low_liquidity"] != 3 {
		t.Fatalf("persisted run mismatch: %+v %v", loaded, err)
	}
	summaries, err := listScreeningRunSummaries(db, 10)
	if err != nil || len(summaries) != 1 || summaries[0].ID != run.ID {
		t.Fatalf("screening history mismatch: %+v %v", summaries, err)
	}
	if _, err := db.Exec("UPDATE screening_runs SET status='completed' WHERE id=?", run.ID); err != nil {
		t.Fatal(err)
	}
}

func screeningTestFloatPtr(v float64) *float64 { return &v }
