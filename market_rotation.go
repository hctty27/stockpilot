package main

import (
 "context"
 "encoding/json"
 "errors"
 "fmt"
 "math"
 "net/url"
 "sort"
 "strconv"
 "strings"
 "sync"
 "time"
)

const allAShareFilter="m:0+t:6,m:0+t:80,m:1+t:2,m:1+t:23,m:0+t:81+s:2048"
const allASharePageSize=100

type AllMarketStats struct {
 Universe string `json:"universe"`
 Total int `json:"total"`
 Active int `json:"active"`
 NoTrade int `json:"no_trade"`
 Up int `json:"up"`
 Down int `json:"down"`
 Flat int `json:"flat"`
 LimitUp int `json:"limit_up"`
 LimitDown int `json:"limit_down"`
 TotalAmountCNY float64 `json:"total_amount_cny"`
 AsOf string `json:"as_of,omitempty"`
 TimestampVerified bool `json:"timestamp_verified"`
 Source string `json:"source"`
}
type BoardDailyBar struct {Date string;Close float64}
type BoardRotation struct {
 Code string `json:"code"`
 Name string `json:"name"`
 ChangeTodayPct float64 `json:"change_today_pct"`
 Return5D float64 `json:"return_5d_pct"`
 Return10D float64 `json:"return_10d_pct"`
 AsOf string `json:"as_of"`
}
type IndustryRotation struct {
 Day string `json:"day"`
 UniverseCount int `json:"universe_count"`
 CoveredCount int `json:"covered_count"`
 CoveragePct float64 `json:"coverage_pct"`
 Top5D []BoardRotation `json:"top_5d"`
 Bottom5D []BoardRotation `json:"bottom_5d"`
 Top10D []BoardRotation `json:"top_10d"`
 Bottom10D []BoardRotation `json:"bottom_10d"`
}
type StockSectorLinkage struct {
 Day string `json:"day"`
 Industry string `json:"industry"`
 BoardCode string `json:"board_code"`
 StockChangePct *float64 `json:"stock_change_pct,omitempty"`
 IndustryChangePct *float64 `json:"industry_change_pct,omitempty"`
 RelativeDayPct *float64 `json:"relative_day_pct,omitempty"`
 Return5D float64 `json:"return_5d_pct"`
 Return10D float64 `json:"return_10d_pct"`
 Source string `json:"source"`
}
type aSharePage struct {rows []map[string]json.RawMessage;total int;err error}
func fetchASharePage(ctx context.Context,page int)([]map[string]json.RawMessage,int,error){
 q:=url.Values{"pn":{strconv.Itoa(page)},"pz":{strconv.Itoa(allASharePageSize)},"po":{"0"},"fid":{"f12"},"fs":{allAShareFilter},"fltt":{"2"},"np":{"1"},"fields":{"f2,f3,f5,f6,f8,f9,f10,f12,f13,f14,f18,f20,f21,f23,f100,f124"}}
 var response struct{Data *struct{Total int `json:"total"`;Diff json.RawMessage `json:"diff"`} `json:"data"`}
 endpoint:="https://push2.eastmoney.com/api/qt/clist/get?"+q.Encode()
 if e:=readJSON(ctx,"GET",endpoint,"",nil,&response);e!=nil{return nil,0,e}
 if response.Data==nil||response.Data.Total<=0||response.Data.Total>8000{return nil,0,errors.New("全市场股票列表为空或数量异常")}
 rows,e:=decodeBoardRows(response.Data.Diff);if e!=nil{return nil,0,e}
 expected:=allASharePageSize;if remain:=response.Data.Total-(page-1)*allASharePageSize;remain<expected{expected=remain}
 if expected<=0||len(rows)!=expected{return nil,0,fmt.Errorf("全市场第%d页数据不完整",page)}
 return rows,response.Data.Total,nil
}
func marketLimitRatio(code,name string)float64{
 upper:=strings.ToUpper(name)
 if strings.HasPrefix(code,"4")||strings.HasPrefix(code,"8")||strings.HasPrefix(code,"92"){return .30}
 if strings.HasPrefix(code,"300")||strings.HasPrefix(code,"301")||strings.HasPrefix(code,"688")||strings.HasPrefix(code,"689"){return .20}
 if strings.Contains(upper,"ST"){return .05}
 return .10
}
func nearLimitPrice(price,preclose,ratio float64,up bool)bool{
 raw:=preclose*(1+ratio);if !up{raw=preclose*(1-ratio)}
 rounded:=math.Floor(raw*100+.5)/100
 tolerance:=math.Round(math.Abs(raw-rounded)*1e10)/1e10
 return math.Abs(price-rounded)<=tolerance+1e-8
}
func aggregateAShareRows(rows []map[string]json.RawMessage,day string,now time.Time)(*AllMarketStats,error){
 if len(rows)==0||len(rows)>8000{return nil,errors.New("全市场快照数量无效")}
 s:=&AllMarketStats{Universe:"沪深京A股",Total:len(rows),Source:"东方财富全A股列表快照（按A股涨跌停规则计算）"}
 seen:=map[string]bool{};stamps:=[]time.Time{}
 for _,row:=range rows{
  code,name:=quoteString(row["f12"]),strings.TrimSpace(quoteString(row["f14"]))
  if len(code)!=6||name==""||seen[code]{return nil,errors.New("全市场股票代码缺失或重复")}
  for _,r:=range code{if r<'0'||r>'9'{return nil,errors.New("全市场包含非数字股票代码")}}
  seen[code]=true
  amount:=quoteNumber(row["f6"]);price,pre:=quoteNumber(row["f2"]),quoteNumber(row["f18"]);volume:=quoteNumber(row["f5"])
  if amount==nil{
   if (price==nil||!positiveFinite(*price))&&(volume==nil||*volume==0){s.NoTrade++;continue}
   return nil,errors.New("有行情但成交额字段缺失")
  }
  if !validSignal(amount)||*amount<0{return nil,errors.New("全市场成交额字段无效")}
  s.TotalAmountCNY+=*amount
  if *amount==0{s.NoTrade++;continue}
  if !validSignal(price)||*price<=0||!validSignal(pre)||*pre<=0{return nil,errors.New("有成交股票缺少有效现价或昨收")}
  if stamp:=quoteNumber(row["f124"]);validSignal(stamp)&&*stamp>0{
   if *stamp>float64(now.Add(time.Minute).Unix()){return nil,errors.New("全市场行情时间来自未来")}
   t:=time.Unix(int64(*stamp),0).In(shanghaiNow().Location())
   if t.Format("2006-01-02")!=day{return nil,errors.New("全市场行情日期与复盘日期不一致")}
   stamps=append(stamps,t)
  }
  s.Active++
  if *price>*pre{s.Up++}else if *price<*pre{s.Down++}else{s.Flat++}
  ratio:=marketLimitRatio(code,name)
  if nearLimitPrice(*price,*pre,ratio,true){s.LimitUp++}
  if nearLimitPrice(*price,*pre,ratio,false){s.LimitDown++}
 }
 if s.Active==0||s.Up+s.Down+s.Flat!=s.Active||!positiveFinite(s.TotalAmountCNY){return nil,errors.New("全市场统计未通过完整性校验")}
 if len(stamps)>0{
  min,max:=stamps[0],stamps[0]
  for _,t:=range stamps[1:]{if t.Before(min){min=t};if t.After(max){max=t}}
  s.AsOf=max.Format(time.RFC3339)
  s.TimestampVerified=len(stamps)*10>=s.Active*9&&min.Hour()*60+min.Minute()>=900
 }
 return s,nil
}
func fetchEastmoneyMarketStats(parent context.Context,day string,now time.Time)(*AllMarketStats,error){
 ctx,cancel:=context.WithTimeout(parent,38*time.Second);defer cancel()
 first,total,e:=fetchASharePage(ctx,1);if e!=nil{return nil,e}
 pages:=(total+allASharePageSize-1)/allASharePageSize
 rows:=make([]map[string]json.RawMessage,0,total);rows=append(rows,first...)
 if pages>1{
  jobs:=make(chan int,pages-1);results:=make(chan aSharePage,pages-1)
  for p:=2;p<=pages;p++{jobs<-p};close(jobs)
  workers:=4;if pages-1<workers{workers=pages-1}
  var wg sync.WaitGroup
  for i:=0;i<workers;i++{wg.Add(1);go func(){defer wg.Done();for page:=range jobs{
   attempt,stop:=context.WithTimeout(ctx,7*time.Second);data,n,err:=fetchASharePage(attempt,page);stop()
   results<-aSharePage{data,n,err}
  }}()}
  wg.Wait();close(results)
  for result:=range results{if result.err!=nil{return nil,result.err};if result.total!=total{return nil,errors.New("全市场分页期间股票总数发生变化")};rows=append(rows,result.rows...)}
 }
 if len(rows)!=total{return nil,fmt.Errorf("全市场快照不完整：取得%d/%d",len(rows),total)}
 return aggregateAShareRows(rows,day,now)
}

