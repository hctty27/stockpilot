package main

import (
 "context"
 "database/sql"
 "encoding/json"
 "errors"
 "log"
 "math"
 "net/http"
 "sync"
 "time"
)

var evaluationHorizons=[]int{1,3,5,10,20}
type ForwardOutcome struct{
 Days int `json:"days"`
 Status string `json:"status"`
 EndDate string `json:"end_date,omitempty"`
 Return *float64 `json:"return_pct,omitempty"`
}
type EvaluationRow struct{
 ReportID string `json:"report_id"`
 Stock Stock `json:"stock"`
 CompletedAt *time.Time `json:"completed_at,omitempty"`
 Score *int `json:"score,omitempty"`
 RuleVersion string `json:"rule_version,omitempty"`
 Forecast string `json:"forecast_5d,omitempty"`
 Status string `json:"status"`
 Source string `json:"source,omitempty"`
 EntryDate string `json:"entry_date,omitempty"`
 EntryOpen *float64 `json:"entry_open,omitempty"`
 LastBar string `json:"last_bar,omitempty"`
 Outcomes []ForwardOutcome `json:"outcomes"`
}
type EvaluationGroup struct{
 Days int `json:"days"`
 Group string `json:"group"`
 Samples int `json:"samples"`
 MeanReturn *float64 `json:"mean_return_pct,omitempty"`
 PositiveRate *float64 `json:"positive_rate_pct,omitempty"`
}
type ForecastStats struct{
 Eligible int `json:"eligible"`
 Correct int `json:"correct"`
 Accuracy *float64 `json:"accuracy_pct,omitempty"`
}
type EvaluationBatch struct{
 EvaluatedAt time.Time `json:"evaluated_at"`
 Cutoff string `json:"cutoff_exclusive"`
 Rows []EvaluationRow `json:"rows"`
 Groups []EvaluationGroup `json:"groups"`
 Forecast ForecastStats `json:"forecast"`
 StrategyEvaluation *StrategyEvaluation `json:"strategy_evaluation,omitempty"`
}

