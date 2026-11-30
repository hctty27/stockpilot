package main

import (
 "context"
 "encoding/json"
 "net/http"
 "net/http/httptest"
 "testing"
)

func TestRoleEvidenceToolRoundTrip(t *testing.T){
 calls:=0
 srv:=httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
  calls++
  var req map[string]json.RawMessage
  if e:=json.NewDecoder(r.Body).Decode(&req);e!=nil{t.Error(e);w.WriteHeader(400);return}
  if calls==1{
   if string(req["tool_choice"])!="\"required\""||len(req["tools"])==0{t.Error("tool not advertised")}
   w.Write([]byte(`{"choices":[{"message":{"content":null,"tool_calls":[{"id":"call_1","type":"function","function":{"name":"read_role_evidence","arguments":"{}"}}]},"finish_reason":"tool_calls"}]}`));return
  }
  if len(req["tools"])!=0{t.Error("second round exposes tools")}
  var msgs []map[string]json.RawMessage
  if e:=json.Unmarshal(req["messages"],&msgs);e!=nil||len(msgs)!=4{t.Error("bad message sequence");w.WriteHeader(400);return}
  var payload string
  _=json.Unmarshal(msgs[3]["content"],&payload)
  if string(msgs[3]["role"])!="\"tool\""||string(msgs[3]["tool_call_id"])!="\"call_1\""||payload!="{\"sample\":1}"{t.Errorf("wrong tool result: %s",req["messages"])}
  w.Write([]byte(`{"choices":[{"message":{"content":"{\"direction\":\"up\",\"summary\":\"样本\",\"risk_level\":\"\"}"},"finish_reason":"stop"}]}`))
 }))
 defer srv.Close()
 cfg:=AIConfig{BaseURL:srv.URL,Model:"mock",APIKey:"key",AgentMode:"multi_tools"}
 answer,e:=callReviewAgent(context.Background(),cfg,agentTask{id:"technical",data:map[string]any{"sample":1}})
 if e!=nil||answer.Direction!="up"||answer.Tool==nil||answer.Tool.Status!="read"||calls!=2{t.Fatalf("%+v %v calls=%d",answer,e,calls)}
}
func TestRoleEvidenceToolRejectsUnsafeArguments(t *testing.T){
 for _,args:=range []string{`null`,`{"code":"000001"}`,`{"url":"https://example.com"}`,`{}{}`,`[]`}{
  var c roleToolCall;c.ID="call_1";c.Type="function";c.Function.Name=roleEvidenceTool;c.Function.Arguments=args
  if validRoleToolCall(c){t.Fatalf("accepted %s",args)}
 }
 var c roleToolCall;c.ID="call_1";c.Type="function";c.Function.Name="execute";c.Function.Arguments="{}"
 if validRoleToolCall(c){t.Fatal("accepted unregistered tool")}
}
func TestRoleEvidenceToolNoRetryOnRejection(t *testing.T){
 calls:=0
 srv:=httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){calls++;w.Write([]byte(`{"choices":[{"message":{"tool_calls":[{"id":"call_1","type":"function","function":{"name":"read_role_evidence","arguments":"{\"code\":\"000001\"}"}}]},"finish_reason":"tool_calls"}]}`))}))
 defer srv.Close()
 answer,e:=callReviewAgent(context.Background(),AIConfig{BaseURL:srv.URL,Model:"mock",APIKey:"key",AgentMode:"multi_tools"},agentTask{id:"technical",data:map[string]int{"sample":1}})
 if e==nil||answer.Tool==nil||answer.Tool.Status!="rejected"||calls!=1{t.Fatalf("%+v %v %d",answer,e,calls)}
}
func TestAgentModePrecedence(t *testing.T){
 t.Setenv("AI_AGENT_MODE","multi")
 if (AIConfig{}).effectiveAgentMode()!="multi"||(AIConfig{AgentMode:"single"}).effectiveAgentMode()!="single"{t.Fatal("mode precedence")}
 t.Setenv("AI_AGENT_MODE","bad")
 if (AIConfig{}).effectiveAgentMode()!="single"{t.Fatal("invalid env did not default")}
}
func TestDecisionAuditCapturesOverrideAndDegradedRoles(t *testing.T){
 tr:=&AgentTrace{Stages:[]AgentStage{{ID:"technical",Status:"ok",Direction:"up"},{ID:"fundamental",Status:"ok",Direction:"down"},{ID:"intel",Status:"missing"},{ID:"risk",Status:"ok",RiskLevel:"high"}}}
 finalizeAgentTrace(tr,&DecisionDashboard{Strategies:&StrategySnapshot{Status:"ready",FinalSignal:"hold"}})
 r:=&ResearchReport{Forecast5D:"up",Summary:"模型偏多"}
 finishAgentDecision(r,tr,false)
 a:=tr.Audit
 if a.ModelForecast!="up"||a.FinalForecast!="uncertain"||!a.Overridden||a.Status!="done"||len(a.UpRoles)!=1||len(a.DownRoles)!=1||len(a.Degraded)!=1||a.RiskLevel!="high"||r.Forecast5D!="uncertain"{t.Fatalf("%+v",a)}
 tr2:=&AgentTrace{};finishAgentDecision(nil,tr2,false);if tr2.Audit.Status!="failed"||tr2.Audit.FinalForecast!=""{t.Fatal("failed synthesis claimed direction")}
}
