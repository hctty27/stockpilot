package main

import("context";"encoding/json";"errors";"strings";"sync/atomic";"testing";"time")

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
