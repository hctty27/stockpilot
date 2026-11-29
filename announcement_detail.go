package main

import(
 "context"
 "errors"
 "net/url"
 "strings"
 "time"
)
const maxNoticeExcerpt=1200
type noticeDetail struct{
 ID string `json:"art_code"`
 Date string `json:"notice_date"`
 Content string `json:"notice_content"`
}
func applyNoticeDetail(a Announcement,d noticeDetail)(Announcement,error){
 if d.ID!=a.ID||validCompanyDate(d.Date)!=a.Date{return a,errors.New("公告正文身份或日期不匹配")}
 body:=strings.TrimSpace(d.Content)
 if body==""{return a,errors.New("公告正文为空")}
 a.Excerpt=newsText(body,maxNoticeExcerpt)
 // Only page 1 is retrieved. Always mark as an excerpt even when short.
 a.ExcerptStatus="first_page_excerpt"
 return a,nil
}
func fetchNoticeDetail(ctx context.Context,a Announcement)(Announcement,error){
 if !announcementID.MatchString(a.ID){return a,errors.New("公告编号无效")}
 q:=url.Values{"art_code":{a.ID},"client_source":{"web"},"page_index":{"1"}}
 var v struct{Data *noticeDetail `json:"data"`}
 if e:=readJSON(ctx,"GET","https://np-cnotice-stock.eastmoney.com/api/content/ann?"+q.Encode(),"",nil,&v);e!=nil{return a,e}
 if v.Data==nil{return a,errors.New("公告正文不可用")}
 return applyNoticeDetail(a,*v.Data)
}
func enrichNoticeDetails(ctx context.Context,rows []Announcement)int{
 ctx,cancel:=context.WithTimeout(ctx,10*time.Second);defer cancel()
 failures:=0
 for i:=range rows{
  if i>=3{break}
  rows[i].ExcerptStatus="unavailable"
  if ctx.Err()!=nil{failures++;continue}
  attempt,stop:=context.WithTimeout(ctx,3*time.Second)
  v,e:=fetchNoticeDetail(attempt,rows[i]);stop()
  if e!=nil{failures++;continue}
  rows[i]=v
 }
 return failures
}
