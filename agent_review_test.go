package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestAgentAnswerValidation(t *testing.T){
 good:=`{"direction":"up","summary":"趋势观察","risk_level":""}`
 if _,e:=parseAgentAnswer(good,"technical");e!=nil{t.Fatal(e)}
 for _,raw:=range []string{good+"{}",`{"direction":"buy","summary":"x","risk_level":""}`,`{"direction":"up","summary":"x","risk_level":"high"}`,`{"direction":"up","summary":"x","risk_level":"","extra":true}`}{if _,e:=parseAgentAnswer(raw,"technical");e==nil{t.Fatal("invalid output accepted")}}
 if _,e:=parseAgentAnswer(good,"risk");e==nil{t.Fatal("risk role voted direction")}
 if _,e:=parseAgentAnswer(`{"direction":"uncertain","summary":"风险","risk_level":"high"}`,"risk");e!=nil{t.Fatal(e)}
}
func TestAgentReviewIsolationAndDegradation(t *testing.T){
 r:=decisionFixture();r.Decision=buildDecision(r);r.Decision.Strategies=&StrategySnapshot{Status:"ready",FinalSignal:"buy"}
 r.Company=&CompanyContext{Financials:[]FinancialPeriod{{Period:"2026-09-30"}}}
 r.Market=&MarketContext{Flows:[]FundFlow{{Date:"2026-11-30",Main:10}}}
 r.News=[]News{{Title:"样本"}}
 var active,peak,calls atomic.Int32
 trace:=runAgentReview(context.Background(),r,AIConfig{Model:"test"},func(ctx context.Context,c AIConfig,task agentTask)(agentAnswer,error){
  n:=active.Add(1);defer active.Add(-1);calls.Add(1)
  for{p:=peak.Load();if p>=n||peak.CompareAndSwap(p,n){break}}
  time.Sleep(2*time.Millisecond)
  b,_:=json.Marshal(task.data);if strings.Contains(string(b),"position_context"){return agentAnswer{},errors.New("private position")}
  if task.id=="risk"{return agentAnswer{Direction:"uncertain",Summary:"风险可观察",RiskLevel:"medium"},nil}
  if task.id=="intel"{return agentAnswer{},errors.New("failed")}
  return agentAnswer{Direction:"up",Summary:"样本"},nil
 })
 if calls.Load()!=5||peak.Load()>3||trace.Completed!=4||trace.ForcedUncertain{t.Fatalf("%+v calls=%d peak=%d",trace,calls.Load(),peak.Load())}
 result:=&ResearchReport{Forecast5D:"down",Summary:"偏空"}
 applyAgentGuard(result,trace)
 if result.Forecast5D!="uncertain"||!trace.ForcedUncertain{t.Fatal("unsupported final direction accepted")}
}
func TestAgentRiskConflictAndBudget(t *testing.T){
 d:=&DecisionDashboard{Strategies:&StrategySnapshot{Status:"ready",FinalSignal:"buy"}}
 trace:=&AgentTrace{Stages:[]AgentStage{{ID:"technical",Status:"ok",Direction:"up"},{ID:"fundamental",Status:"ok",Direction:"up"},{ID:"flow",Status:"ok",Direction:"down"},{ID:"risk",Status:"ok",RiskLevel:"high"}}}
 finalizeAgentTrace(trace,d)
 if !trace.ForcedUncertain||len(trace.GuardReasons)<2{t.Fatalf("%+v",trace)}
 ctx,cancel:=context.WithTimeout(context.Background(),time.Second);defer cancel()
 r:=decisionFixture();r.Decision=d
 got:=runAgentReview(ctx,r,AIConfig{},func(context.Context,AIConfig,agentTask)(agentAnswer,error){t.Fatal("request made without final budget");return agentAnswer{},nil})
 if !got.ForcedUncertain||got.Completed!=0{t.Fatalf("%+v",got)}
}

