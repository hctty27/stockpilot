package main

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func checkByKey(c *TradingChecklist,key string)TradingCheck{
	for _,item:=range c.Items{if item.Key==key{return item}}
	return TradingCheck{}
}

func TestChecklistConditionsAndMissing(t *testing.T){
	r:=decisionFixture()
	d:=buildDecision(r)
	c:=d.Checklist
	if c==nil||len(c.Items)!=10{t.Fatalf("checklist %+v",c)}
	for _,key:=range []string{"chips","profit","flow","news","announcement"}{if checkByKey(c,key).Status!="unknown"{t.Fatalf("missing input not unknown: %s",key)}}
	if checkByKey(c,"trend").Status!="pass"||checkByKey(c,"chase").Status!="pass"{t.Fatal("bullish checks")}
	total:=0;for _,n:=range c.Counts{total+=n};if total!=len(c.Items){t.Fatal("counts")}
	if _,e:=json.Marshal(c);e!=nil{t.Fatal(e)}
	if d.Coverage!=31{t.Fatal("score changed")}
}

func TestChecklistAfterChipAndRisk(t *testing.T){
	r:=decisionFixture()
	r.Indicators.MA5=13;r.Indicators.MA10=12.7;r.Indicators.MA20=12.1
	r.Company=&CompanyContext{Financials:[]FinancialPeriod{{Period:"2026-09-30",NetProfit:numptr(-1)}},Announcements:[]Announcement{{Title:"公告"}}}
	d:=buildDecision(r)
	d.Chips=&ChipDistribution{Date:d.Date,SeedResidualPct:12}
	d.ATRPercent=5
	c:=buildTradingChecklist(r,d)
	for _,key:=range []string{"chase","profit","volatility"}{if checkByKey(c,key).Status!="fail"{t.Fatalf("expected fail: %s %+v",key,c)}}
	for _,key:=range []string{"chips","announcement"}{if checkByKey(c,key).Status!="watch"{t.Fatalf("expected watch: %s",key)}}
	d.Chips.Date="2020-01-01"
	if checkByKey(buildTradingChecklist(r,d),"chips").Status!="unknown"{t.Fatal("stale chips")}
}

func TestChecklistNewsDates(t *testing.T){
	r:=Report{Created:time.Date(2026,11,30,1,0,0,0,time.UTC),News:[]News{{Date:"2026-11-27"},{Date:"2026-11-26"},{Date:"2026-12-01"},{Date:""},{Date:"2026-11-30T02:00:00Z"},{Date:"2026-11-29T20:00:00Z"}}}
	status,detail:=checkNewsFreshness(r)
	if status!="watch"||!strings.Contains(detail,"2 条，较早 1 条，日期未知或未来 3 条"){t.Fatalf("%s %s",status,detail)}
	r.News=[]News{{Date:"yesterday"}}
	if s,_:=checkNewsFreshness(r);s!="unknown"{t.Fatal("ambiguous date accepted")}
}
