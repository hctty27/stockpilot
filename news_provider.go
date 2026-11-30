package main

import (
 "context"
 "encoding/json"
 "errors"
 "io"
 "net/http"
 "net/url"
 "strings"
 "time"
)
func newsText(s string,max int)string{
 r:=[]rune(strings.TrimSpace(s));if len(r)>max{r=r[:max]};return string(r)
}
func cleanNews(rows []News,provider string)[]News{
 out:=[]News{};urls:=map[string]bool{};titles:=map[string]bool{}
 for _,n:=range rows{
  u,e:=url.Parse(strings.TrimSpace(n.URL))
  if e!=nil||(u.Scheme!="http"&&u.Scheme!="https")||u.Hostname()==""||u.User!=nil||len(n.URL)>2048{continue}
  u.Fragment="";q:=u.Query();for k:=range q{if strings.HasPrefix(strings.ToLower(k),"utm_"){q.Del(k)}};u.RawQuery=q.Encode()
  n.Title=newsText(n.Title,300);n.Content=newsText(n.Content,1600)
  key:=strings.ToLower(strings.Join(strings.Fields(n.Title)," "))
  if key==""||titles[key]||urls[u.String()]{continue}
  n.URL=u.String();n.Provider=provider;n.Date=newsText(n.Date,80)
  if !newsDateUsable(n.Date,time.Now()){continue}
  urls[n.URL]=true;titles[key]=true;out=append(out,n)
  if len(out)==5{break}
 }
 return out
}
func braveNews(ctx context.Context,s Stock,key string)(rowsOut []News,err error){
 start:=time.Now();defer func(){recordSource("Brave",start,err)}()
 q:=url.Values{"q":{s.Name+" "+s.Code+" 股票 新闻 财报"},"count":{"10"},"freshness":{"pw"},"country":{"ALL"},"search_lang":{"zh-hans"}}
 req,e:=http.NewRequestWithContext(ctx,http.MethodGet,"https://api.search.brave.com/res/v1/news/search?"+q.Encode(),nil)
 if e!=nil{return nil,e}
 req.Header.Set("Accept","application/json");req.Header.Set("X-Subscription-Token",key)
 // Do not follow a redirect with a provider credential.
 hc:=&http.Client{Transport:client.Transport,Timeout:15*time.Second,CheckRedirect:func(*http.Request,[]*http.Request)error{return http.ErrUseLastResponse}}
 resp,e:=hc.Do(req);if e!=nil{return nil,errExternalConnection};defer resp.Body.Close()
 if resp.StatusCode/100!=2{return nil,&httpStatusError{code:resp.StatusCode}}
 var result struct{Results []struct{Title string `json:"title"`;URL string `json:"url"`;Description string `json:"description"`;PageAge string `json:"page_age"`} `json:"results"`}
 if e=json.NewDecoder(io.LimitReader(resp.Body,2<<20)).Decode(&result);e!=nil{return nil,errors.New("Brave 新闻响应无效")}
 rows:=[]News{}
 for _,v:=range result.Results{rows=append(rows,News{Title:v.Title,URL:v.URL,Content:v.Description,Date:v.PageAge})}
 return rows,nil
}
type newsFetcher func(context.Context,Stock,string)([]News,error)
func searchNewsWithFallback(ctx context.Context,s Stock,c RuntimeConfig,tavily,brave newsFetcher)([]News,string,error){
 if c.TavilyKey==""&&c.BraveKey==""{return nil,"",errors.New("未配置新闻接口，报告不含新闻检索结果")}
 var failed []string
 for _,p:=range []struct{name,key string;fetch newsFetcher}{{"Tavily",c.TavilyKey,tavily},{"Brave",c.BraveKey,brave}}{
  if p.key==""{continue}
  if ctx.Err()!=nil{break}
  attempt,cancel:=context.WithTimeout(ctx,10*time.Second)
  rows,e:=p.fetch(attempt,s,p.key);cancel()
  if e==nil{
   rows=cleanNews(rows,p.name)
   if len(rows)>0{return rows,p.name,nil}
  }
  failed=append(failed,p.name)
 }
 return nil,"",errors.New("已配置新闻源未取得有效结果（"+strings.Join(failed,"、")+"），报告不含新闻检索结果")
}
func searchNews(ctx context.Context,s Stock,c RuntimeConfig)([]News,string,error){
 return searchSelectedNews(ctx,s,c,"")
}
