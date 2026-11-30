package main

import (
 "sort"
 "time"
)

const strategyMinSamples=30
type StrategyEvaluation struct {
 Version string `json:"version"`
 MinSamples int `json:"min_samples"`
 SelectedReports int `json:"selected_reports"`
 DuplicateReports int `json:"duplicate_reports"`
 ExcludedReports int `json:"excluded_reports"`
 Groups []StrategyEvaluationGroup `json:"groups"`
}
type StrategyEvaluationGroup struct {
 StrategyVersion string `json:"strategy_version"`
 StrategyID string `json:"strategy_id"`
 Name string `json:"name"`
 Days int `json:"days"`
 Evaluated int `json:"evaluated"`
 Hits int `json:"hits"`
 Misses int `json:"misses"`
 Observational int `json:"observational"`
 Pending int `json:"pending"`
 Unavailable int `json:"unavailable"`
 SampleStatus string `json:"sample_status"`
 HitRate *float64 `json:"hit_rate_pct,omitempty"`
 MeanDirectionalReturn *float64 `json:"mean_directional_return_pct,omitempty"`
 sum float64
}

func validStrategyEvaluationReport(r Report,loc *time.Location)bool{
 if r.Status!="done"||r.CompletedAt==nil||r.CompletedAt.IsZero()||r.CompletedAt.Before(r.Created)||r.Decision==nil||r.Decision.Strategies==nil||!codeRE.MatchString(r.Stock.Code)||len(r.Bars)==0{return false}
 s:=r.Decision.Strategies
 if s.Version!="strategy-rules-v1"||(s.Status!="ready"&&s.Status!="conflict")||s.DataDate!=r.Decision.Date||s.DataDate!=r.Bars[len(r.Bars)-1].Date{return false}
 if _,e:=time.Parse("2006-01-02",s.DataDate);e!=nil||s.DataDate>r.CompletedAt.In(loc).Format("2006-01-02"){return false}
 if len(s.Opinions)!=len(strategyDefinitions){return false}
 ids:=map[string]bool{}
 for _,d:=range strategyDefinitions{ids[d.ID]=true}
 for _,o:=range s.Opinions{
  if !ids[o.ID]{return false};delete(ids,o.ID)
  switch o.Signal{case "buy","sell","hold","unavailable":default:return false}
 }
 // Recheck the stored synthesis contract; never repair a corrupt snapshot.
 copy:=*s;synthesizeStrategies(&copy)
 return copy.Status==s.Status&&copy.FinalSignal==s.FinalSignal&&copy.ValidCount==s.ValidCount
}

// Evaluate immutable saved opinions only. A batch is a bounded retrospective
// view of the currently retained reports, not a durable outcome ledger.
func summarizeStrategyEvaluation(reports []Report,rows []EvaluationRow,loc *time.Location)*StrategyEvaluation{
 out:=&StrategyEvaluation{Version:"strategy-direction-evaluation-v1",MinSamples:strategyMinSamples,Groups:[]StrategyEvaluationGroup{}}
 if loc==nil{return out}
 ordered:=append([]Report(nil),reports...)
 sort.SliceStable(ordered,func(i,j int)bool{
  a,b:=ordered[i].CompletedAt,ordered[j].CompletedAt
  if a==nil{return false};if b==nil{return true}
  if a.Equal(*b){return ordered[i].ID<ordered[j].ID};return a.Before(*b)
 })
 byReport:=map[string]EvaluationRow{}
 for _,row:=range rows{byReport[row.ReportID]=row}
 type sampleKey struct{Code,Date,Version string}
 seen:=map[sampleKey]bool{}
 type bucketKey struct{Version,ID string;Days int}
 buckets:=map[bucketKey]*StrategyEvaluationGroup{}
 for _,r:=range ordered{
  if r.Status!="done"{continue}
  if !validStrategyEvaluationReport(r,loc){out.ExcludedReports++;continue}
  s:=r.Decision.Strategies
  key:=sampleKey{r.Stock.Code,s.DataDate,s.Version}
  if seen[key]{out.DuplicateReports++;continue};seen[key]=true;out.SelectedReports++
  row,hasRow:=byReport[r.ID]
  // Only the existing forward evaluator's post-completion window is used.
  rowOK:=hasRow&&row.Stock.Code==r.Stock.Code&&row.CompletedAt!=nil&&row.CompletedAt.Equal(*r.CompletedAt)
  if row.EntryDate!=""&&row.EntryDate<=r.CompletedAt.In(loc).Format("2006-01-02"){rowOK=false}
  opinions:=append([]StrategyOpinion(nil),s.Opinions...)
  opinions=append(opinions,StrategyOpinion{ID:"combined",Name:"综合方向",Signal:s.FinalSignal})
  for _,o:=range opinions{
   name:=o.Name
   for _,d:=range strategyDefinitions{if d.ID==o.ID{name=d.Name}}
   for _,h:=range evaluationHorizons{
    k:=bucketKey{s.Version,o.ID,h};g:=buckets[k]
    if g==nil{g=&StrategyEvaluationGroup{StrategyVersion:s.Version,StrategyID:o.ID,Name:name,Days:h,SampleStatus:"observational"};buckets[k]=g}
    if o.Signal=="unavailable"||!rowOK{g.Unavailable++;continue}
    var outcome *ForwardOutcome
    for j:=range row.Outcomes{if row.Outcomes[j].Days==h{outcome=&row.Outcomes[j];break}}
    if outcome==nil{g.Unavailable++;continue}
    if outcome.Status=="waiting"{g.Pending++;continue}
    if outcome.Status!="done"||!validSignal(outcome.Return)||row.EntryDate==""||outcome.EndDate<row.EntryDate{g.Unavailable++;continue}
    if o.Signal=="hold"{g.Observational++;continue}
    ret:=*outcome.Return;if o.Signal=="sell"{ret=-ret}
    g.Evaluated++;g.sum+=ret
    if ret>0{g.Hits++}else{g.Misses++}
   }
  }
 }
 for _,g:=range buckets{
  if g.Evaluated>=strategyMinSamples{g.SampleStatus="sufficient";g.HitRate=numptr(100*float64(g.Hits)/float64(g.Evaluated));g.MeanDirectionalReturn=quantPtr(g.sum/float64(g.Evaluated))}
  out.Groups=append(out.Groups,*g)
 }
 sort.Slice(out.Groups,func(i,j int)bool{a,b:=out.Groups[i],out.Groups[j];if a.StrategyVersion!=b.StrategyVersion{return a.StrategyVersion<b.StrategyVersion};if a.StrategyID!=b.StrategyID{return a.StrategyID<b.StrategyID};return a.Days<b.Days})
 return out
}
