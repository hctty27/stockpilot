package main
import("testing";"time")
func TestScheduledCatchup(t *testing.T){
 loc:=time.FixedZone("CST",8*3600)
 now:=time.Date(2026,11,27,8,5,0,0,loc);c:=RuntimeConfig{ScheduleEnabled:true,ScheduleTime:"08:00"}
 if !scheduledDue(now,c,"",false,1){t.Fatal("missed minute should catch up")}
 if scheduledDue(now,c,"2026-11-27",false,1)||scheduledDue(now,c,"",true,1)||scheduledDue(now.Add(-10*time.Minute),c,"",false,1){t.Fatal("duplicate, busy or early schedule")}
}
func TestPortfolioLatestCapture(t *testing.T){
 older,newer:=10.,12.
 s:=State{Stocks:[]Stock{{Code:"600105"}},Positions:map[string]Position{"600105":{Shares:100,Cost:10}},Reports:[]Report{
  {Stock:Stock{Code:"600105"},Market:&MarketContext{FetchedAt:time.Unix(10,0),Quote:&MarketQuote{Price:&older}}},
  {Stock:Stock{Code:"600105"},Market:&MarketContext{FetchedAt:time.Unix(20,0),Quote:&MarketQuote{Price:&newer}}},
 }}
 v:=summarizePortfolio(s);if v.QuotedValue!=1200{t.Fatal("older quote chosen",v.QuotedValue)}
}
func TestLedgerAndMonitorPersistence(t *testing.T){
 a:=testApp(t);a.state.Stocks=[]Stock{{Code:"600105"}}
 if e:=a.save();e!=nil{t.Fatal(e)}
 l:=TradeLedger{Trades:[]Trade{{ID:"trade-0000000001",Day:"2024-10-30",Side:"buy",Shares:100,PriceFen:1000,FeeFen:500}}}
 if e:=a.commitLedger("600105",l);e!=nil{t.Fatal(e)}
 v:=MonitorEvent{ID:"alert:2024-10-30:600105:up",Kind:"alert",Status:"done",Created:time.Now()}
 ok,e:=a.claimMonitor(v,false);if e!=nil||!ok{t.Fatal(e)}
 ok,e=a.claimMonitor(v,false);if e!=nil||ok{t.Fatal("duplicate accepted",e)}
 s,e:=loadState(a.db);if e!=nil||s.Positions["600105"].Shares!=100||len(s.Ledgers["600105"].Trades)!=1{t.Fatal("ledger not persisted",e)}
 events,e:=a.monitorEvents();if e!=nil||len(events)!=1{t.Fatal("monitor event persistence",e)}
}
