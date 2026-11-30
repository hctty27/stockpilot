package main

import (
 "math"
 "testing"
 "time"
)

func backtestFixture(t *testing.T)(BacktestConfig,[]BacktestStockInput,MarketCalendar){
 t.Helper()
 cal,_:=newMarketCalendar("")
 dates:=[]string{}
 for d:=time.Date(2026,1,1,0,0,0,0,shanghaiNow().Location());len(dates)<110;d=d.AddDate(0,0,1){if cal.isTradingDay(d){dates=append(dates,d.Format("2006-01-02"))}}
 adj:=make([]Bar,len(dates));raw:=make([]Bar,len(dates))
 for i,day:=range dates{
  open,close:=10.0,10.0
  if i==71{open,close=11,12}
  adj[i]=Bar{Date:day,Open:open,High:math.Max(open,close)+.5,Low:math.Min(open,close)-.5,Close:close,Volume:100000}
  raw[i]=adj[i]
 }
 cfg:=defaultBacktestConfig();cfg.Codes=[]string{"600000"};cfg.StartDate=dates[70];cfg.EndDate=dates[75];cfg.InitialCapital=100000;cfg.MaxPositions=1;cfg.PositionPct=100;cfg.CommissionRate=0;cfg.MinCommission=0;cfg.StampDutyRate=0;cfg.TransferFeeRate=0;cfg.SlippageRate=0
 sig:=make([]string,len(dates));sig[69]="buy";sig[70]="sell"
 input:=[]BacktestStockInput{{Stock:Stock{Code:"600000",Name:"测试股票"},Data:BacktestMarketData{Adjusted:adj,Raw:raw,Source:"test"},Signals:sig}}
 return cfg,input,cal
}
func TestBacktestFeesAndLotSizing(t *testing.T){
 c:=defaultBacktestConfig()
 buy:=backtestFees(c,10000,false)
 if buy.Commission!=5||buy.Stamp!=0||buy.Transfer!=.1||buy.Total!=5.1{t.Fatalf("buy fees: %+v",buy)}
 sell:=backtestFees(c,10000,true)
 if sell.Commission!=5||sell.Stamp!=5||sell.Transfer!=.1||sell.Total!=10.1{t.Fatalf("sell fees: %+v",sell)}
 if got:=maxAffordableShares(c,Stock{Code:"600000"},10000,10000,10);got!=900{t.Fatalf("expected 900 shares after minimum commission, got %d",got)}
 c.MinCommission=0;c.CommissionRate=0;c.TransferFeeRate=0
 if got:=maxAffordableShares(c,Stock{Code:"600000"},10000,10000,10);got!=1000{t.Fatalf("expected 1000 shares, got %d",got)}
 if got:=maxAffordableShares(c,Stock{Code:"688001"},1500,1500,10);got!=0{t.Fatalf("STAR minimum 200 shares must reject 150 shares, got %d",got)}
 if got:=maxAffordableShares(c,Stock{Code:"688001"},2500,2500,10);got!=250{t.Fatalf("STAR market should allow 200-share minimum and 1-share increments, got %d",got)}
 if got:=maxAffordableShares(c,Stock{Code:"600000"},1e9,1e9,10);got!=1000000{t.Fatalf("main board market order cap mismatch: %d",got)}
 if got:=maxAffordableShares(c,Stock{Code:"300001"},1e9,1e9,10);got!=150000{t.Fatalf("ChiNext market order cap mismatch: %d",got)}
 if got:=maxAffordableShares(c,Stock{Code:"688001"},1e9,1e9,10);got!=50000{t.Fatalf("STAR market order cap mismatch: %d",got)}
}
func TestBacktestLimitLocksAndBoardRules(t *testing.T){
 raw:=make([]Bar,7);for i:=range raw{raw[i]=Bar{Date:time.Date(2026,1,5+i,0,0,0,0,time.UTC).Format("2006-01-02"),Open:10,High:10.5,Low:9.5,Close:10,Volume:100}}
 raw[6]=Bar{Date:"2026-01-13",Open:11,High:11,Low:11,Close:11,Volume:100}
 if !priceLimitLocked(Stock{Code:"600000"},raw,6,"buy",raw[6].Date){t.Fatal("locked upper limit buy was not blocked")}
 raw[6]=Bar{Date:"2026-01-13",Open:9,High:9,Low:9,Close:9,Volume:100}
 if !priceLimitLocked(Stock{Code:"600000"},raw,6,"sell",raw[6].Date){t.Fatal("locked lower limit sell was not blocked")}
 if boardLimitPct(Stock{Code:"300001"}, "2026-11-30")!=.20||boardLimitPct(Stock{Code:"688001"},"2026-11-30")!=.20{t.Fatal("growth/STAR board limit mismatch")}
 if boardLimitPct(Stock{Code:"600000",Name:"ST测试"},"2026-07-05")!=.05||boardLimitPct(Stock{Code:"600000",Name:"ST测试"},"2026-07-06")!=.10{t.Fatal("ST rule effective date mismatch")}
}
func TestBacktestTPlusOneNextOpenAndEquity(t *testing.T){
 c,inputs,cal:=backtestFixture(t)
 result,e:=simulateStrategyBacktest(c,inputs,cal);if e!=nil{t.Fatal(e)}
 if len(result.Trades)!=1||len(result.Orders)!=2{t.Fatalf("unexpected trades/orders: %+v",result.Metrics)}
 tr:=result.Trades[0]
 if tr.EntryDate!=inputs[0].Data.Raw[70].Date||tr.ExitDate!=inputs[0].Data.Raw[71].Date||tr.HoldingBars!=1{t.Fatalf("T+1/next-open violated: %+v",tr)}
 if tr.EntryPrice!=10||tr.ExitPrice!=11||math.Abs(tr.PnL-10000)>1e-8{t.Fatalf("wrong execution accounting: %+v",tr)}
 if result.Metrics.FinalEquity!=110000||result.Metrics.ClosedTrades!=1||result.Metrics.OpenPositions!=0{t.Fatalf("wrong equity metrics: %+v",result.Metrics)}
 if result.Orders[0].SignalDate!=inputs[0].Data.Raw[69].Date||result.Orders[1].SignalDate!=inputs[0].Data.Raw[70].Date{t.Fatalf("signal dates not preserved: %+v",result.Orders)}
}
func TestBacktestPendingExitAtLimitDown(t *testing.T){
 c,inputs,cal:=backtestFixture(t)
 // The first exit attempt is locked at the lower limit. Keep the sell order pending.
 inputs[0].Data.Raw[71]=Bar{Date:inputs[0].Data.Raw[71].Date,Open:9,High:9,Low:9,Close:9,Volume:100000}
 inputs[0].Data.Adjusted[71]=inputs[0].Data.Raw[71]
 inputs[0].Data.Raw[72]=Bar{Date:inputs[0].Data.Raw[72].Date,Open:10,High:10.5,Low:9.5,Close:10,Volume:100000}
 inputs[0].Data.Adjusted[72]=inputs[0].Data.Raw[72]
 inputs[0].Signals[71]="buy" // a fresh reversal must not re-enter on the pending sell fill session
 c.EndDate=inputs[0].Data.Raw[75].Date
 result,e:=simulateStrategyBacktest(c,inputs,cal);if e!=nil{t.Fatal(e)}
 if result.Metrics.SkippedLimitDown!=1||len(result.Trades)!=1||len(result.Orders)!=2||result.Metrics.OpenPositions!=0||result.Trades[0].ExitDate!=inputs[0].Data.Raw[72].Date{t.Fatalf("pending exit was not preserved: %+v",result)}
}
func TestBacktestConfigAndHistoricalStrategy(t *testing.T){
 c:=defaultBacktestConfig();c.Codes=[]string{"600000"}
 cal,_:=newMarketCalendar("")
 if e:=validateBacktestConfig(&c,cal,"2026-11-27");e!=nil{t.Fatal(e)}
 bad:=c;bad.PositionPct=30;if validateBacktestConfig(&bad,cal,"2026-11-27")==nil{t.Fatal("over-allocation accepted")}
 bad=c;bad.StartDate="2025-01-01";if validateBacktestConfig(&bad,cal,"2026-11-27")==nil{t.Fatal("unverified year accepted")}
 r,d,now,calendar:=strategyFixture()
 day,e:=time.ParseInLocation("2006-01-02",r.Bars[len(r.Bars)-1].Date,shanghaiNow().Location());if e!=nil{t.Fatal(e)}
 s:=buildHistoricalStrategySnapshot(r,d,day.Add(16*time.Hour),calendar)
 if s.Status=="blocked"||len(s.Opinions)!=5{t.Fatalf("historical replay rejected a verified past bar: %+v now=%s",s,now)}
}
func TestBacktestMarketDataRejectsMismatchedSeries(t *testing.T){
 c,inputs,_:=backtestFixture(t);_ = c
 data:=inputs[0].Data;data.Raw[10].Date="2026-03-01"
 if validateBacktestMarketData(data)==nil{t.Fatal("mismatched raw/adjusted dates accepted")}
}

