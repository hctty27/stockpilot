package main

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"net/url"
	"strings"
	"time"
)

type FinancialSupplement struct {
	Source string `json:"source"`
	DisclosureDate string `json:"disclosure_date,omitempty"`
	DebtAssetsPct *float64 `json:"debt_assets_pct,omitempty"`
	OperatingCashFlow *float64 `json:"operating_cash_flow_cny,omitempty"`
	NetMargin *float64 `json:"net_margin_pct,omitempty"`
	InterestCoverage *float64 `json:"interest_coverage,omitempty"`
}

func financialSecuCode(code string)string{
	if strings.HasPrefix(code,"6"){return code+".SH"}
	return code+".SZ"
}

func parseFinancialSupplement(rows []map[string]json.RawMessage,code string)map[string]FinancialSupplement{
	out:=map[string]FinancialSupplement{}
	ambiguous:=map[string]bool{}
	for _,r:=range rows{
		if quoteString(r["SECUCODE"])!=financialSecuCode(code){continue}
		period:=validCompanyDate(quoteString(r["REPORT_DATE"]))
		if period==""||ambiguous[period]{continue}
		rawDate:=quoteString(r["NOTICE_DATE"])
		date:=validCompanyDate(rawDate)
		if rawDate!=""&&(date==""||date<period){continue}
		s:=FinancialSupplement{Source:"东方财富主要财务指标（第三方汇总）",DisclosureDate:date,
			DebtAssetsPct:quoteNumber(r["ZCFZL"]),OperatingCashFlow:quoteNumber(r["NETCASH_OPERATE_PK"]),NetMargin:quoteNumber(r["XSJLL"]),InterestCoverage:quoteNumber(r["INTEREST_COVERAGE_RATIO"])}
		if s.DebtAssetsPct!=nil&&*s.DebtAssetsPct<0{s.DebtAssetsPct=nil}
		if s.DebtAssetsPct==nil{
			debt,assets:=quoteNumber(r["LIABILITY"]),quoteNumber(r["TOTAL_ASSETS_PK"])
			if validSignal(debt)&&*debt>=0&&validSignal(assets)&&*assets>0{s.DebtAssetsPct=finiteFundamental(100**debt / *assets)}
		}
		if s.DebtAssetsPct==nil&&s.OperatingCashFlow==nil&&s.NetMargin==nil&&s.InterestCoverage==nil{continue}
		if _,ok:=out[period];ok{delete(out,period);ambiguous[period]=true;continue}
		out[period]=s
	}
	return out
}

func fetchFinancialSupplement(ctx context.Context,code string)(map[string]FinancialSupplement,error){
	if !codeRE.MatchString(code){return nil,errors.New("无效股票代码")}
	q:=url.Values{"reportName":{"RPT_F10_FINANCE_MAINFINADATA"},"columns":{"ALL"},"filter":{"(SECUCODE=\""+financialSecuCode(code)+"\")"},"pageNumber":{"1"},"pageSize":{"16"},"sortColumns":{"REPORT_DATE"},"sortTypes":{"-1"}}
	var response struct{Result *struct{Data []map[string]json.RawMessage `json:"data"`} `json:"result"`}
	if err:=readJSON(ctx,"GET","https://datacenter.eastmoney.com/securities/api/data/v1/get?"+q.Encode(),"",nil,&response);err!=nil{return nil,err}
	if response.Result==nil{return nil,errors.New("补充财务数据为空")}
	out:=parseFinancialSupplement(response.Result.Data,code)
	if len(out)==0{return nil,errors.New("未取得有效补充财务指标")}
	return out,nil
}

type FundamentalReview struct{
	Version string `json:"version"`
	Period string `json:"period,omitempty"`
	PreviousPeriod string `json:"previous_period,omitempty"`
	QuoteSource string `json:"quote_source,omitempty"`
	QuoteAsOf string `json:"quote_as_of,omitempty"`
	PE *float64 `json:"pe_dynamic,omitempty"`
	PB *float64 `json:"pb,omitempty"`
	CashProfitRatio *float64 `json:"cash_profit_ratio,omitempty"`
	RevenueChangePct *float64 `json:"revenue_change_pct,omitempty"`
	ProfitChangePct *float64 `json:"profit_change_pct,omitempty"`
	ROEChangePP *float64 `json:"roe_change_pp,omitempty"`
	GrossMarginChangePP *float64 `json:"gross_margin_change_pp,omitempty"`
	Notes []string `json:"notes"`
}

