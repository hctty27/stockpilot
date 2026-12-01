package main

import (
 "context"
 "errors"
 "strings"
 "sync/atomic"
 "testing"
)

func TestValidDebateReviewAndAntiPersuasionRules(t *testing.T){
 registry,_,err:=loadSkillRegistry("");if err!=nil{t.Fatal(err)}
 skill,_:=registry.Get("bull_trend")
 own:=SkillOpinion{SkillID:skill.Name,Signal:"buy",Confidence:.8,Summary:"初始多头",Evidence:[]string{"MA结构"},Risks:[]string{"波动"}}
 other:=[]SkillOpinion{{SkillID:"ma_golden_cross",Signal:"sell",Confidence:.7,Summary:"反方"}}
 data:=map[string]any{"daily_bars":[]Bar{{Date:"2026-11-30"}},"technical":map[string]any{"ma5":1.0}}
 good:=`{"skill_id":"bull_trend","reviewed_skill_ids":["ma_golden_cross"],"challenge":"交叉验证后成交量确认仍不足。","evidence_refs":["daily_bars","technical"],"revised_signal":"hold","revised_confidence":0.55,"risk_level":"medium"}`
 if _,err:=parseSkillDebateReview(good,skill,own,other,data);err!=nil{t.Fatal(err)}
 bad:=[]string{
  strings.Replace(good,`"revised_signal":"hold"`,`"revised_signal":"sell"`,1),
  strings.Replace(good,`"revised_confidence":0.55`,`"revised_confidence":0.95`,1),
  strings.Replace(good,`"evidence_refs":["daily_bars","technical"]`,`"evidence_refs":["position_context"]`,1),
  strings.Replace(good,`"reviewed_skill_ids":["ma_golden_cross"]`,`"reviewed_skill_ids":["fake_skill"]`,1),
 }
 for _,raw:=range bad{if _,err:=parseSkillDebateReview(raw,skill,own,other,data);err==nil{t.Fatal("unsafe critique accepted:",raw)}}
}
func TestStrategyDebateConsensusRequiresCrossReviewAndRuleAgreement(t *testing.T){
 makeTrace:=func(a,b string)*StrategyDebateTrace{
  return &StrategyDebateTrace{Stages:[]StrategyDebateStage{
   {SkillID:"bull_trend",DisplayName:"多头趋势",Initial:&SkillOpinion{Signal:a},Review:&SkillDebateReview{RevisedSignal:a,RiskLevel:"medium"}},
   {SkillID:"ma_golden_cross",DisplayName:"均线金叉",Initial:&SkillOpinion{Signal:b},Review:&SkillDebateReview{RevisedSignal:b,RiskLevel:"medium"}},
  }}
 }
 decision:=&DecisionDashboard{Strategies:&StrategySnapshot{Status:"ready",FinalSignal:"buy"}}
 t1:=makeTrace("buy","buy");synthesizeStrategyDebate(t1,decision)
 if t1.Status!="ready"||t1.FinalSignal!="buy"||t1.ConsensusLevel!="high"{t.Fatal(t1)}
 t2:=makeTrace("buy","sell");synthesizeStrategyDebate(t2,decision)
 if t2.Status!="conflict"||t2.FinalSignal!="hold"{t.Fatal(t2)}
 t3:=makeTrace("buy","buy");t3.Stages[0].Review.RiskLevel="unknown";synthesizeStrategyDebate(t3,decision)
 if t3.Status!="guarded"||t3.FinalSignal!="hold"{t.Fatal(t3)}
 t4:=makeTrace("buy","buy");synthesizeStrategyDebate(t4,&DecisionDashboard{Strategies:&StrategySnapshot{Status:"ready",FinalSignal:"sell"}})
 if t4.Status!="guarded"||t4.FinalSignal!="hold"{t.Fatal(t4)}
 t5:=makeTrace("hold","hold");synthesizeStrategyDebate(t5,&DecisionDashboard{Strategies:&StrategySnapshot{Status:"ready",FinalSignal:"hold"}})
 if t5.Status!="ready"||t5.FinalSignal!="hold"{t.Fatal(t5)}
}
func TestRunStrategyDebateExecutesIndependentAndCrossReviewRounds(t *testing.T){
 registry,_,err:=loadSkillRegistry("");if err!=nil{t.Fatal(err)}
 one,_:=registry.Get("ma_golden_cross");two,_:=registry.Get("shrink_pullback")
 report:=decisionFixture();report.Stock=Stock{Code:"600105",Name:"测试"};report.Decision=buildDecision(report)
 report.Decision.Strategies=&StrategySnapshot{Status:"ready",FinalSignal:"buy"}
 var first,second atomic.Int32
 caller:=func(ctx context.Context,_ AIConfig,task SkillTask)(SkillOpinion,error){
  first.Add(1)
  if task.Data["user_question"]!="分析趋势"{t.Fatal("question missing from skill evidence")}
  return SkillOpinion{SkillID:task.Skill.Name,Signal:"buy",Confidence:.8,Summary:"趋势支持",Evidence:[]string{"MA"},Risks:[]string{"波动"}},nil
 }
 reviewer:=func(ctx context.Context,_ AIConfig,task SkillTask,own SkillOpinion,others []SkillOpinion)(SkillDebateReview,error){
  second.Add(1)
  return SkillDebateReview{SkillID:task.Skill.Name,ReviewedSkillIDs:[]string{others[0].SkillID},Challenge:"检查对方依据后仍需关注量能。",EvidenceRefs:[]string{"daily_bars","technical"},RevisedSignal:"buy",RevisedConfidence:numptr(.7),RiskLevel:"medium"},nil
 }
 trace:=runStrategyDebate(context.Background(),report,AIConfig{Model:"test"},[]SkillDefinition{one,two},"分析趋势",[]string{"之前的问题"},caller,reviewer)
 if first.Load()!=2||second.Load()!=2||trace.Status!="ready"||trace.FinalSignal!="buy"||len(trace.Stages)!=2{t.Fatalf("trace=%+v first=%d second=%d",trace,first.Load(),second.Load())}
}
func TestRunStrategyDebateFailsClosedOnMissingEvidence(t *testing.T){
 registry,_,err:=loadSkillRegistry("");if err!=nil{t.Fatal(err)}
 one,_:=registry.Get("bull_trend");two,_:=registry.Get("wave_theory")
 report:=decisionFixture();report.Decision=buildDecision(report)
 var calls atomic.Int32
 trace:=runStrategyDebate(context.Background(),report,AIConfig{},[]SkillDefinition{one,two},"question",nil,func(context.Context,AIConfig,SkillTask)(SkillOpinion,error){calls.Add(1);return SkillOpinion{},errors.New("should not run")},func(context.Context,AIConfig,SkillTask,SkillOpinion,[]SkillOpinion)(SkillDebateReview,error){calls.Add(1);return SkillDebateReview{},errors.New("should not run")})
 if calls.Load()!=0||trace.Status!="insufficient"||trace.FinalSignal!="hold"{t.Fatalf("%+v calls=%d",trace,calls.Load())}
 if !strings.Contains(strings.Join(trace.Reasons," "),"daily_bars"){t.Fatal(trace.Reasons)}
}
