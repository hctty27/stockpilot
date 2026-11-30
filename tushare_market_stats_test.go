package main

import (
 "encoding/json"
 "math"
 "testing"
)

func marketTushareRow(values ...string)[]json.RawMessage{
 out:=make([]json.RawMessage,len(values))
 for i,v:=range values{if len(v)>0&&v[0]=='"' {out[i]=json.RawMessage(v)}else{out[i]=json.RawMessage(v)}}
 return out
}

func marketTushareFixtures()(tushareTable,tushareTable){
 basic:=tushareTable{
  Fields:[]string{"name","list_date","exchange","ts_code"},
  Items:[][]json.RawMessage{
   marketTushareRow(`"浦发银行"`,`"19991110"`,`"SSE"`,`"600000.SH"`),
   marketTushareRow(`"特锐德"`,`"20091030"`,`"SZSE"`,`"300001.SZ"`),
   marketTushareRow(`"北交所样本"`,`"20200101"`,`"BSE"`,`"830001.BJ"`),
   marketTushareRow(`"平安银行"`,`"19910403"`,`"SZSE"`,`"000001.SZ"`),
   marketTushareRow(`"停牌样本"`,`"20000101"`,`"SSE"`,`"600002.SH"`),
   marketTushareRow(`"B股样本"`,`"19900101"`,`"SSE"`,`"900901.SH"`),
   marketTushareRow(`"新股"`,`"20261201"`,`"SSE"`,`"600005.SH"`),
  },
 }
 daily:=tushareTable{
  Fields:[]string{"trade_date","amount","ts_code","close","pre_close"},
  Items:[][]json.RawMessage{
   marketTushareRow(`"20261130"`,"1000",`"600000.SH"`,"10.5","10"),
   marketTushareRow(`"20261130"`,"2000",`"300001.SZ"`,"8","10"),
   marketTushareRow(`"20261130"`,"3000",`"830001.BJ"`,"13","10"),
   marketTushareRow(`"20261130"`,"4000",`"000001.SZ"`,"10","10"),
   marketTushareRow(`"20261130"`,"1000",`"900901.SH"`,"12","10"),
  },
 }
 return basic,daily
}

func TestBuildTushareMarketStatsUsesCompleteAshareUniverseAndUnits(t *testing.T){
 basic,daily:=marketTushareFixtures()
 got,err:=buildTushareMarketStats(basic,daily,"2026-11-30")
 if err!=nil{t.Fatal(err)}
 if got.Total!=5||got.Active!=4||got.NoTrade!=1||got.Up!=2||got.Down!=1||got.Flat!=1{t.Fatalf("wrong breadth: %+v",got)}
 if got.LimitUp!=1||got.LimitDown!=1{t.Fatalf("wrong limit counts: %+v",got)}
 if math.Abs(got.TotalAmountCNY-10_000_000)>1e-6{t.Fatalf("Tushare amount unit not converted from thousand CNY: %v",got.TotalAmountCNY)}
 if got.AsOf!="2026-11-30"||got.TimestampVerified||got.Source==""{t.Fatalf("wrong EOD metadata: %+v",got)}
}

func TestBuildTushareMarketStatsRejectsBadDateAndDuplicateRows(t *testing.T){
 basic,daily:=marketTushareFixtures()
 if _,err:=buildTushareMarketStats(basic,daily,"2026-11-31");err==nil{t.Fatal("accepted invalid date")}
 basic,daily=marketTushareFixtures()
 daily.Items=append(daily.Items,daily.Items[0])
 if _,err:=buildTushareMarketStats(basic,daily,"2026-11-30");err==nil{t.Fatal("accepted duplicate daily row")}
 basic,daily=marketTushareFixtures()
 daily.Items[0][0]=json.RawMessage(`"20261129"`)
 if _,err:=buildTushareMarketStats(basic,daily,"2026-11-30");err==nil{t.Fatal("accepted mismatched daily date")}
}

func TestTushareAShareCodeFiltersExchangeAndBshares(t *testing.T){
 cases:=[]struct{symbol,exchange string;want bool}{
  {"600000.SH","SSE",true},{"000001.SZ","SZSE",true},{"830001.BJ","BSE",true},
  {"900901.SH","SSE",false},{"200001.SZ","SZSE",false},{"600000.SZ","SSE",false},
 }
 for _,tc:=range cases{_,got:=tushareAShareCode(tc.symbol,tc.exchange);if got!=tc.want{t.Fatalf("%s %s: got %v want %v",tc.symbol,tc.exchange,got,tc.want)}}
}