func finiteFundamental(v float64)*float64{
	if math.IsNaN(v)||math.IsInf(v,0){return nil}
	return &v
}
func comparableGrowth(current,previous *float64)*float64{
	// A positive comparison base is required; a loss base has no conventional growth interpretation.
	if !validSignal(current)||!validSignal(previous)||*previous<=0{return nil}
	return finiteFundamental(100*(*current-*previous)/ *previous)
}
func comparableDelta(current,previous *float64)*float64{
	if !validSignal(current)||!validSignal(previous){return nil}
	return finiteFundamental(*current-*previous)
}

func buildFundamentalReview(r Report)*FundamentalReview{
	out:=&FundamentalReview{Version:"fundamental-v1",Notes:[]string{}}
	note:=func(s string){out.Notes=append(out.Notes,s)}
	if r.Market!=nil&&r.Market.Quote!=nil{
		q:=r.Market.Quote
		out.QuoteSource=q.Source;out.QuoteAsOf=q.AsOf
		if validSignal(q.PE){out.PE=q.PE;if *q.PE<=0{note("动态PE非正，不能按常规估值倍数解读")}}
		if validSignal(q.PB){out.PB=q.PB;if *q.PB<=0{note("PB非正，需核查净资产及数据口径")}}
	}
	if out.PE==nil||out.PB==nil{note("部分估值快照缺失")}
	note("估值为行情供应商动态PE/PB，未进行行业或历史分位比较，不能单独判定高估低估")
	if r.Company==nil||len(r.Company.Financials)==0{note("未取得有效已披露财务报告");return out}
	f:=r.Company.Financials[0];out.Period=f.Period
	if validSignal(f.NetProfit)&&*f.NetProfit<0{note("最新累计归母净利润为负")}
	if validSignal(f.RevenueYoY)&&*f.RevenueYoY<0{note("供应商披露营收同比为负")}
	if validSignal(f.ProfitYoY)&&*f.ProfitYoY<0{note("供应商披露归母净利润同比为负")}
	if validSignal(f.ROE)&&*f.ROE<0{note("最新报告期加权ROE为负")}
	if s:=f.Supplement;s!=nil{
		if validSignal(s.OperatingCashFlow){
			if *s.OperatingCashFlow<0{note("累计经营现金流净额为负，需结合行业、季节性和营运资本变化核查")}
			if validSignal(f.NetProfit)&&*f.NetProfit>0{out.CashProfitRatio=finiteFundamental(*s.OperatingCashFlow / *f.NetProfit)}
		}
		if validSignal(s.DebtAssetsPct)&&*s.DebtAssetsPct>100{note("资产负债率超过100%，需核查负净资产及数据口径")}
		if validSignal(s.InterestCoverage)&&*s.InterestCoverage<1{note("供应商利息保障倍数低于1，需结合行业与计算口径核查")}
		if s.DisclosureDate==""{note("补充接口披露日期未知，无法确认是否为相同修订版本")}
	}else{note("最新报告期补充财务指标缺失")}
	note("经营现金流与归母净利润并非严格同一合并口径，比例仅供观察；不使用跨行业统一偿债阈值")
	date,err:=time.Parse("2006-01-02",f.Period)
	if err==nil{
		target:=date.AddDate(-1,0,0).Format("2006-01-02")
		for _,p:=range r.Company.Financials[1:]{
			if p.Period!=target{continue}
			out.PreviousPeriod=p.Period
			out.RevenueChangePct=comparableGrowth(f.Revenue,p.Revenue)
			out.ProfitChangePct=comparableGrowth(f.NetProfit,p.NetProfit)
			out.ROEChangePP=comparableDelta(f.ROE,p.ROE)
			out.GrossMarginChangePP=comparableDelta(f.GrossMargin,p.GrossMargin)
			if out.ProfitChangePct==nil{note("同期利润变化缺失或上年基数非正，不计算常规增长率")}
			break
		}
	}
	if out.PreviousPeriod==""{note("缺少上年同一报告期，不做累计值跨季度比较")}
	note("财务值为本次采集的报告期数据，可能含后续修订，不是历史回测时点数据")
	return out
}
