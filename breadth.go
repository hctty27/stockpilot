package main

import(
 "context"
 "encoding/json"
 "errors"
 "math"
 "net/url"
 "strings"
 "time"
)
// These are provider-reported constituent counts, NOT an all-A-share total.
type IndexBreadth struct{
 Code string `json:"code"`
 Name string `json:"name"`
 Up int `json:"up"`
 Down int `json:"down"`
 Flat int `json:"flat"`
 AsOf string `json:"as_of"`
}
func parseBreadth(rows []map[string]json.RawMessage,day string,loc *time.Location)[]IndexBreadth{
 names:=map[string]string{"1.000001":"上证指数","0.399001":"深证成指","0.399006":"创业板指"}
 seen:=map[string]bool{};out:=[]IndexBreadth{}
 for _,r:=range rows{
  code:=strings.Trim(string(r["f13"]),"\"")+"."+quoteString(r["f12"])
  name,ok:=names[code];if !ok||seen[code]{continue}
  up,down,flat,stamp:=quoteNumber(r["f104"]),quoteNumber(r["f105"]),quoteNumber(r["f106"]),quoteNumber(r["f124"])
  valid:=func(p *float64)bool{return validSignal(p)&&*p>=0&&*p<=10000&&math.Trunc(*p)==*p}
  if !valid(up)||!valid(down)||!valid(flat)||!validSignal(stamp)||*stamp<=0||*stamp>float64(time.Now().Add(time.Minute).Unix()){continue}
  t:=time.Unix(int64(*stamp),0).In(loc)
  if t.Format("2006-01-02")!=day||t.Hour()*60+t.Minute()<900||*up+*down+*flat==0{continue}
  seen[code]=true;out=append(out,IndexBreadth{Code:code,Name:name,Up:int(*up),Down:int(*down),Flat:int(*flat),AsOf:t.Format(time.RFC3339)})
 }
 return out
}
func fetchIndexBreadth(ctx context.Context,day string,loc *time.Location)([]IndexBreadth,error){
 q:=url.Values{"secids":{"1.000001,0.399001,0.399006"},"fltt":{"2"},"np":{"1"},"fields":{"f12,f13,f104,f105,f106,f124"}}
 var res struct{Data *struct{Diff []map[string]json.RawMessage `json:"diff"`} `json:"data"`}
 if e:=readJSON(ctx,"GET","https://push2.eastmoney.com/api/qt/ulist.np/get?"+q.Encode(),"",nil,&res);e!=nil{return nil,e}
 if res.Data==nil{return nil,errors.New("指数成分涨跌统计为空")}
 rows:=parseBreadth(res.Data.Diff,day,loc)
 if len(rows)<3{return rows,errors.New("部分指数成分统计缺失")}
 return rows,nil
}
