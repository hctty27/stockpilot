package main

import (
 "context"
 "errors"
 "math"
 "os"
 "strings"
 "sync"
 "time"
)

type dailyCircuit struct{ failures int; until time.Time; probe bool }
type dailyCircuitSet struct{mu sync.Mutex; states map[string]dailyCircuit}
var dailyBreaker=&dailyCircuitSet{states:map[string]dailyCircuit{}}
func(c *dailyCircuitSet) allow(name string,now time.Time)bool{
 c.mu.Lock();defer c.mu.Unlock()
 s:=c.states[name]
 if s.probe||now.Before(s.until){return false}
 if !s.until.IsZero(){s.probe=true;c.states[name]=s}
 return true
}
func(c *dailyCircuitSet) finish(name string,now time.Time,err error,canceled bool){
 c.mu.Lock();defer c.mu.Unlock()
 s:=c.states[name];s.probe=false
 if canceled{c.states[name]=s;return}
 if err==nil{delete(c.states,name);return}
 var h *httpStatusError
 limited:=errors.As(err,&h)&&h.code==429
 transient:=limited||errors.Is(err,errExternalConnection)||errors.Is(err,context.DeadlineExceeded)||(h!=nil&&h.code>=500)
 if transient{
  s.failures++
  if limited||s.failures>=3||!s.until.IsZero(){s.until=now.Add(time.Minute)}
 }else{ // A stock-specific or malformed payload must not open a global circuit.
  s.failures=0;s.until=time.Time{}
 }
 c.states[name]=s
}
func dailyProviders(history bool)[]marketProvider{
 a,b:=marketProvider{"腾讯财经 前复权",fetchTencentAdjusted},marketProvider{"东方财富 前复权",fetchEastmoney}
 if history{a,b=b,a}
 p:=[]marketProvider{a,b}
 if strings.TrimSpace(os.Getenv("TUSHARE_TOKEN"))!=""{p=append(p,marketProvider{"Tushare 前复权",fetchTushareAdjusted})}
 return p
}
func validateDailySeries(b []Bar,now time.Time)error{
 if len(b)<35||len(b)>120{return errors.New("有效日线数量不在35至120范围内")}
 today:=now.In(shanghaiNow().Location()).Format("2006-01-02")
 for i,v:=range b{
  if _,e:=time.Parse("2006-01-02",v.Date);e!=nil||v.Date>today||(i>0&&v.Date<=b[i-1].Date){return errors.New("日线日期无效、重复或未来")}
  if !positiveFinite(v.Open)||!positiveFinite(v.Close)||!positiveFinite(v.High)||!positiveFinite(v.Low)||v.High<math.Max(v.Open,v.Close)||v.Low>math.Min(v.Open,v.Close)||v.Volume<0||math.IsNaN(v.Volume)||math.IsInf(v.Volume,0){return errors.New("日线价格或成交量无效")}
 }
 return nil
}
// The expected completed session excludes today's unfinished daily bar.
func expectedCompletedDay(now time.Time,c MarketCalendar)string{
 local:=now.In(shanghaiNow().Location());day:=local
 if local.Hour()*60+local.Minute()<900{day=day.AddDate(0,0,-1)}
 for i:=0;i<370;i++{if c.isTradingDay(day){return day.Format("2006-01-02")};day=day.AddDate(0,0,-1)}
 return ""
}
func dailyDataWarning(b []Bar,now time.Time,c MarketCalendar)string{
 if len(b)==0{return "日线缺失"}
 last:=b[len(b)-1].Date;expected:=expectedCompletedDay(now,c)
 if expected==""||last<expected{return "最新有效日线早于预期已完成交易日（可能停牌或数据延迟），仅作历史观察，不生成五日方向假设"}
 local:=now.In(shanghaiNow().Location())
 if last==local.Format("2006-01-02")&&local.Hour()*60+local.Minute()<900{return "当日日线可能尚未收盘，指标为未完成日线观察"}
 return ""
}
func resilientDaily(ctx context.Context,code string,providers []marketProvider,c *dailyCircuitSet,clock func()time.Time)([]Bar,string,error){
 var failures []string
 var newest []Bar;var newestSource string
 cal,_:=newMarketCalendar(os.Getenv("MARKET_CLOSED_DATES"))
 for _,p:=range providers{
  if ctx.Err()!=nil{return nil,"",ctx.Err()}
  start:=clock()
  if !c.allow(p.name,start){failures=append(failures,p.name+"：熔断冷却");continue}
  attempt,cancel:=context.WithTimeout(ctx,20*time.Second)
  b,e:=p.fetch(attempt,code)
  if e!=nil&&attempt.Err()==context.DeadlineExceeded{e=context.DeadlineExceeded}
  cancel()
  if e==nil{e=validateDailySeries(b,clock())}
  c.finish(p.name,clock(),e,ctx.Err()!=nil)
  if ctx.Err()!=nil{return nil,"",ctx.Err()}
  recordSource(p.name,start,e)
  if e==nil{
   if len(newest)==0||b[len(b)-1].Date>newest[len(newest)-1].Date{newest,newestSource=b,p.name}
   expected:=expectedCompletedDay(clock(),cal)
   if expected!=""&&b[len(b)-1].Date>=expected{return b,p.name,nil}
   failures=append(failures,p.name+"：日线早于预期交易日");continue
  }
  failures=append(failures,p.name+"："+e.Error())
 }
 if len(newest)>0{return newest,newestSource,nil}
 return nil,"",errors.New("所有前复权行情源失败："+strings.Join(failures,"；"))
}
