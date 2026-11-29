package main

import("testing";"math")
func decisionFixture()Report{
 b:=make([]Bar,40)
 for j:=range b{p:=10+float64(j)/10;b[j]=Bar{Date:"2026-11-27",Open:p,Close:p,High:p+.2,Low:p-.2,Volume:100}}
 return Report{Bars:b,Indicators:calc(b)}
}
func TestDecisionMissing(t *testing.T){
 r:=decisionFixture();d:=buildDecision(r)
 if d==nil||d.Score!=nil||d.Coverage!=31||d.Dimensions[0].Score==nil||*d.Dimensions[0].Score!=100{t.Fatalf("unexpected: %+v",d)}
 if math.Abs(d.RangeLow-11.8)>1e-8||math.Abs(d.RangeHigh-14.1)>1e-8||math.Abs(d.ATR14-.4)>1e-8{t.Fatalf("levels: %+v",d)}
 if buildDecision(Report{})!=nil{t.Fatal("short bars")}
}
func TestDecisionComplete(t *testing.T){
 r:=decisionFixture();p:=numptr(1)
 r.Company=&CompanyContext{Financials:[]FinancialPeriod{{NetProfit:p,RevenueYoY:p,ProfitYoY:p,ROE:p}}}
 r.Market=&MarketContext{Flows:[]FundFlow{{Main:1},{Main:1},{Main:1}},Indices:[]MarketQuote{{Code:"000001",Change:p},{Code:"399001",Change:p},{Code:"399006",Change:p}}}
 d:=buildDecision(r)
 if d.Score==nil||*d.Score!=100||d.Coverage!=100{t.Fatalf("unexpected complete: %+v",d)}
 r.Company.Financials[0].ROE=nil
 d=buildDecision(r);if d.Score==nil||d.Coverage!=92{t.Fatalf("unexpected partial: %+v",d)}
 r.Market.Flows=nil
 if buildDecision(r).Score!=nil{t.Fatal("missing dimension must suppress total")}
}
func TestDecisionNeutralAndInvalid(t *testing.T){
 bad:=math.NaN();d:=evaluateDimension("test",[]signalRule{{"zero",numptr(0),0},{"bad",&bad,0}},1)
 if d.Score==nil||*d.Score!=50||d.Available!=1{t.Fatalf("unexpected %+v",d)}
}
