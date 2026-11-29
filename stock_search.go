package main

import (
 "context"
 "encoding/json"
 "errors"
 "net/http"
 "net/url"
 "strings"
 "time"
 "unicode"
 "unicode/utf8"
)

type codeTableRow struct{
 Code string `json:"code"`
 Name string `json:"shortName"`
 Type string `json:"securityTypeName"`
 Market json.RawMessage `json:"market"`
}
type suggestRow struct{
 Code string `json:"Code"`
 Name string `json:"Name"`
 Classify string `json:"Classify"`
 QuoteID string `json:"QuoteID"`
}

func validSearchStock(code,name string)bool{
 return codeRE.MatchString(code)&&strings.TrimSpace(name)!=""&&utf8.RuneCountInString(name)<=40
}
func normalizeSearch(s string)(string,bool){
 s=strings.ToLower(strings.TrimSpace(s))
 n:=utf8.RuneCountInString(s)
 if n<1||n>30{return "",false}
 for _,r:=range s{if !unicode.IsLetter(r)&&!unicode.IsDigit(r)&&r!=' '&&r!='*'&&r!='-'&&r!='.'{return "",false}}
 return s,true
}
func parseCodeTable(rows []codeTableRow)[]Stock{
 out:=make([]Stock,0,10);seen:=map[string]bool{}
 for _,r:=range rows{
  m:=strings.Trim(string(r.Market),"\"")
  if !validSearchStock(r.Code,r.Name)||seen[r.Code]||m+"."+r.Code!=eastSecID(r.Code){continue}
  if (m=="1"&&r.Type!="沪A")||(m=="0"&&r.Type!="深A"){continue}
  out=append(out,Stock{Code:r.Code,Name:strings.TrimSpace(r.Name)});seen[r.Code]=true
  if len(out)==10{break}
 }
 return out
}
func parseSuggestions(rows []suggestRow)[]Stock{
 out:=make([]Stock,0,10);seen:=map[string]bool{}
 for _,r:=range rows{
  if r.Classify!="AStock"||r.QuoteID!=eastSecID(r.Code)||!validSearchStock(r.Code,r.Name)||seen[r.Code]{continue}
  out=append(out,Stock{Code:r.Code,Name:strings.TrimSpace(r.Name)});seen[r.Code]=true
  if len(out)==10{break}
 }
 return out
}
func searchCodeTable(ctx context.Context,q string)([]Stock,error){
 p:=url.Values{"client":{"web"},"clientType":{"webSuggest"},"clientVersion":{"lastest"},"keyword":{q},"pageIndex":{"1"},"pageSize":{"20"}}
 var response struct{Result []codeTableRow `json:"result"`}
 if e:=readJSON(ctx,"GET","https://search-codetable.eastmoney.com/codetable/search/web?"+p.Encode(),"",nil,&response);e!=nil{return nil,e}
 if response.Result==nil{return nil,errors.New("代码表响应无有效结果字段")}
 return parseCodeTable(response.Result),nil
}
func searchSuggest(ctx context.Context,q string)([]Stock,error){
 p:=url.Values{"input":{q},"type":{"14"},"count":{"20"}}
 var response struct{Table *struct{Data []suggestRow `json:"Data"`} `json:"QuotationCodeTable"`}
 if e:=readJSON(ctx,"GET","https://searchadapter.eastmoney.com/api/suggest/get?"+p.Encode(),"",nil,&response);e!=nil{return nil,e}
 if response.Table==nil||response.Table.Data==nil{return nil,errors.New("备用搜索响应不可用")}
 return parseSuggestions(response.Table.Data),nil
}
var stockSearchSlots=make(chan struct{},4)
func searchStocks(ctx context.Context,q string)([]Stock,error){
 if result,ok:=stockSearchCache.get(q,time.Now());ok{return result,nil}
 select{case stockSearchSlots<-struct{}{}:defer func(){<-stockSearchSlots}();case <-ctx.Done():return nil,ctx.Err();default:return nil,errors.New("股票搜索繁忙")}
 for _,fetch:=range []func(context.Context,string)([]Stock,error){searchCodeTable,searchSuggest}{
  if ctx.Err()!=nil{return nil,ctx.Err()}
  attempt,cancel:=context.WithTimeout(ctx,4*time.Second)
  results,e:=fetch(attempt,q);cancel()
  if e==nil&&len(results)>0{stockSearchCache.put(q,results,time.Now());return results,nil}
 }
 // A failed provider and an empty result cannot safely establish that a code does not exist.
 return nil,errors.New("没有取得沪深 A 股搜索结果，请调整关键词或手动添加")
}
func(a *App)stockSearch(w http.ResponseWriter,r *http.Request){
 q,ok:=normalizeSearch(r.URL.Query().Get("q"))
 if !ok{fail(w,400,"请输入 1 至 30 个有效字符");return}
 ctx,cancel:=context.WithTimeout(r.Context(),9*time.Second);defer cancel()
 stocks,e:=searchStocks(ctx,q)
 if e!=nil{fail(w,503,e.Error());return}
 write(w,200,stocks)
}
