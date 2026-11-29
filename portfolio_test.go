package main
import("testing";"math")
func TestPositionSnapshot(t *testing.T){
 p:=Position{Shares:700,Cost:15}
 v:=positionSnapshot(p,nil);if v==nil||v.CostTotal!=10500||v.Profit!=nil{t.Fatalf("unexpected: %+v",v)}
 price:=16.;m:=&MarketContext{Quote:&MarketQuote{Price:&price,Source:"test"}}
 v=positionSnapshot(p,m);if v.MarketValue==nil||*v.MarketValue!=11200||*v.Profit!=700||math.Abs(*v.ProfitPct-6.6666666667)>1e-8{t.Fatalf("unexpected: %+v",v)}
 if positionSnapshot(Position{Shares:0,Cost:15},m)!=nil{t.Fatal("invalid shares accepted")}
}
func TestPortfolioPartial(t *testing.T){
 p:=Position{Shares:100,Cost:10};price:=12.
 s:=State{Stocks:[]Stock{{Code:"600105"},{Code:"002185"}},Positions:map[string]Position{"600105":p,"002185":p},Reports:[]Report{{Stock:Stock{Code:"600105"},Market:&MarketContext{Quote:&MarketQuote{Price:&price}}}}}
 out:=summarizePortfolio(s);if len(out.Rows)!=2||out.QuotedCount!=1||out.TotalCost!=2000||out.QuotedValue!=1200||out.QuotedProfit!=200||out.QuotedCost!=1000{t.Fatalf("unexpected: %+v",out)}
}
