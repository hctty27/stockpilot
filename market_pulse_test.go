package main

import (
 "encoding/json"
 "strings"
 "testing"
 "time"
)

func TestMarketPulseBoardTime(t *testing.T){
 loc:=time.FixedZone("CST",8*3600);now:=time.Date(2026,11,30,16,0,0,0,loc)
 var rows []map[string]json.RawMessage
 raw:=`[{"f12":"BK0001","f14":"板块一","f3":2,"f6":0,"f62":-100},{"f12":"BK0002","f14":"板块二","f3":3},{"f12":"BK0001","f14":"重复","f3":9},{"f12":"bad","f14":"无效","f3":8},{"f12":"BK0003","f14":"旧","f3":7,"f124":1}]`
 if e:=json.Unmarshal([]byte(raw),&rows);e!=nil{t.Fatal(e)}
 v:=parseBoardPulse(rows,"2026-11-30",loc,now,true)
 if len(v)!=2||v[0].Code!="BK0002"||v[1].Amount==nil||*v[1].Amount!=0||v[1].MainNet==nil||*v[1].MainNet!=-100||v[0].AsOf!=""{t.Fatalf("%+v",v)}
 if _,e:=decodeBoardRows(json.RawMessage(`{"0":{"f12":"BK0001"}}`));e!=nil{t.Fatal(e)}
}
func TestMarketPulsePoolMissing(t *testing.T){
 for _,s:=range []string{`null`,`{"tc":0}`,`{"tc":10,"qdate":20261129}`,`{"tc":-1}`}{if _,e:=parsePoolCount(json.RawMessage(s),"2026-11-30");e==nil{t.Fatal(s)}}
 for _,s:=range []string{`{"tc":35}`,`{"tc":0,"qdate":20261130,"pool":[]}`}{if _,e:=parsePoolCount(json.RawMessage(s),"2026-11-30");e!=nil{t.Fatal(e)}}
}
func TestMarketPulseDivergence(t *testing.T){
 s:=deriveIndexSentiment([]MarketQuote{{Code:"000001",Change:numptr(1)}},[]IndexBreadth{{Code:"1.000001",Name:"上证",Up:30,Down:60,Flat:10}})
 if len(s)!=1||s[0].UpPct!=30||!strings.Contains(s[0].Label,"指数上涨"){t.Fatalf("%+v",s)}
}
