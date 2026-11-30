package main

import (
	"encoding/json"
	"math"
	"testing"
	"time"
)

func quantFixture(closes,volumes []float64,spread float64) []Bar {
	start:=time.Date(2026,1,1,0,0,0,0,time.UTC)
	bars:=make([]Bar,len(closes))
	for i,c:=range closes {
		open:=c;if i>0 { open=closes[i-1] }
		high:=math.Max(open,c)*(1+spread)
		low:=math.Min(open,c)*(1-spread)
		volume:=1_000_000.0;if volumes!=nil { volume=volumes[i] }
		bars[i]=Bar{Date:start.AddDate(0,0,i).Format("2006-01-02"),Open:open,Close:c,High:high,Low:low,Volume:volume}
	}
	return bars
}

func TestQuantFactorsInsufficientAndWindowGates(t *testing.T) {
	short:=make([]float64,15);for i:=range short { short[i]=10+float64(i)*.1 }
	q:=buildQuantFactors(quantFixture(short,nil,.01),"600519","test")
	if q.SufficientData||q.BarsAnalyzed!=15||q.QuantRegime!="insufficient_data" { t.Fatalf("bad insufficient snapshot: %+v",q) }

	closes:=make([]float64,20);for i:=range closes { closes[i]=100+float64(i)*.5 }
	q20:=buildQuantFactors(quantFixture(closes,nil,.01),"600519","test")
	if !q20.SufficientData||q20.DonchianHigh20!=nil||q20.DonchianLow20!=nil||q20.MaxDrawdown60Pct!=nil||q20.Sharpe60!=nil||q20.VCPContractionRatio!=nil { t.Fatalf("20-bar window gates incorrect: %+v",q20) }
	if q20.DonchianHigh10<=0||q20.ROC5Pct==nil||q20.ROC20Pct!=nil { t.Fatalf("unexpected short-window factors: %+v",q20) }

	closes=make([]float64,35);for i:=range closes { closes[i]=100+float64(i)*.4 }
	q35:=buildQuantFactors(quantFixture(closes,nil,.01),"600519","test")
	if q35.DonchianHigh20==nil||q35.VCPContractionRatio==nil||q35.MaxDrawdown60Pct!=nil||q35.Sharpe60!=nil||q35.ROC60Pct!=nil { t.Fatalf("35-bar window gates incorrect: %+v",q35) }

	closes=make([]float64,60);for i:=range closes { closes[i]=100+float64(i)*.2 }
	q60:=buildQuantFactors(quantFixture(closes,nil,.01),"600519","test")
	if q60.MaxDrawdown60Pct==nil||q60.DistFromHigh60Pct==nil||q60.Sharpe60==nil||q60.ROC60Pct!=nil { t.Fatalf("60-bar window gates incorrect: %+v",q60) }
	closes=append(closes,closes[len(closes)-1]+.2)
	q61:=buildQuantFactors(quantFixture(closes,nil,.01),"600519","test")
	if q61.ROC60Pct==nil { t.Fatalf("61-bar ROC60 should be available: %+v",q61) }
}

func TestQuantFactorsFlatZeroVolumeIsFinite(t *testing.T) {
	closes:=make([]float64,60);volumes:=make([]float64,60)
	for i:=range closes { closes[i]=50 }
	q:=buildQuantFactors(quantFixture(closes,volumes,0),"000001","test")
	if !q.SufficientData||q.BollBandwidthPct!=0||q.BollPctB!=.5 { t.Fatalf("bad flat BOLL: %+v",q) }
	if q.VWAP20!=nil||q.VWAPBiasPct!=nil||q.MFI14!=nil { t.Fatalf("zero volume must leave flow metrics unavailable: %+v",q) }
	if q.OBV!=0||q.OBVMA20!=0||q.OBVTrend!="flat"||q.MaxDrawdown60Pct==nil||*q.MaxDrawdown60Pct!=0||q.Sharpe60==nil||*q.Sharpe60!=0 { t.Fatalf("bad flat series metrics: %+v",q) }
	if q.ADX14==nil||*q.ADX14!=0||q.PlusDI14==nil||*q.PlusDI14!=0||q.MinusDI14==nil||*q.MinusDI14!=0 { t.Fatalf("flat ADX should be finite zero: %+v",q) }
	if q.QuantCompositeScore<0||q.QuantCompositeScore>100 { t.Fatalf("score out of range: %d",q.QuantCompositeScore) }
	if _,err:=json.Marshal(q);err!=nil { t.Fatalf("non-JSON-safe factor result: %v",err) }
}

func TestQuantFactorsUpstreamGoldenSample(t *testing.T) {
	closes:=make([]float64,28)
	for i:=range closes { closes[i]=100+float64(i) }
	q:=buildQuantFactors(quantFixture(closes,nil,0),"600519","golden")
	wantMid:=117.5
	wantStd:=math.Sqrt(33.25)
	if math.Abs(q.BollMid-wantMid)>1e-10||math.Abs(q.BollUpper-(wantMid+2*wantStd))>1e-10||math.Abs(q.BollLower-(wantMid-2*wantStd))>1e-10 { t.Fatalf("BOLL population-standard-deviation mismatch: %+v",q) }
	wantATR:=1-math.Pow(13.0/14.0,27)
	if math.Abs(q.ATR14-wantATR)>1e-10 { t.Fatalf("ATR EMA seed/smoothing mismatch: got %.12f want %.12f",q.ATR14,wantATR) }
	if q.DonchianHigh20==nil||*q.DonchianHigh20!=126||q.DonchianLow20==nil||*q.DonchianLow20!=106||q.DonchianSignal!="breakout_20_high" { t.Fatalf("Donchian prior-bar window mismatch: %+v",q) }
	if q.ADX14==nil||math.Abs(*q.ADX14-100)>1e-10||q.PlusDI14==nil||math.Abs(*q.PlusDI14-100)>1e-10||q.MinusDI14==nil||*q.MinusDI14!=0 { t.Fatalf("Wilder ADX/DI mismatch: %+v",q) }
	if q.MFI14==nil||math.Abs(*q.MFI14-100)>1e-10||q.OBVTrend!="rising"||q.KDJStatus!="overbought" { t.Fatalf("volume/oscillator factor mismatch: %+v",q) }
	if q.QuantCompositeScore!=84||q.QuantRegime!="trending_bullish" { t.Fatalf("upstream-compatible composite mismatch: %+v",q) }
}