func TestIndependentStrategySimulationUsesSeparateSignalStream(t *testing.T){
 cfg,inputs,cal:=backtestFixture(t)
 inputs[0].Signals=nil
 own:=make([]string,len(inputs[0].Data.Adjusted));own[69]="buy";own[70]="sell"
 inputs[0].StrategySignals=map[string][]string{"bull_trend":own}
 result,e:=simulateStrategyBacktestFor(cfg,inputs,cal,"bull_trend")
 if e!=nil{t.Fatal(e)}
 if len(result.Trades)!=1||result.Metrics.ClosedTrades!=1||result.Metrics.Signals!=2{t.Fatalf("individual strategy stream ignored: %+v",result.Metrics)}
 if _,e=simulateStrategyBacktestFor(cfg,inputs,cal,"unknown");e==nil{t.Fatal("missing strategy stream accepted")}
}

func TestBacktestSignalReplayDoesNotReadFutureBars(t *testing.T){
 cal,_:=newMarketCalendar("")
 dates:=[]string{};for d:=time.Date(2026,1,1,0,0,0,0,shanghaiNow().Location());len(dates)<100;d=d.AddDate(0,0,1){if cal.isTradingDay(d){dates=append(dates,d.Format("2006-01-02"))}}
 adj:=make([]Bar,len(dates));raw:=make([]Bar,len(dates))
 for i,day:=range dates{price:=20+float64(i)*.08;adj[i]=Bar{Date:day,Open:price,High:price+.3,Low:price-.3,Close:price,Volume:10000};raw[i]=adj[i]}
 data:=BacktestMarketData{Adjusted:adj,Raw:raw,Source:"test"}
 cutoff:=dates[75]
 first:=buildBacktestStrategySignals(Stock{Code:"600000",Name:"测试"},data,cutoff,cal)
 for i:=76;i<len(data.Adjusted);i++{data.Adjusted[i].Open=999;data.Adjusted[i].High=1000;data.Adjusted[i].Low=998;data.Adjusted[i].Close=999;data.Raw[i]=data.Adjusted[i]}
 second:=buildBacktestStrategySignals(Stock{Code:"600000",Name:"测试"},data,cutoff,cal)
 for key,a:=range first{for i:=0;i<=75;i++{if a[i]!=second[key][i]{t.Fatalf("%s signal at %d changed after future bars modified",key,i)}};for i:=76;i<len(a);i++{if second[key][i]!=""{t.Fatalf("%s generated signal after cutoff",key)}}}
}
