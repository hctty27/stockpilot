package main

import(
 "context"
 "encoding/json"
 "errors"
 "net/http"
 "os"
 "sort"
 "strings"
 "time"
)

type tushareTable struct{
 Fields []string `json:"fields"`
 Items [][]json.RawMessage `json:"items"`
}
func tushareRows(t tushareTable,required []string)([]map[string]json.RawMessage,error){
 return tushareRowsLimit(t,required,500)
}
func tushareRowsLimit(t tushareTable,required []string,maxRows int)([]map[string]json.RawMessage,error){
 if maxRows<=0||len(t.Items)==0||len(t.Items)>maxRows{return nil,errors.New("Tushare 数据数量无效")}
 keys:=map[string]bool{}
 for _,k:=range t.Fields{if keys[k]{return nil,errors.New("Tushare 字段重复")};keys[k]=true}
 for _,k:=range required{if !keys[k]{return nil,errors.New("Tushare 必要字段缺失")}}
 out:=make([]map[string]json.RawMessage,0,len(t.Items))
 for _,row:=range t.Items{
  if len(row)!=len(t.Fields){return nil,errors.New("Tushare 数据字段不匹配")}
  v:=map[string]json.RawMessage{};for i,k:=range t.Fields{v[k]=row[i]};out=append(out,v)
 }
 return out,nil
}
func callTushare(ctx context.Context,token,api string,params map[string]string,fields string)(tushareTable,error){
 var v struct{Code *int `json:"code"`;Data *tushareTable `json:"data"`}
 hc:=*client
 hc.CheckRedirect=func(*http.Request,[]*http.Request)error{return http.ErrUseLastResponse}
 if e:=readJSONWithClient(ctx,&hc,"POST","https://api.tushare.pro","",map[string]any{"api_name":api,"token":token,"params":params,"fields":fields},&v);e!=nil{return tushareTable{},e}
 if v.Code==nil||*v.Code!=0||v.Data==nil{return tushareTable{},errors.New("Tushare 接口拒绝或数据不可用（检查权限）")}
 return *v.Data,nil
}
func buildTushareBars(daily,factors tushareTable,code string)([]Bar,error){
 dr,e:=tushareRows(daily,[]string{"ts_code","trade_date","open","high","low","close","vol"});if e!=nil{return nil,e}
 fr,e:=tushareRows(factors,[]string{"ts_code","trade_date","adj_factor"});if e!=nil{return nil,e}
 fm:=map[string]float64{}
 for _,r:=range fr{
  date:=quoteString(r["trade_date"]);p:=quoteNumber(r["adj_factor"])
  if quoteString(r["ts_code"])!=code||!validSignal(p)||*p<=0{return nil,errors.New("Tushare 复权因子无效")}
  if _,e:=time.Parse("20060102",date);e!=nil{return nil,errors.New("Tushare 复权日期无效")}
  if _,ok:=fm[date];ok{return nil,errors.New("Tushare 复权日期重复")};fm[date]=*p
 }
 sort.Slice(dr,func(i,j int)bool{return quoteString(dr[i]["trade_date"])<quoteString(dr[j]["trade_date"])})
 if len(dr)>120{dr=dr[len(dr)-120:]}
 latest:=fm[quoteString(dr[len(dr)-1]["trade_date"])]
 if !positiveFinite(latest){return nil,errors.New("Tushare 最新日线缺少复权因子")}
 out:=make([]Bar,0,len(dr))
 for _,r:=range dr{
  date:=quoteString(r["trade_date"]);t,e:=time.Parse("20060102",date);factor:=fm[date]
  if e!=nil||quoteString(r["ts_code"])!=code||!positiveFinite(factor){return nil,errors.New("Tushare 日线身份或同日因子不匹配")}
  values:=[]*float64{quoteNumber(r["open"]),quoteNumber(r["close"]),quoteNumber(r["high"]),quoteNumber(r["low"]),quoteNumber(r["vol"])}
  for _,v:=range values{if !validSignal(v){return nil,errors.New("Tushare 日线数值缺失")}}
  ratio:=factor/latest
  out=append(out,Bar{Date:t.Format("2006-01-02"),Open:*values[0]*ratio,Close:*values[1]*ratio,High:*values[2]*ratio,Low:*values[3]*ratio,Volume:*values[4]})
 }
 return out,nil
}
func fetchTushareAdjusted(ctx context.Context,code string)([]Bar,error){
 token:=strings.TrimSpace(os.Getenv("TUSHARE_TOKEN"))
 if token==""||!codeRE.MatchString(code){return nil,errors.New("Tushare 未配置或股票代码无效")}
 now:=shanghaiNow()
 symbol:=financialSecuCode(code)
 params:=map[string]string{"ts_code":symbol,"start_date":now.AddDate(0,0,-240).Format("20060102"),"end_date":now.Format("20060102")}
 d,e:=callTushare(ctx,token,"daily",params,"ts_code,trade_date,open,high,low,close,vol");if e!=nil{return nil,e}
 a,e:=callTushare(ctx,token,"adj_factor",params,"ts_code,trade_date,adj_factor");if e!=nil{return nil,e}
 return buildTushareBars(d,a,symbol)
}