func TestQuantFactorsBreakoutAndNoLookahead(t *testing.T) {
	closes:=make([]float64,60)
	for i:=0;i<59;i++ { closes[i]=100+float64(i%5)*1.5 }
	closes[59]=125
	volumes:=make([]float64,60);for i:=range volumes { volumes[i]=1_000_000 };volumes[59]=2_500_000
	bars:=quantFixture(closes,volumes,.01)
	q:=buildQuantFactors(bars,"600519","腾讯前复权")
	if !q.SufficientData||q.DonchianHigh20==nil||*q.DonchianHigh20>=q.CurrentPrice||q.DonchianSignal!="breakout_20_high" { t.Fatalf("expected prior-window breakout: %+v",q) }
	if q.ATRStopLossLong>=q.CurrentPrice||q.ATRTakeProfit2R<=q.CurrentPrice { t.Fatalf("bad ATR brackets: %+v",q) }
	if q.ROC20Pct==nil||*q.ROC20Pct<=10||q.OBVTrend!="rising"||q.VWAP20==nil||q.VWAPBiasPct==nil||*q.VWAPBiasPct<=0||q.MFI14==nil||q.ADX14==nil { t.Fatalf("missing breakout factors: %+v",q) }
	if q.QuantCompositeScore<65 { t.Fatalf("expected positive independent factor score, got %d",q.QuantCompositeScore) }

	// A current-bar high must not contaminate the prior 20-bar Donchian boundary.
	bars[59].High=9999
	q2:=buildQuantFactors(bars,"600519","test")
	if q2.DonchianHigh20==nil||math.Abs(*q2.DonchianHigh20-*q.DonchianHigh20)>1e-12 { t.Fatalf("Donchian included current bar: before=%v after=%v",q.DonchianHigh20,q2.DonchianHigh20) }
}

func TestQuantFactorsDowntrendAndSerialization(t *testing.T) {
	closes:=make([]float64,61);for i:=range closes { closes[i]=120-float64(i) }
	q:=buildQuantFactors(quantFixture(closes,nil,.01),"688001","test")
	if q.DonchianSignal!="breakdown_20_low"||q.ROC20Pct==nil||*q.ROC20Pct>=0||q.MaxDrawdown60Pct==nil||*q.MaxDrawdown60Pct>=-15||q.ADXDirection!="bearish" { t.Fatalf("downtrend factors missing: %+v",q) }
	if q.ROC60Pct==nil||q.Sharpe60==nil||q.DistFromHigh60Pct==nil { t.Fatalf("60-day metrics missing: %+v",q) }
	if _,err:=json.Marshal(q);err!=nil { t.Fatalf("factor JSON contains NaN/Inf: %v",err) }
}

func TestQuantFactorsSanitizesInvalidOHLCVAndDoesNotMutateInput(t *testing.T) {
	closes:=make([]float64,40);for i:=range closes { closes[i]=20+float64(i)*.1 }
	bars:=quantFixture(closes,nil,.01)
	bars[10].Open=math.NaN();bars[10].High=0;bars[10].Low=0;bars[10].Volume=math.NaN()
	original:=bars[10]
	q:=buildQuantFactors(bars,"600519","test")
	if !q.SufficientData||q.BarsAnalyzed!=40 { t.Fatalf("invalid placeholders should be sanitized: %+v",q) }
	if !math.IsNaN(bars[10].Open)||bars[10].High!=original.High||bars[10].Low!=original.Low||!math.IsNaN(bars[10].Volume) { t.Fatal("input bars were mutated") }
	if _,err:=json.Marshal(q);err!=nil { t.Fatalf("sanitized result is not finite: %v",err) }
}

func TestQuantFactorsSortsBarsAndIntegratesIntoDecision(t *testing.T) {
	closes:=make([]float64,65);for i:=range closes { closes[i]=80+float64(i)*.35+math.Sin(float64(i)) }
	bars:=quantFixture(closes,nil,.012)
	for i,j:=0,len(bars)-1;i<j;i,j=i+1,j-1 { bars[i],bars[j]=bars[j],bars[i] }
	q:=buildQuantFactors(bars,"600519","test")
	if q.DataDate!="2026-03-06"||q.BarsAnalyzed!=65||q.ROC60Pct==nil { t.Fatalf("bars were not sorted before calculation: %+v",q) }

	r:=decisionFixture()
	r.Stock=Stock{Code:"600519",Name:"测试"}
	r.Source="腾讯财经前复权"
	d:=buildDecision(r)
	if d==nil||d.QuantFactors==nil||!d.QuantFactors.SufficientData||d.QuantFactors.DataDate!=d.Date||d.QuantFactors.DataSource!=r.Source { t.Fatalf("quant factors not attached to decision snapshot: %+v",d) }
	if d.Version!="rules-v1"||d.Coverage!=31 { t.Fatalf("quant engine must not alter legacy decision version or coverage: %+v",d) }
}
