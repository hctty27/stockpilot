package main
import("testing";"math")
func TestLedgerWeightedCost(t *testing.T){
 l:=TradeLedger{OpeningShares:100,OpeningCostFen:100000,Trades:[]Trade{{"trade-0000000001","2026-11-20","buy",100,1200,500},{"trade-0000000002","2026-11-23","sell",100,1300,500}}}
 b,e:=replayLedger(l);if e!=nil||b.Shares!=100||b.CostFen!=110250||b.RealizedFen!=19250||b.FeesFen!=1000{t.Fatalf("%+v %v",b,e)}
 l.Trades=append(l.Trades,Trade{"trade-0000000003","2026-11-24","sell",100,1100,0})
 b,e=replayLedger(l);if e!=nil||b.Shares!=0||b.CostFen!=0||b.RealizedFen!=19000{t.Fatalf("%+v %v",b,e)}
 l.Trades=append(l.Trades,Trade{"trade-0000000004","2026-11-25","sell",1,1100,0})
 if _,e=replayLedger(l);e==nil{t.Fatal("oversell accepted")}
}
func TestLedgerAllocation(t *testing.T){
 if allocatedCost(100,3,1)!=33||allocatedCost(67,2,1)!=34||allocatedCost(33,1,1)!=33{t.Fatal("rounding")}
 if got:=allocatedCost(math.MaxInt64/2,1000000000,500000000);got!=2305843009213693952{t.Fatalf("overflow %d",got)}
}