var industryCatalogCache=struct{sync.Mutex;at time.Time;rows []BoardPulse}{}
func fetchIndustryCatalog(ctx context.Context)([]BoardPulse,error){
 industryCatalogCache.Lock()
 if len(industryCatalogCache.rows)>0&&time.Since(industryCatalogCache.at)<5*time.Minute{out:=append([]BoardPulse(nil),industryCatalogCache.rows...);industryCatalogCache.Unlock();return out,nil}
 industryCatalogCache.Unlock()
 q:=url.Values{"pn":{"1"},"pz":{"100"},"po":{"1"},"fid":{"f3"},"fs":{"m:90+t:2+f:!50"},"fltt":{"2"},"np":{"1"},"fields":{"f12,f14,f3"}}
 var response struct{Data *struct{Total int `json:"total"`;Diff json.RawMessage `json:"diff"`} `json:"data"`}
 if e:=readJSON(ctx,"GET","https://push2.eastmoney.com/api/qt/clist/get?"+q.Encode(),"",nil,&response);e!=nil{return nil,e}
 if response.Data==nil||response.Data.Total<=0||response.Data.Total>200{return nil,errors.New("行业板块目录无效")}
 rows,e:=decodeBoardRows(response.Data.Diff);if e!=nil{return nil,e}
 out:=[]BoardPulse{};seen:=map[string]bool{}
 for _,r:=range rows{code,name:=quoteString(r["f12"]),strings.TrimSpace(quoteString(r["f14"]));if !boardCode.MatchString(code)||name==""||seen[code]{continue};seen[code]=true;out=append(out,BoardPulse{Code:code,Name:name,Change:quoteNumber(r["f3"])})}
 if len(out)!=response.Data.Total{return nil,fmt.Errorf("行业目录不完整：取得%d/%d",len(out),response.Data.Total)}
 industryCatalogCache.Lock();industryCatalogCache.rows=append([]BoardPulse(nil),out...);industryCatalogCache.at=time.Now();industryCatalogCache.Unlock()
 return out,nil
}
func parseBoardDaily(rows []string,day string)([]BoardDailyBar,error){
 out:=make([]BoardDailyBar,0,len(rows))
 for _,row:=range rows{f:=strings.Split(row,",");if len(f)<3{continue};if _,e:=time.Parse("2006-01-02",f[0]);e!=nil{continue};close:=marketNumber(f[2]);if !validSignal(close)||*close<=0{continue};if f[0]>day{continue};out=append(out,BoardDailyBar{f[0],*close})}
 sort.Slice(out,func(i,j int)bool{return out[i].Date<out[j].Date})
 unique:=out[:0];for _,v:=range out{if len(unique)>0&&unique[len(unique)-1].Date==v.Date{return nil,errors.New("板块日K日期重复")};unique=append(unique,v)}
 if len(unique)<11||unique[len(unique)-1].Date!=day{return nil,errors.New("板块日K不足11根或最新日期不匹配")}
 return unique,nil
}
var boardHistoryCache=struct{sync.Mutex;values map[string]struct{at time.Time;bars []BoardDailyBar}}{values:map[string]struct{at time.Time;bars []BoardDailyBar}{}}
func fetchBoardDaily(ctx context.Context,code,day string)([]BoardDailyBar,error){
 if !boardCode.MatchString(code){return nil,errors.New("无效行业板块代码")}
 key:=code+":"+day
 boardHistoryCache.Lock();if v,ok:=boardHistoryCache.values[key];ok&&time.Since(v.at)<5*time.Minute{out:=append([]BoardDailyBar(nil),v.bars...);boardHistoryCache.Unlock();return out,nil};boardHistoryCache.Unlock()
 q:=url.Values{"secid":{"90."+code},"klt":{"101"},"fqt":{"0"},"lmt":{"11"},"end":{strings.ReplaceAll(day,"-","")},"fields1":{"f1,f2,f3,f4,f5,f6"},"fields2":{"f51,f52,f53,f54,f55,f56,f57,f58,f59,f60,f61"}}
 var response struct{Data *struct{Code string `json:"code"`;Klines []string `json:"klines"`} `json:"data"`}
 endpoint:="https://push2his.eastmoney.com/api/qt/stock/kline/get?"+q.Encode()
 if e:=readJSON(ctx,"GET",endpoint,"",nil,&response);e!=nil{return nil,e}
 if response.Data==nil||(response.Data.Code!=""&&response.Data.Code!=code&&response.Data.Code!="90."+code){return nil,errors.New("行业板块日K代码不匹配")}
 bars,e:=parseBoardDaily(response.Data.Klines,day);if e!=nil{return nil,e}
 boardHistoryCache.Lock();if len(boardHistoryCache.values)>500{boardHistoryCache.values=map[string]struct{at time.Time;bars []BoardDailyBar}{}};boardHistoryCache.values[key]=struct{at time.Time;bars []BoardDailyBar}{time.Now(),append([]BoardDailyBar(nil),bars...)};boardHistoryCache.Unlock()
 return bars,nil
}
func buildIndustryRotation(catalog []BoardPulse,histories map[string][]BoardDailyBar,day string)*IndustryRotation{
 out:=&IndustryRotation{Day:day,UniverseCount:len(catalog),Top5D:[]BoardRotation{},Bottom5D:[]BoardRotation{},Top10D:[]BoardRotation{},Bottom10D:[]BoardRotation{}}
 rows:=[]BoardRotation{}
 for _,b:=range catalog{bars:=histories[b.Code];if len(bars)<11||bars[len(bars)-1].Date!=day{continue};last:=bars[len(bars)-1].Close;five:=100*(last/bars[len(bars)-6].Close-1);ten:=100*(last/bars[len(bars)-11].Close-1);if !validSignal(&five)||!validSignal(&ten){continue};dayChange:=100*(last/bars[len(bars)-2].Close-1);rows=append(rows,BoardRotation{Code:b.Code,Name:b.Name,ChangeTodayPct:dayChange,Return5D:five,Return10D:ten,AsOf:day})}
 out.CoveredCount=len(rows);if out.UniverseCount>0{out.CoveragePct=100*float64(out.CoveredCount)/float64(out.UniverseCount)}
 sort.Slice(rows,func(i,j int)bool{if rows[i].Return5D==rows[j].Return5D{return rows[i].Code<rows[j].Code};return rows[i].Return5D>rows[j].Return5D})
 copyRows:=func(a []BoardRotation)[]BoardRotation{return append([]BoardRotation(nil),a...)}
 if len(rows)>5{out.Top5D=copyRows(rows[:5]);out.Bottom5D=copyRows(rows[len(rows)-5:])}else{out.Top5D=copyRows(rows);out.Bottom5D=copyRows(rows)}
 sort.Slice(rows,func(i,j int)bool{if rows[i].Return10D==rows[j].Return10D{return rows[i].Code<rows[j].Code};return rows[i].Return10D>rows[j].Return10D})
 if len(rows)>5{out.Top10D=copyRows(rows[:5]);out.Bottom10D=copyRows(rows[len(rows)-5:])}else{out.Top10D=copyRows(rows);out.Bottom10D=copyRows(rows)}
 return out
}
func fetchIndustryRotation(parent context.Context,day string)(*IndustryRotation,error){
 ctx,cancel:=context.WithTimeout(parent,42*time.Second);defer cancel()
 catalog,e:=fetchIndustryCatalog(ctx);if e!=nil{return nil,e}
 jobs:=make(chan BoardPulse,len(catalog));results:=make(chan struct{code string;bars []BoardDailyBar;err error},len(catalog))
 for _,b:=range catalog{jobs<-b};close(jobs)
 workers:=4;if len(catalog)<workers{workers=len(catalog)}
 var wg sync.WaitGroup
 for i:=0;i<workers;i++{wg.Add(1);go func(){defer wg.Done();for b:=range jobs{attempt,stop:=context.WithTimeout(ctx,7*time.Second);bars,err:=fetchBoardDaily(attempt,b.Code,day);stop();results<-struct{code string;bars []BoardDailyBar;err error}{b.Code,bars,err}}}()}
 wg.Wait();close(results)
 histories:=map[string][]BoardDailyBar{}
 for r:=range results{if r.err==nil{histories[r.code]=r.bars}}
 rotation:=buildIndustryRotation(catalog,histories,day)
 if rotation.CoveredCount==0{return rotation,errors.New("没有取得有效的行业多日历史")}
 if rotation.CoveragePct<75{return rotation,fmt.Errorf("仅覆盖%.1f%%行业板块",rotation.CoveragePct)}
 return rotation,nil
}
func fetchStockSectorLinkage(ctx context.Context,q MarketQuote,day string)(*StockSectorLinkage,error){
 industry:=strings.TrimSpace(q.Industry);if industry==""{return nil,errors.New("个股行情未提供所属行业")}
 catalog,e:=fetchIndustryCatalog(ctx);if e!=nil{return nil,e}
 var matched *BoardPulse
 for i:=range catalog{if strings.EqualFold(strings.TrimSpace(catalog[i].Name),industry){v:=catalog[i];matched=&v;break}}
 if matched==nil{return nil,errors.New("所属行业未匹配到东方财富行业板块目录")}
 bars,e:=fetchBoardDaily(ctx,matched.Code,day);if e!=nil{return nil,e}
 last:=bars[len(bars)-1].Close;five:=100*(last/bars[len(bars)-6].Close-1);ten:=100*(last/bars[len(bars)-11].Close-1)
 v:=&StockSectorLinkage{Day:day,Industry:matched.Name,BoardCode:matched.Code,Return5D:five,Return10D:ten,Source:"东方财富行业标签及板块日K"}
 dayChange:=100*(last/bars[len(bars)-2].Close-1);v.IndustryChangePct=&dayChange
 if validSignal(q.Change)&&q.AsOf!=""&&v.IndustryChangePct!=nil{if stamp,e:=time.Parse(time.RFC3339,q.AsOf);e==nil&&stamp.In(shanghaiNow().Location()).Format("2006-01-02")==day{x:=*q.Change;v.StockChangePct=&x;d:=x-*v.IndustryChangePct;v.RelativeDayPct=&d}}
 return v,nil
}
