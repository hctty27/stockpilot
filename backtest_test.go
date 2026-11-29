package main
import("testing";"time";"math")
func TestForwardEvaluation(t *testing.T){
 loc:=time.FixedZone("CST",8*3600);done:=time.Date(2026,11,20,10,0,0,0,loc)
 r:=Report{ID:"r",Created:done.Add(-time.Minute),CompletedAt:&done,Decision:&DecisionDashboard{Version:"rules-v1",Score:func()*int{v:=80;return &v}()},Research:&ResearchReport{Forecast5D:"up"}}
 bars:=[]Bar{{Date:"2026-11-20",Open:8,Close:8,Volume:100},{Date:"2026-11-23",Open:10,Close:11,Volume:100},{Date:"2026-11-24",Open:11,Close:11,Volume:0},{Date:"2026-11-25",Open:11,Close:12,Volume:100},{Date:"2026-11-26",Open:12,Close:13,Volume:100},{Date:"2026-11-27",Open:13,Close:14,Volume:100},{Date:"2026-11-30",Open:14,Close:15,Volume:100},{Date:"2026-12-01",Open:15,Close:16,Volume:100}}
 v:=evaluateReport(r,bars,"test","2026-12-01",loc)
 if v.EntryDate!="2026-11-23"||v.Status!="partial"||v.Outcomes[2].EndDate!="2026-11-30"||v.Outcomes[3].Return!=nil||math.Abs(*v.Outcomes[0].Return-10)>1e-8||math.Abs(*v.Outcomes[2].Return-50)>1e-8{t.Fatalf("unexpected row: %+v",v)}
 _,f:=summarizeEvaluation([]EvaluationRow{v});if f.Eligible!=1||f.Correct!=1{t.Fatalf("forecast: %+v",f)}
 if evaluateReport(r,bars[1:],"test","2026-12-01",loc).Status!="outside_window"{t.Fatal("missing entry coverage accepted")}
 r.CompletedAt=nil;if evaluateReport(r,bars,"test","2026-12-01",loc).Status!="legacy"{t.Fatal("legacy included")}
}
func TestEvaluationCutoff(t *testing.T){
 loc:=time.FixedZone("CST",8*3600);done:=time.Date(2026,11,20,15,0,0,0,loc)
 r:=Report{CompletedAt:&done}
 v:=evaluateReport(r,[]Bar{{Date:"2026-11-20",Open:10,Close:10,Volume:1},{Date:"2026-11-23",Open:10,Close:11,Volume:1}},"test","2026-11-23",loc)
 if v.EntryDate!=""||v.Outcomes[0].Return!=nil{t.Fatal("cutoff bar accepted")}
}
