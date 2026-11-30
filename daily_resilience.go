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
func resilientDaily(ctx context.Context,code string,providers []marketProvider,c *dailyCircuitSet,clock func()time.Time)([]Bar,string,error){
 var failures []string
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
  if e==nil{return b,p.name,nil}
  failures=append(failures,p.name+"："+e.Error())
 }
 return nil,"",errors.New("所有前复权行情源失败："+strings.Join(failures,"；"))
}
