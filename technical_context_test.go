package main

import (
	"math"
	"testing"
	"strings"
)

func TestTechnicalContextVolumeAndBias(t *testing.T) {
	b := make([]Bar,20)
	for j := range b { b[j] = Bar{Close:10,Volume:100} }
	b[19].Close=10.5
	b[19].Volume=250
	i:=Indicators{MA5:10,MA10:9,MA20:8}
	c:=buildTechnicalContext(b,i)
	if c==nil || c.BiasMA5Pct==nil || math.Abs(*c.BiasMA5Pct-5)>1e-9 || c.ChaseRisk==nil || *c.ChaseRisk {t.Fatalf("exact threshold: %+v",c)}
	if c.DailyVolumeRatio==nil || *c.DailyVolumeRatio!=2.5 || c.MAAlignment!="多头排列" {t.Fatalf("context: %+v",c)}
	b[19].Close=10.6
	c=buildTechnicalContext(b,i)
	if c.ChaseRisk==nil || !*c.ChaseRisk {t.Fatal("expected chase warning")}
}

func TestTechnicalContextMissingAndBearish(t *testing.T) {
	b:=make([]Bar,20)
	for j:=range b {b[j].Close=10}
	c:=buildTechnicalContext(b,Indicators{MA5:0,MA10:11,MA20:12})
	if c.BiasMA5Pct!=nil || c.ChaseRisk!=nil || c.DailyVolumeRatio!=nil || c.MAAlignment!="" {t.Fatalf("unexpected missing values: %+v",c)}
	c=buildTechnicalContext(b,Indicators{MA5:9,MA10:11,MA20:12})
	if c.MAAlignment!="空头排列" {t.Fatal("bearish alignment missing")}
	b[18].Volume=math.NaN()
	if buildTechnicalContext(b,Indicators{MA5:10}).DailyVolumeRatio!=nil {t.Fatal("invalid volume accepted")}
	if buildTechnicalContext(b[:5],Indicators{})!=nil {t.Fatal("insufficient bars")}
}

func TestTechnicalContextDecisionIntegration(t *testing.T) {
	r:=decisionFixture()
	r.Indicators.MA5=r.Bars[len(r.Bars)-1].Close/1.06
	d:=buildDecision(r)
	if d.Technical==nil || d.Technical.ChaseRisk==nil || !*d.Technical.ChaseRisk {t.Fatal("missing risk")}
	if !strings.Contains(strings.Join(d.Risks,";"),"追高风险") {t.Fatal("missing dashboard warning")}
	if d.Coverage!=31 {t.Fatal("existing score coverage changed")}
}
