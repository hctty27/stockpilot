package main

import (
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
