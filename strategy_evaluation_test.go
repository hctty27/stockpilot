package main

import("testing";"time";"math")

func savedStrategySample(id,code string,day time.Time,ret float64)(Report,EvaluationRow){
 date:=day.Format("2006-01-02");complete:=day.Add(16*time.Hour)
 s:=&StrategySnapshot{Version:"strategy-rules-v1",DataDate:date}
 for i,v:=range []string{"buy","buy","hold","unavailable","hold"}{s.Opinions=append(s.Opinions,strategyOpinion(i,v,"test"))}
 synthesizeStrategies(s)
 r:=Report{ID:id,Stock:Stock{Code:code},Status:"done",Created:day,CompletedAt:&complete,Bars:[]Bar{{Date:date}},Decision:&DecisionDashboard{Date:date,Strategies:s}}
 row:=EvaluationRow{ReportID:id,Stock:r.Stock,CompletedAt:&complete,EntryDate:day.AddDate(0,0,1).Format("2006-01-02")}
 for _,h:=range evaluationHorizons{row.Outcomes=append(row.Outcomes,ForwardOutcome{Days:h,Status:"done",EndDate:day.AddDate(0,0,h).Format("2006-01-02"),Return:numptr(ret)})}
 return r,row
}
func findStrategyGroup(s *StrategyEvaluation,id string,days int)StrategyEvaluationGroup{for _,g:=range s.Groups{if g.StrategyID==id&&g.Days==days{return g}};return StrategyEvaluationGroup{}}
func TestStrategyEvaluationDedupAndGates(t *testing.T){
 day:=time.Date(2026,1,5,0,0,0,0,time.UTC)
 a,ar:=savedStrategySample("a","600000",day,5)
 b,br:=savedStrategySample("b","600000",day,-9)
 later:=b.CompletedAt.Add(time.Hour);b.CompletedAt=&later;br.CompletedAt=&later
 blocked,_:=savedStrategySample("blocked","600001",day,4);blocked.Decision.Strategies.Status="blocked"
 legacy:=Report{ID:"old",Status:"done"}
 s:=summarizeStrategyEvaluation([]Report{b,blocked,legacy,a},[]EvaluationRow{br,ar},time.UTC)
 if s.SelectedReports!=1||s.DuplicateReports!=1||s.ExcludedReports!=2{t.Fatalf("%+v",s)}
 g:=findStrategyGroup(s,"bull_trend",1)
 if g.Evaluated!=1||g.Hits!=1||g.Misses!=0||g.HitRate!=nil||g.MeanDirectionalReturn!=nil{t.Fatalf("%+v",g)}
 if findStrategyGroup(s,"bollinger_squeeze",1).Observational!=1||findStrategyGroup(s,"rsi_mean_reversion",1).Unavailable!=1{t.Fatal("invalid or neutral opinions counted as directional")}
}
func TestStrategyEvaluationThresholdAndBearish(t *testing.T){
 day:=time.Date(2026,1,5,0,0,0,0,time.UTC)
 rs:=[]Report{};rows:=[]EvaluationRow{}
 for i:=0;i<30;i++{
  r,row:=savedStrategySample(day.AddDate(0,0,i).Format("20060102"),"600000",day.AddDate(0,0,i),-2)
  s:=r.Decision.Strategies;s.Opinions[0].Signal="sell";s.Opinions[1].Signal="sell";synthesizeStrategies(s)
  if i==0{row.Outcomes[0].Return=numptr(0)}
  rs=append(rs,r);rows=append(rows,row)
 }
 small:=summarizeStrategyEvaluation(rs[:29],rows[:29],time.UTC)
 if g:=findStrategyGroup(small,"bull_trend",1);g.HitRate!=nil||g.Evaluated!=29{t.Fatalf("%+v",g)}
 s:=summarizeStrategyEvaluation(rs,rows,time.UTC);g:=findStrategyGroup(s,"bull_trend",1)
 if g.HitRate==nil||g.MeanDirectionalReturn==nil||g.Hits!=29||g.Misses!=1||math.Abs(*g.HitRate-100*29.0/30)>1e-9||math.Abs(*g.MeanDirectionalReturn-58.0/30)>1e-9{t.Fatalf("%+v",g)}
}
func TestStrategyEvaluationPendingAndInvalid(t *testing.T){
 r,row:=savedStrategySample("a","600000",time.Date(2026,1,5,0,0,0,0,time.UTC),3)
 row.Outcomes[0].Status="waiting";row.Outcomes[1].Status="outside_window"
 s:=summarizeStrategyEvaluation([]Report{r},[]EvaluationRow{row},time.UTC)
 if findStrategyGroup(s,"bull_trend",1).Pending!=1||findStrategyGroup(s,"bull_trend",3).Unavailable!=1{t.Fatal("wrong outcome states")}
 row.EntryDate=r.Decision.Date
 s=summarizeStrategyEvaluation([]Report{r},[]EvaluationRow{row},time.UTC)
 if findStrategyGroup(s,"bull_trend",5).Unavailable!=1{t.Fatal("same-day entry accepted")}
 r.Decision.Strategies.Opinions[1].ID=r.Decision.Strategies.Opinions[0].ID
 s=summarizeStrategyEvaluation([]Report{r},[]EvaluationRow{row},time.UTC)
 if s.ExcludedReports!=1||len(s.Groups)!=0{t.Fatal("duplicate strategy ID accepted")}
}
