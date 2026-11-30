package main

import (
	"encoding/json"
	"math"
	"testing"
)

func TestSupplementIdentityAndMissing(t *testing.T){
	var rows []map[string]json.RawMessage
	raw:=`[{"SECUCODE":"002185.SZ","REPORT_DATE":"2024-09-30","ZCFZL":0,"NETCASH_OPERATE_PK":-10,"XSJLL":null},{"SECUCODE":"002185.SZ","REPORT_DATE":"2024-06-30","LIABILITY":120,"TOTAL_ASSETS_PK":100},{"SECUCODE":"600105.SH","REPORT_DATE":"2024-03-31","ZCFZL":20},{"SECUCODE":"002185.SZ","REPORT_DATE":"2024-03-31","NOTICE_DATE":"2099-01-01","ZCFZL":20}]`
	if e:=json.Unmarshal([]byte(raw),&rows);e!=nil{t.Fatal(e)}
	out:=parseFinancialSupplement(rows,"002185")
	if len(out)!=2{t.Fatalf("rows %+v",out)}
	a:=out["2024-09-30"];if a.DebtAssetsPct==nil||*a.DebtAssetsPct!=0||a.OperatingCashFlow==nil||*a.OperatingCashFlow!=-10||a.NetMargin!=nil{t.Fatalf("missing or zero %+v",a)}
	b:=out["2024-06-30"];if b.DebtAssetsPct==nil||*b.DebtAssetsPct!=120{t.Fatal("derived debt ratio")}
	rows=append(rows,rows[0]);if _,ok:=parseFinancialSupplement(rows,"002185")["2024-09-30"];ok{t.Fatal("ambiguous duplicate accepted")}
}
func TestFundamentalSamePeriodAndValuation(t *testing.T){
	r:=decisionFixture()
	r.Company=&CompanyContext{Financials:[]FinancialPeriod{
		{Period:"2025-09-30",Revenue:numptr(120),NetProfit:numptr(10),ROE:numptr(9),GrossMargin:numptr(21),Supplement:&FinancialSupplement{OperatingCashFlow:numptr(15)}},
		{Period:"2025-06-30",Revenue:numptr(50),NetProfit:numptr(1)},
		{Period:"2024-09-30",Revenue:numptr(100),NetProfit:numptr(-5),ROE:numptr(7),GrossMargin:numptr(23)},
	}}
	r.Market=&MarketContext{Quote:&MarketQuote{PE:numptr(-5),PB:numptr(2),Source:"test"}}
	d:=buildDecision(r);v:=d.Fundamental
	if v==nil||v.PreviousPeriod!="2024-09-30"||v.RevenueChangePct==nil||math.Abs(*v.RevenueChangePct-20)>1e-8||v.ProfitChangePct!=nil||v.CashProfitRatio==nil||*v.CashProfitRatio!=1.5||v.ROEChangePP==nil||*v.ROEChangePP!=2||v.GrossMarginChangePP==nil||*v.GrossMarginChangePP!=-2||v.PE==nil||*v.PE!=-5{t.Fatalf("review %+v",v)}
	r.Company.Financials=r.Company.Financials[:2]
	if buildFundamentalReview(r).PreviousPeriod!=""{t.Fatal("different period compared")}
}
func TestFundamentalMissingAndInvalid(t *testing.T){
	v:=buildFundamentalReview(Report{})
	if v.PE!=nil||v.CashProfitRatio!=nil||len(v.Notes)==0{t.Fatalf("missing %+v",v)}
	if comparableGrowth(numptr(1),numptr(0))!=nil||comparableGrowth(numptr(math.NaN()),numptr(1))!=nil{t.Fatal("invalid growth")}
	if _,e:=json.Marshal(v);e!=nil{t.Fatal(e)}
}
