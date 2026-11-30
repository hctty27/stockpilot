package main

import (
	"sort"
	"strings"
)

type NoticeTag struct {
	Key string `json:"key"`
	Label string `json:"label"`
	Keyword string `json:"keyword"`
}
type NoticeEvent struct {
	ID string `json:"id"`
	Title string `json:"title"`
	Date string `json:"date"`
	URL string `json:"url"`
	Priority string `json:"priority"`
	Tags []NoticeTag `json:"tags"`
	HasExcerpt bool `json:"has_excerpt"`
}
type NoticeReview struct {
	Version string `json:"version"`
	Total int `json:"total"`
	PriorityCount int `json:"priority_count"`
	ExcerptCount int `json:"excerpt_count"`
	Events []NoticeEvent `json:"events"`
}

type noticeRule struct {
	key,label string
	high bool
	words []string
}

var noticeRules=[]noticeRule{
	{"regulatory","监管与处罚",true,[]string{"行政处罚","立案调查","立案告知","监管警示","监管函","纪律处分","问询函","警示函"}},
	{"listing_risk","上市及交易风险",true,[]string{"退市","风险警示","终止上市","暂停上市","停牌","复牌"}},
	{"earnings","业绩预告及修正",true,[]string{"业绩预告","业绩快报","业绩修正","业绩预告修正","业绩预亏"}},
	{"reduction","股东减持相关",true,[]string{"减持"}},
	{"increase","股东增持相关",false,[]string{"增持"}},
	{"buyback","股份回购相关",false,[]string{"回购股份","股份回购","回购公司股份","回购报告书","回购注销"}},
	{"pledge","股份质押相关",true,[]string{"股份质押","股权质押","股票质押","解除质押","质押股份","部分股份质押"}},
	{"unlock","限售解禁相关",true,[]string{"限售股","限售股份","解除限售","解禁"}},
	{"restructure","重大重组及交易",true,[]string{"重大资产重组","资产重组","重大资产购买","重大资产出售","控制权变更"}},
	{"dispute","诉讼与债务事项",true,[]string{"重大诉讼","重大仲裁","债务逾期","债务违约","破产重整","资金占用"}},
	{"contract","重大合同及投资",false,[]string{"重大合同","重大项目","中标","重大投资"}},
	{"dividend","利润分配",false,[]string{"利润分配","权益分派","现金分红"}},
	{"financial_report","定期财务报告",false,[]string{"年度报告","半年度报告","季度报告","年报","半年报","季报"}},
}

func classifyNotice(a Announcement)NoticeEvent{
	v:=NoticeEvent{ID:a.ID,Title:a.Title,Date:a.Date,URL:a.URL,Priority:"unclassified",Tags:[]NoticeTag{},HasExcerpt:a.ExcerptStatus=="first_page_excerpt"&&strings.TrimSpace(a.Excerpt)!=""}
	for _,rule:=range noticeRules{
		// Only title matches. A keyword describes a topic, not event polarity or completion.
		for _,word:=range rule.words{
			if !strings.Contains(a.Title,word){continue}
			v.Tags=append(v.Tags,NoticeTag{rule.key,rule.label,word})
			if rule.high{v.Priority="high"}else if v.Priority=="unclassified"{v.Priority="normal"}
			break
		}
	}
	return v
}

func noticePriority(s string)int{
	switch s{case "high":return 2;case "normal":return 1;default:return 0}
}

func noticeDetailOrder(rows []Announcement)[]int{
	indices:=make([]int,len(rows))
	events:=make([]NoticeEvent,len(rows))
	for i,a:=range rows{indices[i]=i;events[i]=classifyNotice(a)}
	sort.SliceStable(indices,func(i,j int)bool{
		a,b:=events[indices[i]],events[indices[j]]
		if a.Priority!=b.Priority{return noticePriority(a.Priority)>noticePriority(b.Priority)}
		return a.Date>b.Date
	})
	if len(indices)>5{indices=indices[:5]}
	return indices
}

func buildNoticeReview(c *CompanyContext)*NoticeReview{
	if c==nil||len(c.Announcements)==0{return nil}
	v:=&NoticeReview{Version:"notice-title-v1",Events:[]NoticeEvent{}}
	seen:=map[string]bool{}
	for _,a:=range c.Announcements{
		if !announcementID.MatchString(a.ID)||seen[a.ID]||strings.TrimSpace(a.Title)==""{continue}
		seen[a.ID]=true
		e:=classifyNotice(a)
		v.Events=append(v.Events,e)
		if e.Priority=="high"{v.PriorityCount++}
		if e.HasExcerpt{v.ExcerptCount++}
	}
	v.Total=len(v.Events)
	if v.Total==0{return nil}
	sort.SliceStable(v.Events,func(i,j int)bool{
		a,b:=v.Events[i],v.Events[j]
		if a.Priority!=b.Priority{return noticePriority(a.Priority)>noticePriority(b.Priority)}
		return a.Date>b.Date
	})
	return v
}
