package main

import (
	"testing"
)

func TestNoticeClassificationNeutralState(t *testing.T){
	a:=Announcement{Title:"关于股东提前终止减持计划及解除质押的公告"}
	e:=classifyNotice(a)
	if e.Priority!="high"||len(e.Tags)!=2||e.Tags[0].Key!="reduction"||e.Tags[1].Key!="pledge"{t.Fatalf("tags %+v",e)}
	b:=classifyNotice(Announcement{Title:"关于未发生重大诉讼的说明"})
	if b.Priority!="high"||len(b.Tags)!=1||b.Tags[0].Key!="dispute"{t.Fatalf("topic %+v",b)}
	c:=classifyNotice(Announcement{Title:"董事会会议决议公告",Excerpt:"减持"})
	if c.Priority!="unclassified"||len(c.Tags)!=0{t.Fatal("body incorrectly treated as title evidence")}
}

func TestNoticePriorityOrder(t *testing.T){
	rows:=[]Announcement{{Title:"董事会决议",Date:"2026-11-29"},{Title:"股份回购",Date:"2026-11-28"},{Title:"减持计划",Date:"2026-11-20"},{Title:"业绩预告",Date:"2026-11-27"},{Title:"年度报告",Date:"2026-11-26"},{Title:"行政处罚",Date:"2026-11-25"}}
	want:=[]int{3,5,2,1,4}
	got:=noticeDetailOrder(rows)
	if len(got)!=len(want){t.Fatal(got)}
	for i,v:=range want{if got[i]!=v{t.Fatalf("order %v",got)}}
}

func TestNoticeReviewEvidence(t *testing.T){
	a:=Announcement{ID:"AN202411010000001",Title:"业绩预告",Date:"2024-11-01",URL:"https://data.eastmoney.com/notices/detail/002185/AN202411010000001.html",Excerpt:"部分",ExcerptStatus:"first_page_excerpt"}
	b:=Announcement{ID:"AN202411020000002",Title:"会议决议",Date:"2024-11-02"}
	c:=&CompanyContext{Announcements:[]Announcement{b,a,a,{ID:"invalid",Title:"减持"}}}
	v:=buildNoticeReview(c)
	if v==nil||v.Total!=2||v.PriorityCount!=1||v.ExcerptCount!=1||v.Events[0].ID!=a.ID||v.Events[0].URL!=a.URL{t.Fatalf("review %+v",v)}
	r:=decisionFixture();r.Company=c
	d:=buildDecision(r)
	if d.Notices==nil||checkByKey(d.Checklist,"announcement").Status!="watch"||d.Coverage!=31{t.Fatal("integration")}
	if buildNoticeReview(nil)!=nil{t.Fatal("missing review")}
}