func evaluateReport(r Report,bars []Bar,source,cutoff string,loc *time.Location)EvaluationRow{
 row:=EvaluationRow{ReportID:r.ID,Stock:r.Stock,CompletedAt:r.CompletedAt,Status:"waiting",Outcomes:[]ForwardOutcome{},Source:source}
 if r.Decision!=nil{row.Score=r.Decision.Score;row.RuleVersion=r.Decision.Version}
 if r.Research!=nil{row.Forecast=r.Research.Forecast5D}
 for _,h:=range evaluationHorizons{row.Outcomes=append(row.Outcomes,ForwardOutcome{Days:h,Status:"waiting"})}
 mark:=func(s string)EvaluationRow{row.Status=s;for j:=range row.Outcomes{row.Outcomes[j].Status=s};return row}
 if r.CompletedAt==nil||r.CompletedAt.IsZero()||r.CompletedAt.Before(r.Created){return mark("legacy")}
 day:=r.CompletedAt.In(loc).Format("2006-01-02")
 if day>=cutoff{return row}
 if len(bars)==0{return mark("unavailable")}
 // Only use completed dates strictly before the evaluation cutoff.
 // Exclude suspended/zero-volume rows, but require series coverage at the event.
 entry:=-1
 covered:=false
 eligible:=make([]Bar,0,len(bars))
 for _,b:=range bars{
  if b.Date>=cutoff{break}
  row.LastBar=b.Date
  if b.Date<=day{covered=true;continue}
  if b.Volume<=0||b.Open<=0||b.Close<=0{continue}
  if entry<0{entry=len(eligible)}
  eligible=append(eligible,b)
 }
 if !covered&&row.LastBar!=""{return mark("outside_window")}
 if !covered||entry<0{return row}
 base:=eligible[entry]
 row.EntryDate=base.Date;row.EntryOpen=numptr(base.Open);row.Status="partial"
 for j,h:=range evaluationHorizons{
  idx:=entry+h-1
  if idx>=len(eligible){continue}
  b:=eligible[idx]
  ret:=100*(b.Close/base.Open-1)
  if math.IsNaN(ret)||math.IsInf(ret,0){row.Outcomes[j].Status="unavailable";continue}
  row.Outcomes[j]=ForwardOutcome{Days:h,Status:"done",EndDate:b.Date,Return:&ret}
 }
 if row.Outcomes[len(row.Outcomes)-1].Status=="done"{row.Status="done"}
 return row
}
func scoreGroup(row EvaluationRow)string{
 if row.Score==nil||row.RuleVersion!="rules-v1"{return "unscored"}
 if *row.Score>=70{return "high"}
 if *row.Score>=40{return "middle"}
 return "low"
}
func summarizeEvaluation(rows []EvaluationRow)([]EvaluationGroup,ForecastStats){
 groups:=[]EvaluationGroup{}
 var forecast ForecastStats
 for _,h:=range evaluationHorizons{
  for _,g:=range []string{"all","high","middle","low","unscored"}{
   v:=EvaluationGroup{Days:h,Group:g};sum:=0.;positive:=0
   for _,row:=range rows{
    if g!="all"&&scoreGroup(row)!=g{continue}
    for _,o:=range row.Outcomes{
     if o.Days!=h||o.Status!="done"||!validSignal(o.Return){continue}
     n:=*o.Return;v.Samples++;sum+=n;if n>0{positive++}
     if h==5&&g=="all"&&(row.Forecast=="up"||row.Forecast=="down"){
      forecast.Eligible++
      if (row.Forecast=="up"&&n>0)||(row.Forecast=="down"&&n<0){forecast.Correct++}
     }
    }
   }
   if v.Samples>0{v.MeanReturn=numptr(sum/float64(v.Samples));v.PositiveRate=numptr(100*float64(positive)/float64(v.Samples))}
   groups=append(groups,v)
  }
 }
 if forecast.Eligible>0{forecast.Accuracy=numptr(100*float64(forecast.Correct)/float64(forecast.Eligible))}
 return groups,forecast
}
func(a *App)evaluationResult()(*EvaluationBatch,error){
 var b []byte
 e:=a.db.QueryRow("SELECT value FROM settings WHERE key='evaluation_result'").Scan(&b)
 if errors.Is(e,sql.ErrNoRows){return nil,nil};if e!=nil{return nil,e}
 var v EvaluationBatch;if e=json.Unmarshal(b,&v);e!=nil{return nil,e};return &v,nil
}
func(a *App)evaluationAuto()(bool,error){
 var b string
 e:=a.db.QueryRow("SELECT value FROM settings WHERE key='evaluation_auto'").Scan(&b)
 if errors.Is(e,sql.ErrNoRows){return false,nil};return b=="true",e
}
func(a *App)startEvaluation()bool{
 if !a.evaluationMu.TryLock(){return false}
 go func(){defer a.evaluationMu.Unlock();a.runEvaluation()}()
 return true
}
func(a *App)runEvaluation(){
 now:=shanghaiNow()
 cutoff:=now.Format("2006-01-02")
 // Completed report snapshots are immutable; do not ask AI to recreate past signals.
 a.mu.Lock();reports:=append([]Report(nil),a.state.Reports...);a.mu.Unlock()
 batch:=EvaluationBatch{EvaluatedAt:now,Cutoff:cutoff,Rows:[]EvaluationRow{}}
 codes:=map[string]bool{}
 for _,r:=range reports{if r.Status=="done"&&r.CompletedAt!=nil&&!r.CompletedAt.IsZero()&&r.CompletedAt.In(now.Location()).Format("2006-01-02")<cutoff&&codeRE.MatchString(r.Stock.Code){codes[r.Stock.Code]=true}}
 type series struct{bars []Bar;source string}
 histories:=map[string]series{}
 jobs:=make(chan string,len(codes));for code:=range codes{jobs<-code};close(jobs)
 ctx,cancel:=context.WithTimeout(context.Background(),4*time.Minute);defer cancel()
 var mu sync.Mutex;var wg sync.WaitGroup
 for range 4{wg.Add(1);go func(){defer wg.Done();for code:=range jobs{
  if ctx.Err()!=nil{return}
  // Explicit adjusted-price providers only; never silently mix raw and adjusted bars.
  bars,source,e:=resilientDaily(ctx,code,dailyProviders(true),dailyBreaker,time.Now)
  if e==nil{mu.Lock();histories[code]=series{bars,source};mu.Unlock()}
 }}()}
 wg.Wait()
 for _,r:=range reports{if r.Status=="done"{s:=histories[r.Stock.Code];batch.Rows=append(batch.Rows,evaluateReport(r,s.bars,s.source,cutoff,now.Location()))}}
 batch.Groups,batch.Forecast=summarizeEvaluation(batch.Rows)
 batch.StrategyEvaluation=summarizeStrategyEvaluation(reports,batch.Rows,now.Location())
 batch.EvaluatedAt=shanghaiNow()
 b,e:=json.Marshal(batch)
 if e==nil{_,e=a.db.Exec("INSERT INTO settings(key,value) VALUES('evaluation_result',?) ON CONFLICT(key) DO UPDATE SET value=excluded.value",b)}
 if e!=nil{log.Print("evaluation save: ",e)}
}
func(a *App)evaluationLoop(){
 ticker:=time.NewTicker(time.Minute);defer ticker.Stop()
 attempted:=""
 for range ticker.C{
  now:=shanghaiNow();day:=now.Format("2006-01-02")
  if !a.calendar.isTradingDay(now)||now.Format("15:04")<"18:30"||attempted==day{continue}
  enabled,e:=a.evaluationAuto();if e!=nil||!enabled{continue}
  prev,e:=a.evaluationResult();if e!=nil{continue}
  if prev!=nil&&prev.EvaluatedAt.In(now.Location()).Format("2006-01-02")==day{attempted=day;continue}
  if a.startEvaluation(){attempted=day}
 }
}
func(a *App)evaluationAPI(w http.ResponseWriter,r *http.Request){
 switch{
 case r.Method=="GET"&&r.URL.Path=="/api/evaluation":
  auto,e:=a.evaluationAuto();if e!=nil{fail(w,500,"验证设置读取失败");return}
  result,e:=a.evaluationResult();if e!=nil{fail(w,500,"验证结果读取失败");return}
  busy:=!a.evaluationMu.TryLock();if !busy{a.evaluationMu.Unlock()}
  write(w,200,map[string]any{"auto":auto,"busy":busy,"result":result})
 case r.Method=="POST"&&r.URL.Path=="/api/evaluation/run":
  if !a.startEvaluation(){fail(w,409,"历史验证正在执行");return}
  write(w,202,map[string]bool{"accepted":true})
 case r.Method=="PUT"&&r.URL.Path=="/api/evaluation":
  var input struct{Auto *bool `json:"auto"`}
  dec:=json.NewDecoder(http.MaxBytesReader(w,r.Body,1024));dec.DisallowUnknownFields()
  if dec.Decode(&input)!=nil||input.Auto==nil{fail(w,400,"验证设置无效");return}
  val:="false";if *input.Auto{val="true"}
  if _,e:=a.db.Exec("INSERT INTO settings(key,value) VALUES('evaluation_auto',?) ON CONFLICT(key) DO UPDATE SET value=excluded.value",val);e!=nil{fail(w,500,"验证设置保存失败");return}
  write(w,200,map[string]bool{"ok":true})
 default:fail(w,404,"接口不存在")
 }
}