func TestCallReviewAgentWithTools(t *testing.T) {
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
		switch calls.Add(1) {
		case 1:
			if request["tool_choice"] != "required" {
				t.Errorf("tool_choice=%v", request["tool_choice"])
			}
			tools, ok := request["tools"].([]any)
			if !ok || len(tools) != 1 {
				t.Errorf("unexpected tool registry: %#v", request["tools"])
			} else {
				definition := tools[0].(map[string]any)["function"].(map[string]any)
				if definition["name"] != "read_role_evidence" {
					t.Errorf("unexpected tool name: %v", definition["name"])
				}
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"choices":[{"finish_reason":"tool_calls","message":{"tool_calls":[{"id":"call-1","type":"function","function":{"name":"read_role_evidence","arguments":"{}"}}]}}]}`))
		case 2:
			messages, ok := request["messages"].([]any)
			if !ok || len(messages) < 4 {
				t.Errorf("tool result missing from follow-up: %#v", request["messages"])
			} else {
				last := messages[len(messages)-1].(map[string]any)
				if last["role"] != "tool" || last["name"] != "read_role_evidence" || last["tool_call_id"] != "call-1" {
					t.Errorf("unexpected tool result message: %#v", last)
				}
				var evidence map[string]any
				if err := json.Unmarshal([]byte(last["content"].(string)), &evidence); err != nil || evidence["source"] != "fixture" {
					t.Errorf("unexpected tool evidence: %#v err=%v", evidence, err)
				}
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"choices":[{"finish_reason":"stop","message":{"content":"{\"direction\":\"up\",\"summary\":\"只读证据支持观察\",\"risk_level\":\"\"}"}}]}`))
		default:
			t.Errorf("unexpected extra request")
		}
	}))
	defer server.Close()

	answer, err := callReviewAgentWithTools(context.Background(), AIConfig{
		BaseURL: server.URL,
		Model: "test-model",
		APIKey: "test-key",
		AgentMode: "multi_tools",
	}, agentTask{
		id: "technical",
		name: "技术面 Agent",
		instruction: "分析技术证据",
		data: map[string]any{"source": "fixture", "close": 12.3},
	})
	if err != nil {
		t.Fatal(err)
	}
	if calls.Load() != 2 || answer.Direction != "up" || answer.Tool == nil || answer.Tool.Status != "read" || answer.Tool.ResultBytes == 0 {
		t.Fatalf("unexpected tool result: calls=%d answer=%+v", calls.Load(), answer)
	}
}

func TestCallReviewAgentWithToolsRejectsUnscopedCalls(t *testing.T) {
	cases := []struct {
		name string
		arguments string
	}{
		{name: "other_tool", arguments: "{}"},
		{name: "read_role_evidence", arguments: `{"stock":"600519"}`},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			var calls atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls.Add(1)
				w.Header().Set("Content-Type", "application/json")
				body := map[string]any{"choices": []any{
					map[string]any{
						"finish_reason": "tool_calls",
						"message": map[string]any{
							"tool_calls": []any{
								map[string]any{
									"id": "call-1",
									"type": "function",
									"function": map[string]any{"name": testCase.name, "arguments": testCase.arguments},
								},
							},
						},
					},
				}}
				_ = json.NewEncoder(w).Encode(body)
			}))
			defer server.Close()

			answer, err := callReviewAgentWithTools(context.Background(), AIConfig{
				BaseURL: server.URL,
				Model: "test-model",
				APIKey: "test-key",
			}, agentTask{id: "technical", name: "技术面 Agent", data: map[string]any{"source": "fixture"}})
			if err == nil || answer.Tool == nil || answer.Tool.Status != "rejected" || calls.Load() != 1 {
				t.Fatalf("unscoped tool call was not rejected: answer=%+v err=%v calls=%d", answer, err, calls.Load())
			}
		})
	}
}

func TestAgentDecisionAuditRecordsGuardOverride(t *testing.T) {
	trace := &AgentTrace{
		ForcedUncertain: true,
		GuardReasons: []string{"风险角色提示高风险"},
		Stages: []AgentStage{
			{ID: "technical", Status: "ok", Direction: "up"},
			{ID: "fundamental", Status: "ok", Direction: "up"},
			{ID: "risk", Status: "ok", Direction: "uncertain", RiskLevel: "high"},
			{ID: "intel", Status: "failed"},
		},
	}
	report := &ResearchReport{Forecast5D: "up", Summary: "模型原始看多"}
	applyAgentGuard(report, trace)
	if report.Forecast5D != "uncertain" || trace.DecisionAudit == nil {
		t.Fatalf("guard was not audited: report=%+v trace=%+v", report, trace)
	}
	audit := trace.DecisionAudit
	if audit.ModelForecast != "up" || audit.FinalForecast != "uncertain" || !audit.Overridden || audit.Status != "guarded" {
		t.Fatalf("unexpected decision audit: %+v", audit)
	}
	if len(audit.UpRoles) != 2 || len(audit.Degraded) != 1 || audit.Degraded[0].Role != "intel" {
		t.Fatalf("unexpected role attribution: %+v", audit)
	}
}
