package main

import (
 "context"
 "errors"
 "net/http"
 "net/url"
 "os"
 "strings"
 "time"
)

const defaultNewsOrder="tavily,brave,bocha,serpapi,minimax,searxng"

func knownNewsProvider(s string)bool{
 switch s{case "tavily","brave","bocha","serpapi","minimax","searxng":return true};return false
}
func parseNewsOrder(s string)([]string,error){
 if strings.TrimSpace(s)==""{s=defaultNewsOrder}
 ids:=strings.Split(s,",")
 if len(ids)!=6{return nil,errors.New("新闻源顺序必须包含六个不同的供应商")}
 seen:=map[string]bool{}
 for i,id:=range ids{id=strings.TrimSpace(strings.ToLower(id));if !knownNewsProvider(id)||seen[id]{return nil,errors.New("新闻源顺序包含未知或重复供应商")};seen[id]=true;ids[i]=id}
 return ids,nil
}
func effectiveNewsOrder(s string)string{ids,e:=parseNewsOrder(s);if e!=nil{return defaultNewsOrder};return strings.Join(ids,",")}
func searxngEndpoint()string{
 raw:=strings.TrimSpace(os.Getenv("SEARXNG_URL"));if raw==""{return ""}
 u,e:=url.Parse(raw)
 if e!=nil||u.Hostname()==""||u.User!=nil||u.RawQuery!=""||u.Fragment!=""||(u.Scheme!="https"&&u.Scheme!="http"){return ""}
 u.Path=strings.TrimRight(u.Path,"/")+"/search";u.RawPath=""
 return u.String()
}
func newsConfigured(c RuntimeConfig)bool{return c.TavilyKey!=""||c.BraveKey!=""||c.BochaKey!=""||c.SerpAPIKey!=""||c.MiniMaxKey!=""||searxngEndpoint()!=""}
type newsSource struct{id,name,key string;fetch newsFetcher}
func configuredNewsSources(c RuntimeConfig)[]newsSource{
 all:=map[string]newsSource{
  "tavily":{"tavily","Tavily",c.TavilyKey,fetchNews},
  "brave":{"brave","Brave",c.BraveKey,braveNews},
  "bocha":{"bocha","博查",c.BochaKey,bochaNews},
  "serpapi":{"serpapi","SerpAPI",c.SerpAPIKey,serpNews},
  "minimax":{"minimax","MiniMax Search",c.MiniMaxKey,minimaxNews},
  "searxng":{"searxng","SearXNG",searxngEndpoint(),searxNews},
 }
 ids,_:=parseNewsOrder(effectiveNewsOrder(c.NewsOrder))
 out:=[]newsSource{}
 for _,id:=range ids{p:=all[id];if p.key!=""{out=append(out,p)}}
 return out
}
func searchSelectedNews(ctx context.Context,s Stock,c RuntimeConfig,selected string)([]News,string,error){
 sources:=configuredNewsSources(c)
 if selected!=""&&selected!="auto"{
  filtered:=[]newsSource{};for _,p:=range sources{if p.id==selected{filtered=append(filtered,p)}};sources=filtered
 }
 return runNewsSources(ctx,s,sources)
}
func runNewsSources(ctx context.Context,s Stock,sources []newsSource)([]News,string,error){
 if len(sources)==0{return nil,"",errors.New("未配置所选新闻接口，报告不含新闻检索结果")}
 ctx,cancel:=context.WithTimeout(ctx,30*time.Second);defer cancel()
 failed:=[]string{}
 for _,p:=range sources{
  if ctx.Err()!=nil{break}
  attempt,stop:=context.WithTimeout(ctx,6*time.Second)
  rows,e:=p.fetch(attempt,s,p.key);stop()
  if e==nil{if cleaned:=cleanNews(rows,p.name);len(cleaned)>0{return cleaned,p.name,nil}}
  failed=append(failed,p.name)
 }
 return nil,"",errors.New("新闻源未取得有效结果（"+strings.Join(failed,"、")+"），报告不含新闻检索结果")
}
func newsQuery(s Stock)string{return s.Name+" "+s.Code+" 股票 最新公告 财报 新闻"}
func newsDateUsable(s string,now time.Time)bool{
 loc:=shanghaiNow().Location()
 s=strings.TrimSpace(s)
 if t,e:=time.Parse(time.RFC3339,s);e==nil{return !t.After(now.Add(time.Minute))&&!t.Before(now.AddDate(0,0,-14))}
 for _,layout:=range []string{"2006-01-02","2006-01-02 15:04:05","2006-01-02T15:04:05"}{
  if t,e:=time.ParseInLocation(layout,s,loc);e==nil{
   local:=now.In(loc)
   today:=time.Date(local.Year(),local.Month(),local.Day(),0,0,0,0,loc)
   if layout=="2006-01-02"{return !t.After(today)&&!t.Before(today.AddDate(0,0,-14))}
   return !t.After(now.Add(time.Minute))&&!t.Before(now.AddDate(0,0,-14))
  }
 }
 return true // Preserve unknown and relative dates, never fabricate a timestamp.
}
func bochaNews(ctx context.Context,s Stock,key string)([]News,error){
 var v struct{Code int `json:"code"`;Data struct{WebPages struct{Value []struct{Name string `json:"name"`;URL string `json:"url"`;Snippet string `json:"snippet"`;Summary string `json:"summary"`;Date string `json:"datePublished"`} `json:"value"`} `json:"webPages"`} `json:"data"`}
 if e:=readJSONWithClient(ctx,client,"POST","https://api.bochaai.com/v1/web-search",key,map[string]any{"query":newsQuery(s),"freshness":"oneWeek","summary":true,"count":10},&v);e!=nil{return nil,e}
 if v.Code!=200{return nil,errors.New("博查返回业务错误")}
 out:=[]News{}
 for _,n:=range v.Data.WebPages.Value{content:=n.Summary;if content==""{content=n.Snippet};out=append(out,News{Title:n.Name,URL:n.URL,Content:content,Date:n.Date})}
 return out,nil
}
func serpNews(ctx context.Context,s Stock,key string)([]News,error){
 q:=url.Values{"engine":{"google"},"tbm":{"nws"},"q":{newsQuery(s)},"hl":{"zh-cn"},"tbs":{"qdr:w"},"api_key":{key}}
 var v struct{Error string `json:"error"`;News []struct{Title string `json:"title"`;Link string `json:"link"`;Snippet string `json:"snippet"`;Date string `json:"date"`} `json:"news_results"`}
 hc:=*client;hc.CheckRedirect=func(*http.Request,[]*http.Request)error{return http.ErrUseLastResponse}
 if e:=readJSONWithClient(ctx,&hc,"GET","https://serpapi.com/search.json?"+q.Encode(),"",nil,&v);e!=nil{return nil,e}
 if v.Error!=""{return nil,errors.New("SerpAPI 返回业务错误")}
 out:=[]News{};for _,n:=range v.News{out=append(out,News{Title:n.Title,URL:n.Link,Content:n.Snippet,Date:n.Date})};return out,nil
}
func minimaxNews(ctx context.Context,s Stock,key string)([]News,error){
 host:="https://api.minimaxi.com"
 switch strings.ToLower(strings.TrimSpace(os.Getenv("MINIMAX_SEARCH_REGION"))){case "","cn":case "global":host="https://api.minimax.io";default:return nil,errors.New("MiniMax 搜索区域配置无效")}
 var v struct{Base struct{Code int `json:"status_code"`} `json:"base_resp"`;Organic []struct{Title string `json:"title"`;Link string `json:"link"`;Snippet string `json:"snippet"`;Date string `json:"date"`} `json:"organic"`}
 if e:=readJSONWithClient(ctx,client,"POST",host+"/v1/coding_plan/search",key,map[string]string{"q":newsQuery(s)+" 近一周"},&v);e!=nil{return nil,e}
 if v.Base.Code!=0{return nil,errors.New("MiniMax 返回业务错误")}
 out:=[]News{};for _,n:=range v.Organic{out=append(out,News{Title:n.Title,URL:n.Link,Content:n.Snippet,Date:n.Date})};return out,nil
}
func searxNews(ctx context.Context,s Stock,endpoint string)(out []News,err error){
 start:=time.Now();defer func(){recordSource("SearXNG",start,err)}()
 // Endpoint is exclusively deployment-controlled, never settable by API or external content.
 q:=url.Values{"q":{newsQuery(s)},"format":{"json"},"categories":{"news"},"language":{"zh-CN"},"time_range":{"week"}}
 var v struct{Results []struct{Title string `json:"title"`;URL string `json:"url"`;Content string `json:"content"`;Date string `json:"publishedDate"`} `json:"results"`}
 hc:=*client;hc.CheckRedirect=func(*http.Request,[]*http.Request)error{return http.ErrUseLastResponse}
 if e:=readJSONWithClient(ctx,&hc,"GET",endpoint+"?"+q.Encode(),"",nil,&v);e!=nil{return nil,e}
 for _,n:=range v.Results{out=append(out,News{Title:n.Title,URL:n.URL,Content:n.Content,Date:n.Date})};return out,nil
}
