package main

import (
 "context"
 "errors"
 "io"
 "net/http"
 "strings"
 "time"
)

// Tencent uses a GBK encoded, tilde-delimited response. Only parse ASCII
// numeric fields, symbols and timestamps; do not interpret GBK names.
func parseTencentQuotes(body,code string)(*MarketQuote,[]MarketQuote,error){
 wanted:=map[string]string{marketCode(code):code,"sh000001":"上证指数","sz399001":"深证成指","sz399006":"创业板指"}
 found:=map[string]MarketQuote{}
 for _,line:=range strings.Split(body,";"){
  left,right,ok:=strings.Cut(strings.TrimSpace(line),"=");if !ok{continue}
  sym:=strings.TrimPrefix(left,"v_");name,ok:=wanted[sym];if !ok{continue}
  fields:=strings.Split(strings.Trim(strings.TrimSpace(right),"\""),"~")
  if len(fields)<33||fields[2]!=sym[2:]{continue}
  value:=func(i int)*float64{if i>=len(fields){return nil};return marketNumber(fields[i])}
  scaled:=func(i int,m float64)*float64{p:=value(i);if p==nil{return nil};v:=*p*m;return marketNumberFloat(v)}
  price:=value(3);if price==nil||*price<=0{continue}
  q:=MarketQuote{Code:fields[2],Name:name,Source:"腾讯财经",Price:price,Change:value(32)}
  if t,e:=time.ParseInLocation("20060102150405",fields[30],shanghaiNow().Location());e==nil&&!t.After(time.Now().Add(5*time.Minute)){q.AsOf=t.Format(time.RFC3339)}
  if sym==marketCode(code){
   q.Amount=scaled(37,1e4);q.Turnover=value(38);q.VolumeRatio=value(49)
   q.PE=value(52);q.PB=value(46);q.MarketCap=scaled(45,1e8)
  }
  found[sym]=q
 }
 var stock *MarketQuote
 if q,ok:=found[marketCode(code)];ok{stock=&q}
 var indices []MarketQuote
 for _,sym:=range []string{"sh000001","sz399001","sz399006"}{if q,ok:=found[sym];ok{indices=append(indices,q)}}
 if stock==nil||len(indices)!=3{return stock,indices,errors.New("腾讯个股或指数快照缺失")}
 return stock,indices,nil
}
func marketNumberFloat(v float64)*float64{
 if !validSignal(&v){return nil};return &v
}
func fetchTencentQuotes(ctx context.Context,code string)(stock *MarketQuote,indices []MarketQuote,err error){
 start:=time.Now();defer func(){recordSource("腾讯财经",start,err)}()
 if !codeRE.MatchString(code){return nil,nil,errors.New("无效股票代码")}
 endpoint:="https://qt.gtimg.cn/q="+marketCode(code)+",sh000001,sz399001,sz399006"
 req,e:=http.NewRequestWithContext(ctx,http.MethodGet,endpoint,nil);if e!=nil{return nil,nil,e}
 req.Header.Set("User-Agent","StockPilot/0.1")
 resp,e:=client.Do(req);if e!=nil{return nil,nil,errExternalConnection};defer resp.Body.Close()
 if resp.StatusCode/100!=2{return nil,nil,&httpStatusError{code:resp.StatusCode}}
 b,e:=io.ReadAll(io.LimitReader(resp.Body,65537));if e!=nil{return nil,nil,e};if len(b)>65536{return nil,nil,errors.New("腾讯行情响应过大")}
 return parseTencentQuotes(string(b),code)
}
type quoteFetcher func(context.Context,string)(*MarketQuote,[]MarketQuote,error)
func quoteFallback(ctx context.Context,code string,primary,backup quoteFetcher)(*MarketQuote,[]MarketQuote,error){
 attempt,cancel:=context.WithTimeout(ctx,5*time.Second)
 stock,indices,_:=primary(attempt,code);cancel()
 complete:=func(q *MarketQuote)bool{return q!=nil&&q.Price!=nil&&*q.Price>0&&q.Change!=nil}
 if complete(stock)&&len(indices)==3{
  all:=true;for _,q:=range indices{if !complete(&q){all=false}}
  if all{return stock,indices,nil}
 }
 if ctx.Err()==nil{
  attempt,cancel=context.WithTimeout(ctx,5*time.Second)
  q,other,_:=backup(attempt,code);cancel()
  if stock==nil||(!complete(stock)&&complete(q)){if q!=nil{stock=q}}
  for _,v:=range other{
   found:=false
   for j:=range indices{if indices[j].Code==v.Code{found=true;if !complete(&indices[j])&&complete(&v){indices[j]=v};break}}
   if !found{indices=append(indices,v)}
  }
 }
 if !complete(stock)||len(indices)!=3{return stock,indices,errors.New("东方财富及腾讯财经部分行情缺失")}
 for _,q:=range indices{if !complete(&q){return stock,indices,errors.New("东方财富及腾讯财经部分指数缺失")}}
 return stock,indices,nil
}
