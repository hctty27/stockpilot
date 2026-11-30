package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
)

type FinancialPeriod struct {
	Period string `json:"period"`
	DisclosureDate string `json:"disclosure_date,omitempty"`
	Revenue *float64 `json:"revenue_cny,omitempty"`
	NetProfit *float64 `json:"parent_net_profit_cny,omitempty"`
	RevenueYoY *float64 `json:"revenue_yoy_pct,omitempty"`
	ProfitYoY *float64 `json:"profit_yoy_pct,omitempty"`
	ROE *float64 `json:"weighted_roe_pct,omitempty"`
	EPS *float64 `json:"basic_eps_cny,omitempty"`
	GrossMargin *float64 `json:"gross_margin_pct,omitempty"`
	CashFlowPerShare *float64 `json:"operating_cash_flow_per_share_cny,omitempty"`
	BookValuePerShare *float64 `json:"book_value_per_share_cny,omitempty"`
	Supplement *FinancialSupplement `json:"supplement,omitempty"`
}

type Announcement struct {
	ID string `json:"id"`
	Title string `json:"title"`
	Date string `json:"date"`
	URL string `json:"url"`
	Excerpt string `json:"excerpt,omitempty"`
	ExcerptStatus string `json:"excerpt_status,omitempty"`
}

type CompanyContext struct {
	Source string `json:"source"`
	FetchedAt time.Time `json:"fetched_at"`
	Financials []FinancialPeriod `json:"financials,omitempty"`
	Announcements []Announcement `json:"announcements,omitempty"`
	Warnings []string `json:"warnings,omitempty"`
}

func validCompanyDate(s string) string {
	if len(s)<10{return ""}
	d:=s[:10]
	if _,err:=time.Parse("2006-01-02",d);err!=nil{return ""}
	if d>shanghaiNow().Format("2006-01-02"){return ""}
	return d
}

func parseFinancials(rows []map[string]json.RawMessage,code string) []FinancialPeriod {
	out:=make([]FinancialPeriod,0,8)
	for _,row:=range rows {
		if quoteString(row["SECURITY_CODE"])!=code{continue}
		period:=validCompanyDate(quoteString(row["REPORTDATE"]))
		disclosed:=validCompanyDate(quoteString(row["NOTICE_DATE"]))
		if period==""||disclosed==""||disclosed<period{continue}
		v:=FinancialPeriod{Period:period,DisclosureDate:disclosed,
			Revenue:quoteNumber(row["TOTAL_OPERATE_INCOME"]),NetProfit:quoteNumber(row["PARENT_NETPROFIT"]),
			RevenueYoY:quoteNumber(row["YSTZ"]),ProfitYoY:quoteNumber(row["SJLTZ"]),
			ROE:quoteNumber(row["WEIGHTAVG_ROE"]),EPS:quoteNumber(row["BASIC_EPS"]),
			GrossMargin:quoteNumber(row["XSMLL"]),CashFlowPerShare:quoteNumber(row["MGJYXJJE"]),
			BookValuePerShare:quoteNumber(row["BPS"])}
		if v.Revenue==nil&&v.NetProfit==nil&&v.ROE==nil&&v.EPS==nil{continue}
		out=append(out,v)
	}
	sort.SliceStable(out,func(i,j int)bool{if out[i].Period==out[j].Period{return out[i].DisclosureDate>out[j].DisclosureDate};return out[i].Period>out[j].Period})
	unique:=out[:0]
	for _,v:=range out{if len(unique)==0||unique[len(unique)-1].Period!=v.Period{unique=append(unique,v)};if len(unique)==8{break}}
	return unique
}

func fetchFinancials(ctx context.Context,code string)([]FinancialPeriod,error){
	if !codeRE.MatchString(code){return nil,errors.New("无效股票代码")}
	q:=url.Values{"reportName":{"RPT_LICO_FN_CPD"},"columns":{"ALL"},"filter":{"(SECURITY_CODE=\""+code+"\")"},"pageNumber":{"1"},"pageSize":{"16"},"sortColumns":{"REPORTDATE"},"sortTypes":{"-1"},"source":{"WEB"},"client":{"WEB"}}
	var response struct{Result *struct{Data []map[string]json.RawMessage `json:"data"`} `json:"result"`}
	if e:=readJSON(ctx,"GET","https://datacenter-web.eastmoney.com/api/data/v1/get?"+q.Encode(),"",nil,&response);e!=nil{return nil,e}
	if response.Result==nil{return nil,errors.New("财务数据为空")}
	out:=parseFinancials(response.Result.Data,code)
	if len(out)==0{return nil,errors.New("无有效已披露财务指标")}
	return out,nil
}

