package main

import (
 "errors"
 "net/url"
 "sync"
 "time"
)

type SourceHealth struct{
 Name string `json:"name"`
 Calls uint64 `json:"calls"`
 Success uint64 `json:"success"`
 Failed uint64 `json:"failed"`
 Limited uint64 `json:"limited"`
 MeanMS float64 `json:"mean_ms"`
 LastMS int64 `json:"last_ms"`
 LastAt time.Time `json:"last_at"`
 LastStatus string `json:"last_status"`
}
var sourceStats=struct{sync.Mutex;rows map[string]SourceHealth}{rows:map[string]SourceHealth{}}
var sourceNames=[]string{"东方财富行情","东方财富财务","东方财富公告","东方财富搜索","腾讯财经","新浪财经","Tushare","腾讯财经 前复权","东方财富 前复权","Tushare 前复权","Tavily","Brave","博查","SerpAPI","MiniMax Search","SearXNG","AI","Telegram"}
func sourceCategory(endpoint string,ai bool)string{
 u,e:=url.Parse(endpoint);if e!=nil{return ""}
 h:=u.Hostname()
 switch h{
 case "push2.eastmoney.com","push2his.eastmoney.com","push2delay.eastmoney.com","push2ex.eastmoney.com":return "东方财富行情"
 case "datacenter-web.eastmoney.com","datacenter.eastmoney.com":return "东方财富财务"
 case "np-anotice-stock.eastmoney.com","np-cnotice-stock.eastmoney.com":return "东方财富公告"
 case "search-codetable.eastmoney.com","searchadapter.eastmoney.com":return "东方财富搜索"
 case "qt.gtimg.cn","web.ifzq.gtimg.cn":return "腾讯财经"
 case "api.tushare.pro":return "Tushare"
 case "hq.sinajs.cn":return "新浪财经"
 case "api.tavily.com":return "Tavily"
 case "api.search.brave.com":return "Brave"
 case "api.bochaai.com","api.bocha.cn":return "博查"
 case "serpapi.com":return "SerpAPI"
 case "api.minimaxi.com","api.minimax.io":return "MiniMax Search"
 case "api.telegram.org":return "Telegram"
 }
 if ai{return "AI"};return ""
}
func recordSource(name string,start time.Time,err error){
 if name==""{return}
 ms:=time.Since(start).Milliseconds()
 sourceStats.Lock();defer sourceStats.Unlock()
 v:=sourceStats.rows[name];v.Name=name;v.Calls++;v.LastAt=time.Now();v.LastMS=ms
 v.MeanMS+=(float64(ms)-v.MeanMS)/float64(v.Calls)
 if err==nil{v.Success++;v.LastStatus="ok"}else{
  v.Failed++;v.LastStatus="error"
  var status *httpStatusError
  if errors.As(err,&status)&&status.code==429{v.Limited++;v.LastStatus="limited"}
 }
 sourceStats.rows[name]=v
}
func sourceHealth()[]SourceHealth{
 sourceStats.Lock();defer sourceStats.Unlock()
 out:=make([]SourceHealth,0,len(sourceNames))
 for _,name:=range sourceNames{v:=sourceStats.rows[name];v.Name=name;out=append(out,v)}
 return out
}
