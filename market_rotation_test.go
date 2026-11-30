package main
import("encoding/json";"math";"testing";"time")
func TestAggregateAShareRows(t *testing.T){
 day:="2026-11-30";loc:=shanghaiNow().Location();now:=time.Date(2026,11,30,16,0,0,0,loc);stamp:=float64(time.Date(2026,11,30,15,0,0,0,loc).Unix())
 rows:=[]map[string]json.RawMessage{}
 add:=func(code,name string,p,pre,amount float64){m:=map[string]any{"f12":code,"f14":name,"f2":p,"f18":pre,"f6":amount,"f124":stamp};b,_:=json.Marshal(m);var r map[string]json.RawMessage;_ = json.Unmarshal(b,&r);rows=append(rows,r)}
 add("600000","浦发银行",11,10,1000);add("300001","特锐德",12,10,2000);add("800001","北交所样本",13,10,3000);add("600001","普通股票",9,10,4000);add("600002","普通股票",10,10,5000);add("600003","停牌样本",0,0,0)
 dash:=map[string]any{"f12":"600004","f14":"停牌样本二","f2":"-","f5":"-","f6":"-","f18":10};raw,_:=json.Marshal(dash);var row map[string]json.RawMessage;_ = json.Unmarshal(raw,&row);rows=append(rows,row)
 s,e:=aggregateAShareRows(rows,day,now);if e!=nil{t.Fatal(e)}
 if s.Total!=7||s.Active!=5||s.NoTrade!=2||s.Up!=3||s.Down!=1||s.Flat!=1||s.LimitUp!=3||s.LimitDown!=1||s.TotalAmountCNY!=15000||!s.TimestampVerified{t.Fatalf("%+v",s)}
}
func TestAggregateAShareRejectsPartial(t *testing.T){
 now:=time.Date(2026,11,30,16,0,0,0,shanghaiNow().Location())
 row:=map[string]json.RawMessage{"f12":json.RawMessage(`"600000"`),"f14":json.RawMessage(`"浦发银行"`),"f2":json.RawMessage("11"),"f18":json.RawMessage("10"),"f6":json.RawMessage("100")}
 if _,e:=aggregateAShareRows([]map[string]json.RawMessage{row,row},"2026-11-30",now);e==nil{t.Fatal("duplicate accepted")}
 delete(row,"f124");row["f6"]=json.RawMessage("null");if _,e:=aggregateAShareRows([]map[string]json.RawMessage{row},"2026-11-30",now);e==nil{t.Fatal("missing amount accepted")}
}
func TestBoardRotationReturns(t *testing.T){
 bars:=make([]BoardDailyBar,11);for i:=range bars{bars[i]=BoardDailyBar{Date:time.Date(2026,11,16+i,0,0,0,0,time.UTC).Format("2006-01-02"),Close:100+float64(i)}}
 bars[10].Date="2026-11-30"
 cat:=[]BoardPulse{{Code:"BK0001",Name:"银行",Change:numptr(1)},{Code:"BK0002",Name:"半导体",Change:numptr(2)}}
 r:=buildIndustryRotation(cat,map[string][]BoardDailyBar{"BK0001":bars},"2026-11-30")
 if r.CoveredCount!=1||r.UniverseCount!=2||math.Abs(r.CoveragePct-50)>1e-8||len(r.Top5D)!=1||math.Abs(r.Top5D[0].Return5D-(110.0/105-1)*100)>1e-8||math.Abs(r.Top5D[0].Return10D-10)>1e-8{t.Fatalf("%+v",r)}
}
func TestParseBoardDaily(t *testing.T){
 rows:=[]string{};for i:=0;i<11;i++{day:=time.Date(2026,11,16+i,0,0,0,0,time.UTC).Format("2006-01-02");rows=append(rows,day+",0,10,11,9,1")}
 rows[10]="2026-11-30,0,10,11,9,1"
 got,e:=parseBoardDaily(rows,"2026-11-30");if e!=nil||len(got)!=11{t.Fatalf("%+v %v",got,e)}
 rows[10]=rows[9];if _,e=parseBoardDaily(rows,"2026-11-30");e==nil{t.Fatal("duplicate accepted")}
}
func TestMarketLimitRatios(t *testing.T){
 if marketLimitRatio("600000","ST股票")!=.05||marketLimitRatio("300001","ST股票")!=.20||marketLimitRatio("830001","普通股票")!=.30||marketLimitRatio("600000","普通股票")!=.10{t.Fatal("wrong board limit ratio")}
}
