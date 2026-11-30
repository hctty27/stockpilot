package main

import(
 "context"
 "errors"
 "io"
 "net/http"
 "os"
 "strings"
 "time"
)

func parseSinaQuotes(body,code string,now time.Time)(*MarketQuote,[]MarketQuote,error){
 names:=map[string]string{marketCode(code):code,"sh000001":"上证指数","sz399001":"深证成指","sz399006":"创业板指"}
 found:=map[string]MarketQuote{}
 for _,line:=range strings.Split(body,";"){
  left,right,ok:=strings.Cut(strings.TrimSpace(line),"=");if !ok{continue}
  sym:=strings.TrimPrefix(left,"var hq_str_");name,ok:=names[sym];if !ok{continue}
  fields:=strings.Split(strings.Trim(strings.TrimSpace(right),"\""),",")
  if len(fields)<32{continue}
  prev,price:=marketNumber(fields[2]),marketNumber(fields[3])
  if prev==nil||price==nil||*prev<=0||*price<=0{continue}
  ts,e:=time.ParseInLocation("2006-01-02 15:04:05",fields[30]+" "+fields[31],shanghaiNow().Location())
  if e!=nil||ts.After(now.Add(time.Minute)){continue}
  change:=marketNumberFloat(100*(*price / *prev-1));if change==nil{continue}
  q:=MarketQuote{Code:sym[2:],Name:name,Source:"新浪财经",Price:price,Change:change,AsOf:ts.Format(time.RFC3339)}
  if sym==marketCode(code){q.Amount=marketNumber(fields[9]);if q.Amount!=nil&&*q.Amount<0{q.Amount=nil}}
  found[sym]=q
 }
 var stock *MarketQuote;var indices []MarketQuote
 if q,ok:=found[marketCode(code)];ok{stock=&q}
 for _,sym:=range []string{"sh000001","sz399001","sz399006"}{if q,ok:=found[sym];ok{indices=append(indices,q)}}
 if stock==nil||len(indices)!=3{return stock,indices,errors.New("新浪个股或指数快照缺失")}
 return stock,indices,nil
}
func fetchSinaQuotes(ctx context.Context,code string)(stock *MarketQuote,indices []MarketQuote,err error){
 start:=time.Now();defer func(){recordSource("新浪财经",start,err)}()
 if !codeRE.MatchString(code){return nil,nil,errors.New("无效股票代码")}
 req,e:=http.NewRequestWithContext(ctx,http.MethodGet,"https://hq.sinajs.cn/list="+marketCode(code)+",sh000001,sz399001,sz399006",nil);if e!=nil{return nil,nil,e}
 req.Header.Set("Referer","https://finance.sina.com.cn/")
 req.Header.Set("User-Agent","StockPilot/0.1")
 hc:=*client;hc.CheckRedirect=func(*http.Request,[]*http.Request)error{return http.ErrUseLastResponse}
 resp,e:=hc.Do(req);if e!=nil{return nil,nil,errExternalConnection};defer resp.Body.Close()
 if resp.StatusCode/100!=2{return nil,nil,&httpStatusError{code:resp.StatusCode}}
 data,e:=io.ReadAll(io.LimitReader(resp.Body,65537));if e!=nil||len(data)>65536{return nil,nil,errors.New("新浪行情响应不可用")}
 return parseSinaQuotes(string(data),code,time.Now())
}
func newerCompleteQuote(old,next *MarketQuote)bool{
 complete:=func(q *MarketQuote)bool{return q!=nil&&positiveFiniteValue(q.Price)&&validSignal(q.Change)}
 if !complete(next){return false};if !complete(old){return true}
 a,e1:=time.Parse(time.RFC3339,old.AsOf);b,e2:=time.Parse(time.RFC3339,next.AsOf)
 return e2==nil&&(e1!=nil||b.After(a))
}
func positiveFiniteValue(v *float64)bool{return validSignal(v)&&*v>0}
func quoteFallbackWithSina(ctx context.Context,code string,primary,backup quoteFetcher)(*MarketQuote,[]MarketQuote,error){
 return freshQuoteFallback(ctx,code,shanghaiNow(),[]quoteFetcher{primary,backup,fetchSinaQuotes})
}
func freshQuoteFallback(ctx context.Context,code string,now time.Time,providers []quoteFetcher)(*MarketQuote,[]MarketQuote,error){
 var stock *MarketQuote
 indices:=map[string]MarketQuote{}
 names:=[]string{"000001","399001","399006"}
 local:=now.In(shanghaiNow().Location())
 cal,_:=newMarketCalendar(os.Getenv("MARKET_CLOSED_DATES"))
 session:=cal.isTradingDay(local)&&tradingSession(local)
 closeDay:=expectedCompletedDay(local,cal)
 usable:=func(q *MarketQuote)bool{
  if q==nil||!positiveFiniteValue(q.Price)||!validSignal(q.Change){return false}
  if session{return quoteFresh(q,local)}
  if closeDay==""{return false}
  t,e:=time.Parse(time.RFC3339,q.AsOf);if e!=nil||t.After(now.Add(time.Minute)){return false}
  return closeQuote(*q,closeDay,local.Location())||t.In(local.Location()).Format("2006-01-02")==local.Format("2006-01-02")
 }
 merge:=func(old,next *MarketQuote)*MarketQuote{
  if next==nil||!positiveFiniteValue(next.Price)||!validSignal(next.Change){return old}
  if old==nil||!positiveFiniteValue(old.Price)||!validSignal(old.Change)||(!usable(old)&&usable(next))||newerCompleteQuote(old,next){return next}
  return old
 }
 ordered:=func()[]MarketQuote{out:=[]MarketQuote{};for _,code:=range names{if q,ok:=indices[code];ok{out=append(out,q)}};return out}
 complete:=func()bool{if !usable(stock){return false};for _,code:=range names{q,ok:=indices[code];if !ok||!usable(&q){return false}};return true}
 for _,fetch:=range providers{
  if ctx.Err()!=nil{break}
  attempt,cancel:=context.WithTimeout(ctx,3500*time.Millisecond)
  q,other,_:=fetch(attempt,code);cancel()
  if q!=nil&&q.Code==code{stock=merge(stock,q)}
  for _,v:=range other{
   if v.Code!="000001"&&v.Code!="399001"&&v.Code!="399006"{continue}
   old:=indices[v.Code];if merged:=merge(&old,&v);merged!=nil{indices[v.Code]=*merged}
  }
  if complete(){return stock,ordered(),nil}
 }
 return stock,ordered(),errors.New("行情快照缺失或时效未核实，保留已取得数据")
}
