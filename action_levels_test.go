package main

import (
	"math"
	"strings"
	"testing"
)

func TestActionLevelsBullish(t *testing.T){
	r:=decisionFixture()
	d:=buildDecision(r)
	if d.Levels==nil||len(d.Levels.Scenarios)!=2{t.Fatalf("expected two scenarios: %+v",d.Levels)}
	for _,s:=range d.Levels.Scenarios{
		if !(s.StopLoss<s.EntryLow&&s.EntryLow<=s.Entry&&s.Entry<=s.EntryHigh&&s.EntryHigh<s.TakeProfit){t.Fatalf("invalid order: %+v",s)}
		if math.Abs(s.RewardRiskRatio-(s.TakeProfit-s.Entry)/(s.Entry-s.StopLoss))>1e-9{t.Fatal("invalid ratio")}
	}
	if d.Levels.PriceBasis!="forward_adjusted_daily"||d.Coverage!=31{t.Fatal("basis or score coverage changed")}
}

func TestActionLevelsSuppressed(t *testing.T){
	r:=decisionFixture()
	d:=buildDecision(r)
	r.Indicators.MA5=r.Indicators.MA10
	if got:=buildActionLevels(r,d);got==nil||len(got.Scenarios)!=0{t.Fatalf("nonbullish %+v",got)}
	r=decisionFixture();d=buildDecision(r);d.ATR14=0
	if got:=buildActionLevels(r,d);got==nil||len(got.Scenarios)!=0{t.Fatal("zero ATR accepted")}
	d=buildDecision(r);d.RangeHigh=r.Indicators.MA20
	if len(buildActionLevels(r,d).Scenarios)!=0{t.Fatal("invalid target accepted")}
	if buildActionLevels(Report{},d)!=nil{t.Fatal("short history")}
}

func TestActionLevelsChaseWarning(t *testing.T){
	r:=decisionFixture()
	r.Indicators.MA5=13.0;r.Indicators.MA10=12.7;r.Indicators.MA20=12.1
	d:=buildDecision(r)
	if len(d.Levels.Scenarios)==0||!strings.Contains(d.Levels.Reason,"超过5%"){t.Fatalf("missing chase warning: %+v",d.Levels)}
}