type announcementRow struct{
	ID string `json:"art_code"`
	Title string `json:"title"`
	Date string `json:"notice_date"`
	Codes []struct{Code string `json:"stock_code"`} `json:"codes"`
}
var announcementID=regexp.MustCompile("^AN[0-9]{8,40}$")

func parseAnnouncements(rows []announcementRow,code string)[]Announcement{
	out:=make([]Announcement,0,10)
	seen:=map[string]bool{}
	for _,row:=range rows{
		if !announcementID.MatchString(row.ID)||seen[row.ID]{continue}
		if len(row.Codes)>0{
			match:=false
			for _,v:=range row.Codes{if v.Code==code{match=true;break}}
			if !match{continue}
		}
		date:=validCompanyDate(row.Date)
		title:=strings.TrimSpace(row.Title)
		if date==""||title==""||len([]rune(title))>500{continue}
		seen[row.ID]=true
		out=append(out,Announcement{ID:row.ID,Title:title,Date:date,URL:"https://data.eastmoney.com/notices/detail/"+code+"/"+row.ID+".html"})
	}
	sort.SliceStable(out,func(i,j int)bool{return out[i].Date>out[j].Date})
	if len(out)>10{out=out[:10]}
	return out
}
func fetchAnnouncements(ctx context.Context,code string)([]Announcement,error){
	if !codeRE.MatchString(code){return nil,errors.New("无效股票代码")}
	q:=url.Values{"stock_list":{code},"ann_type":{"A"},"client_source":{"web"},"page_index":{"1"},"page_size":{"20"},"sr":{"-1"}}
	var response struct{Data *struct{List []announcementRow `json:"list"`} `json:"data"`}
	if e:=readJSON(ctx,"GET","https://np-anotice-stock.eastmoney.com/api/security/ann?"+q.Encode(),"",nil,&response);e!=nil{return nil,e}
	if response.Data==nil{return nil,errors.New("公告数据为空")}
	out:=parseAnnouncements(response.Data.List,code)
	if len(out)==0{return nil,errors.New("无有效公告记录")}
	return out,nil
}

func collectCompanyContext(ctx context.Context,code string)*CompanyContext{
	if cached,ok:=companyContextCache.get(code,time.Now());ok{return cached}
	ctxParent:=ctx
	ctx,cancel:=context.WithTimeout(ctx,12*time.Second)
	defer cancel()
	c:=&CompanyContext{Source:"东方财富财务数据中心及公告索引（第三方汇总）"}
	var wg sync.WaitGroup
	var financeErr,noticeErr,supplementErr error
	var supplements map[string]FinancialSupplement
	wg.Add(3)
	go func(){defer wg.Done();supplements,supplementErr=fetchFinancialSupplement(ctx,code)}()
	go func(){defer wg.Done();c.Financials,financeErr=fetchFinancials(ctx,code)}()
	go func(){defer wg.Done();c.Announcements,noticeErr=fetchAnnouncements(ctx,code)}()
	wg.Wait()
	if supplementErr!=nil{c.Warnings=append(c.Warnings,"补充财务指标不可用："+supplementErr.Error())}else if len(c.Financials)>0 {
		for i:=range c.Financials{if s,ok:=supplements[c.Financials[i].Period];ok&&(s.DisclosureDate==""||s.DisclosureDate==c.Financials[i].DisclosureDate){s:=s;c.Financials[i].Supplement=&s}}
		if c.Financials[0].Supplement==nil{c.Warnings=append(c.Warnings,"最新报告期补充财务指标未匹配")}
	}
		if financeErr!=nil{c.Warnings=append(c.Warnings,"财务指标不可用："+financeErr.Error())}
	if noticeErr!=nil{c.Warnings=append(c.Warnings,"公司公告不可用："+noticeErr.Error())}
	if len(c.Announcements)>0{if n:=enrichNoticeDetails(ctxParent,c.Announcements);n>0{c.Warnings=append(c.Warnings,"部分优先公告第一页摘录不可用，保留标题及原文链接")}}
	c.FetchedAt=time.Now()
	if len(c.Warnings)==0{companyContextCache.put(code,c,time.Now())}
	return c
}
