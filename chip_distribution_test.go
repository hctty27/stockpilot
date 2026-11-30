package main

import (
	"encoding/json"
	"fmt"
	"math"
	"testing"
	"time"
)

func chipFixture() []chipDay {
	d:=make([]chipDay,40)
	for i:=range d{d[i]=chipDay{time.Date(2026,9,1,0,0,0,0,time.UTC).AddDate(0,0,i).Format("2006-01-02"),10,12,11,10}}
	return d
}

func TestChipDistributionConservation(t *testing.T){
	d:=chipFixture()
	c,e:=estimateChips(d);if e!=nil{t.Fatal(e)}
	sum:=0.;for _,b:=range c.Bins{sum+=b.WeightPct}
	if math.Abs(sum-100)>1e-8||math.Abs(c.AverageCost-11)>1e-8||math.Abs(c.ProfitPct-50)>1e-8{t.Fatalf("bad distribution: %+v",c)}
	if c.Low90>c.Low70||c.High90<c.High70||c.Concentration90Pct<c.Concentration70Pct{t.Fatal("bad quantiles")}
	if math.Abs(c.SeedResidualPct-100*math.Pow(.9,39))>1e-8{t.Fatal("bad residual")}
}

func TestChipDistributionReplacement(t *testing.T){
	d:=chipFixture();d[len(d)-1]=chipDay{d[len(d)-1].date,20,21,21,100}
	c,e:=estimateChips(d);if e!=nil{t.Fatal(e)}
	if c.AverageCost<19.9||c.AverageCost>21.1||c.SeedResidualPct!=0{t.Fatalf("bad replacement: %+v",c)}
	d[1].turnover=math.NaN();if _,e:=estimateChips(d);e==nil{t.Fatal("accepted NaN")}
}

func TestChipDistributionFlatAndMissing(t *testing.T){
	d:=chipFixture();for i:=range d{d[i].low=10;d[i].high=10;d[i].close=10}
	c,e:=estimateChips(d);if e!=nil||c.AverageCost!=10||c.ProfitPct!=0||c.Concentration90Pct!=0{t.Fatalf("flat %+v %v",c,e)}
	if _,e:=estimateChips(d[:5]);e==nil{t.Fatal("short history accepted")}
}

func TestParseChipDays(t *testing.T){
	var rows []string
	for _,d:=range chipFixture(){rows=append(rows,fmt.Sprintf("%s,11,11,12,10,100,1000,1,0,0,10",d.date))}
	if d,e:=parseChipDays(rows);e!=nil||len(d)!=40||d[0].turnover!=10{t.Fatalf("parse: %v %v",d,e)}
	rows[0]="2026-09-01,11,11,12,10,100,1000,1,0,0,-"
	if _,e:=parseChipDays(rows);e==nil{t.Fatal("missing turnover accepted")}
}


func cyqFixture() (tushareTable,tushareTable) {
 fields:=[]string{"ts_code","trade_date","price","percent"}
 row:=func(price,percent string)[]json.RawMessage{return []json.RawMessage{json.RawMessage(`"600000.SH"`),json.RawMessage(`"20261130"`),json.RawMessage(price),json.RawMessage(percent)}}
 chips:=tushareTable{Fields:fields,Items:[][]json.RawMessage{row("9","10"),row("10","40"),row("11","50")}}
 daily:=tushareTable{Fields:[]string{"ts_code","trade_date","close"},Items:[][]json.RawMessage{{json.RawMessage(`"600000.SH"`),json.RawMessage(`"20261130"`),json.RawMessage("10")}}}
 return chips,daily
}

func TestBuildTushareCYQMatchesUpstreamMetrics(t *testing.T) {
 chips,daily:=cyqFixture()
 got,err:=buildTushareChipDistribution(chips,daily,"600000",Bar{Date:"2026-11-30",Close:10})
 if err!=nil{t.Fatal(err)}
 if got.Method!="tushare-cyq-chips-v1"||got.Source!="Tushare cyq_chips"||got.Date!="2026-11-30"||got.Days!=1{t.Fatalf("bad source metadata: %+v",got)}
 if math.Abs(got.AverageCost-10.4)>1e-9||math.Abs(got.ProfitPct-50)>1e-9{t.Fatalf("bad average/profit: %+v",got)}
 if got.Low90!=9||got.High90!=11||got.Low70!=10||got.High70!=11{t.Fatalf("bad CYQ quantiles: %+v",got)}
 if len(got.Bins)!=3||math.Abs(got.Bins[0].WeightPct-10)>1e-9{t.Fatalf("bad raw distribution: %+v",got.Bins)}
 if got.SeedResidualPct!=0{t.Fatal("raw CYQ must not report an estimated seed residual")}
}

func TestBuildTushareCYQRejectsMismatchedPriceAndIdentity(t *testing.T) {
 chips,daily:=cyqFixture()
 if _,err:=buildTushareChipDistribution(chips,daily,"600000",Bar{Date:"2026-11-30",Close:10.1});err==nil{t.Fatal("accepted a different price basis")}
 chips.Items[0][0]=json.RawMessage(`"000001.SZ"`)
 if _,err:=buildTushareChipDistribution(chips,daily,"600000",Bar{Date:"2026-11-30",Close:10});err==nil{t.Fatal("accepted mismatched stock identity")}
}

func TestBuildTushareCYQRejectsInvalidRows(t *testing.T) {
 chips,daily:=cyqFixture()
 chips.Items[0][3]=json.RawMessage("-1")
 if _,err:=buildTushareChipDistribution(chips,daily,"600000",Bar{Date:"2026-11-30",Close:10});err==nil{t.Fatal("accepted negative chip weight")}
 chips,daily=cyqFixture()
 chips.Items[0]=chips.Items[0][:3]
 if _,err:=buildTushareChipDistribution(chips,daily,"600000",Bar{Date:"2026-11-30",Close:10});err==nil{t.Fatal("accepted malformed row")}
}
