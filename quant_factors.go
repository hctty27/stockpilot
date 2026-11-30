package main

import (
	"math"
	"sort"
)

// QuantFactorResult is an additive, independently versioned factor snapshot.
// All price-derived fields use the same forward-adjusted daily bars as Report.Bars.
// Optional metrics stay nil until their minimum lookback or valid input is available.
type QuantFactorResult struct {
	Version string `json:"version"`
	Code string `json:"code"`
	DataDate string `json:"data_date"`
	DataSource string `json:"data_source,omitempty"`
	PriceBasis string `json:"price_basis"`
	BarsAnalyzed int `json:"bars_analyzed"`
	CurrentPrice float64 `json:"current_price"`
	SufficientData bool `json:"sufficient_data"`

	BollUpper float64 `json:"boll_upper"`
	BollMid float64 `json:"boll_mid"`
	BollLower float64 `json:"boll_lower"`
	BollPctB float64 `json:"boll_pct_b"`
	BollBandwidthPct float64 `json:"boll_bandwidth_pct"`
	PrevBollBandwidthPct *float64 `json:"prev_boll_bandwidth_pct,omitempty"`
	BollSqueeze bool `json:"boll_squeeze"`
	BollSqueezePrior bool `json:"boll_squeeze_prior"`
	BollSqueezeBreakout bool `json:"boll_squeeze_breakout"`

	DonchianHigh20 *float64 `json:"donchian_high_20,omitempty"`
	DonchianLow20 *float64 `json:"donchian_low_20,omitempty"`
	DonchianHigh10 float64 `json:"donchian_high_10"`
	DonchianLow10 float64 `json:"donchian_low_10"`
	DonchianSignal string `json:"donchian_signal"`

	ATR14 float64 `json:"atr_14"`
	ATRPercent float64 `json:"atr_pct"`
	ATRStopLossLong float64 `json:"atr_stop_loss_long"`
	ATRTrailingStopLong *float64 `json:"atr_trailing_stop_long,omitempty"`
	ATRTrailingStopBreached bool `json:"atr_trailing_stop_breached"`
	ATRTakeProfit2R float64 `json:"atr_take_profit_2r"`
	HV20AnnualizedPct *float64 `json:"hv_20_annualized_pct,omitempty"`
	VCPContractionRatio *float64 `json:"vcp_contraction_ratio,omitempty"`

	KDJK float64 `json:"kdj_k"`
	KDJD float64 `json:"kdj_d"`
	KDJJ float64 `json:"kdj_j"`
	KDJStatus string `json:"kdj_status"`

	ADX14 *float64 `json:"adx_14,omitempty"`
	PlusDI14 *float64 `json:"plus_di_14,omitempty"`
	MinusDI14 *float64 `json:"minus_di_14,omitempty"`
	ADXRegime string `json:"adx_regime"`
	ADXDirection string `json:"adx_direction"`

	OBV float64 `json:"obv"`
	OBVMA20 float64 `json:"obv_ma20"`
	OBVTrend string `json:"obv_trend"`
	OBVDivergence string `json:"obv_divergence"`
	VWAP20 *float64 `json:"vwap_20,omitempty"`
	VWAPBiasPct *float64 `json:"vwap_bias_pct,omitempty"`
	MFI14 *float64 `json:"mfi_14,omitempty"`
	MFIStatus string `json:"mfi_status"`

	ROC5Pct *float64 `json:"roc_5_pct,omitempty"`
	ROC20Pct *float64 `json:"roc_20_pct,omitempty"`
	ROC60Pct *float64 `json:"roc_60_pct,omitempty"`
	MaxDrawdown60Pct *float64 `json:"max_drawdown_60_pct,omitempty"`
	DistFromHigh60Pct *float64 `json:"dist_from_high_60_pct,omitempty"`
	Sharpe60 *float64 `json:"sharpe_60,omitempty"`

	QuantRegime string `json:"quant_regime"`
	QuantCompositeScore int `json:"quant_composite_score"`
	FactorSignals []string `json:"factor_signals"`
}

func quantFinite(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v, 0) }
func quantPtr(v float64) *float64 { if !quantFinite(v) { return nil }; return &v }

func quantMean(values []float64) float64 {
	if len(values)==0 { return 0 }
	sum:=0.0
	for _,v:=range values { sum+=v }
	return sum/float64(len(values))
}

func quantPercentile(values []float64,p float64) float64 {
	if len(values)==0 { return 0 }
	cp:=append([]float64(nil),values...)
	sort.Float64s(cp)
	if p<=0 { return cp[0] }; if p>=100 { return cp[len(cp)-1] }
	pos:=p/100*float64(len(cp)-1)
	lo:=int(math.Floor(pos)); hi:=int(math.Ceil(pos))
	if lo==hi { return cp[lo] }
	return cp[lo]+(cp[hi]-cp[lo])*(pos-float64(lo))
}

func quantWilderSmooth(values []float64,period int) []float64 {
	out:=make([]float64,len(values))
	for i:=range out { out[i]=math.NaN() }
	if period<=0||len(values)<period { return out }
	sum:=0.0
	for i:=0;i<period;i++ { sum+=values[i] }
	out[period-1]=sum
	for i:=period;i<len(values);i++ { out[i]=out[i-1]-out[i-1]/float64(period)+values[i] }
	return out
}

func prepareQuantBars(input []Bar) []Bar {
	work:=append([]Bar(nil),input...)
	sort.SliceStable(work,func(i,j int)bool{return work[i].Date<work[j].Date})
	out:=make([]Bar,0,len(work))
	for _,b:=range work {
		if !positiveFinite(b.Close) { continue }
		if !positiveFinite(b.Open) { b.Open=b.Close }
		if !positiveFinite(b.High) { b.High=b.Close }
		if !positiveFinite(b.Low) { b.Low=b.Close }
		b.High=math.Max(b.High,math.Max(b.Open,b.Close))
		b.Low=math.Min(b.Low,math.Min(b.Open,b.Close))
		if !quantFinite(b.Volume)||b.Volume<0 { b.Volume=0 }
		out=append(out,b)
	}
	return out
}

// buildQuantFactors mirrors the upstream daily-OHLCV factor contract while
// keeping it separate from StockPilot's existing rules-v1 decision score.
// Donchian levels exclude the current bar to avoid lookahead bias.
func buildQuantFactors(input []Bar,code,source string) *QuantFactorResult {
	bars:=prepareQuantBars(input)
	n:=len(bars)
	q:=&QuantFactorResult{
		Version:"upstream-quant-factors-compatible-v1",
		Code:code,
		DataSource:source,
		PriceBasis:"前复权日线（与报告历史K线一致）",
		BarsAnalyzed:n,
		SufficientData:n>=20,
		DonchianSignal:"inside",
		KDJStatus:"neutral",
		ADXRegime:"unknown",
		ADXDirection:"neutral",
		OBVTrend:"flat",
		OBVDivergence:"none",
		MFIStatus:"neutral",
		QuantRegime:"insufficient_data",
		QuantCompositeScore:50,
		FactorSignals:[]string{},
	}
	if n>0 { q.DataDate=bars[n-1].Date; q.CurrentPrice=bars[n-1].Close }
	if n<20 { return q }

	close:=make([]float64,n); high:=make([]float64,n); low:=make([]float64,n); volume:=make([]float64,n)
	for i,b:=range bars { close[i]=b.Close;high[i]=b.High;low[i]=b.Low;volume[i]=b.Volume }
	curr:=close[n-1]
	signals:=make([]string,0,12)

	// 1. Bollinger Bands (20,2), population standard deviation (ddof=0).
	bwSeries:=make([]float64,n)
	for i:=range bwSeries { bwSeries[i]=math.NaN() }
	for i:=19;i<n;i++ {
		window:=close[i-19:i+1]
		mid:=quantMean(window); variance:=0.0
		for _,v:=range window { d:=v-mid;variance+=d*d }
		std:=math.Sqrt(variance/20)
		upper,lower:=mid+2*std,mid-2*std
		bw:=0.0
		if mid>0 { bw=(upper-lower)/mid*100 }
		bwSeries[i]=bw
		if i==n-1 { q.BollMid=mid;q.BollUpper=upper;q.BollLower=lower;q.BollBandwidthPct=bw }
	}
	span:=q.BollUpper-q.BollLower
	if span>1e-12 { q.BollPctB=(curr-q.BollLower)/span } else { q.BollPctB=.5 }
	validBW:=make([]float64,0,60)
	for i:=19;i<n;i++ { if quantFinite(bwSeries[i]) { validBW=append(validBW,bwSeries[i]) } }
	if len(validBW)>60 { validBW=validBW[len(validBW)-60:] }
	if len(validBW)>=5 { q25:=quantPercentile(validBW,25);q.BollSqueeze=q.BollBandwidthPct<=math.Max(6,q25*1.1)&&q.BollBandwidthPct<12 } else { q.BollSqueeze=q.BollBandwidthPct<6 }
	if n>=21&&quantFinite(bwSeries[n-2]) {
		prev:=bwSeries[n-2];q.PrevBollBandwidthPct=quantPtr(prev)
		prior:=make([]float64,0,60)
		for i:=19;i<n-1;i++ { if quantFinite(bwSeries[i]) { prior=append(prior,bwSeries[i]) } }
		if len(prior)>60 { prior=prior[len(prior)-60:] }
		if len(prior)>=5 { q.BollSqueezePrior=prev<=math.Max(6,quantPercentile(prior,25)*1.1)&&prev<12 } else { q.BollSqueezePrior=prev<6 }
	}
	if q.BollSqueeze { signals=append(signals,"布林带宽收缩（波动率突破观察）") } else if q.BollPctB>=1 { signals=append(signals,"收盘价突破布林上轨") } else if q.BollPctB<=0 { signals=append(signals,"收盘价低于布林下轨") }

	// 2. Donchian channels use prior bars only.
	prior10High:=high[n-11:n-1];prior10Low:=low[n-11:n-1]
	q.DonchianHigh10=prior10High[0];q.DonchianLow10=prior10Low[0]
	for _,v:=range prior10High { q.DonchianHigh10=math.Max(q.DonchianHigh10,v) }
	for _,v:=range prior10Low { q.DonchianLow10=math.Min(q.DonchianLow10,v) }
	if n>=21 {
		hi,lo:=high[n-21],low[n-21]
		for i:=n-20;i<n-1;i++ { hi=math.Max(hi,high[i]);lo=math.Min(lo,low[i]) }
		q.DonchianHigh20=quantPtr(hi);q.DonchianLow20=quantPtr(lo)
		switch {
		case curr>hi: q.DonchianSignal="breakout_20_high";signals=append(signals,"突破20日唐奇安上轨")
		case curr<lo: q.DonchianSignal="breakdown_20_low";signals=append(signals,"跌破20日唐奇安下轨")
		case curr<q.DonchianLow10: q.DonchianSignal="breakdown_10_low";signals=append(signals,"跌破10日唐奇安跟踪线")
		}
	} else if curr<q.DonchianLow10 { q.DonchianSignal="breakdown_10_low";signals=append(signals,"跌破10日唐奇安跟踪线") }

	if q.BollSqueezePrior&&q.PrevBollBandwidthPct!=nil&&q.BollBandwidthPct>*q.PrevBollBandwidthPct*1.05&&((span>1e-12&&curr>q.BollUpper)||q.DonchianSignal=="breakout_20_high") {
		q.BollSqueezeBreakout=true;signals=append(signals,"布林带收缩释放并向上突破")
	}

	// 3. ATR(14), Chandelier stop, annualized HV20, and VCP contraction.
	tr:=make([]float64,n)
	for i:=0;i<n;i++ {
		prev:=close[i];if i>0 { prev=close[i-1] }
		tr[i]=math.Max(high[i]-low[i],math.Max(math.Abs(high[i]-prev),math.Abs(low[i]-prev)))
	}
	atr:=make([]float64,n);atr[0]=tr[0]
	for i:=1;i<n;i++ { atr[i]=atr[i-1]*(13.0/14.0)+tr[i]/14.0 }
	q.ATR14=math.Max(0,atr[n-1]);q.ATRPercent=q.ATR14/curr*100
	q.ATRStopLossLong=math.Max(0,curr-2*q.ATR14);q.ATRTakeProfit2R=curr+4*q.ATR14
	if n>=21 {
		prevATR:=atr[n-2]
		peak:=high[n-21]
		for i:=n-20;i<n-1;i++ { peak=math.Max(peak,high[i]) }
		stop:=math.Max(0,peak-2*prevATR);q.ATRTrailingStopLong=quantPtr(stop)
		if stop>0&&curr<stop { q.ATRTrailingStopBreached=true;signals=append(signals,"跌破Chandelier 2倍ATR追踪止损") }
	}
	if n>=21 {
		logReturns:=make([]float64,0,20)
		for i:=n-20;i<n;i++ { logReturns=append(logReturns,math.Log(close[i]/close[i-1])) }
		if len(logReturns)>=2 {
			mean:=quantMean(logReturns);ss:=0.0
			for _,v:=range logReturns { d:=v-mean;ss+=d*d }
			hv:=math.Sqrt(ss/float64(len(logReturns)-1))*math.Sqrt(252)*100
			q.HV20AnnualizedPct=quantPtr(hv)
		}
	}
	if n>=31 {
		recentMean:=quantMean(close[n-11:n-1]);priorMean:=quantMean(close[n-31:n-11])
		recentHi,recentLo:=high[n-11],low[n-11]
		for i:=n-10;i<n-1;i++ { recentHi=math.Max(recentHi,high[i]);recentLo=math.Min(recentLo,low[i]) }
		priorHi,priorLo:=high[n-31],low[n-31]
		for i:=n-30;i<n-11;i++ { priorHi=math.Max(priorHi,high[i]);priorLo=math.Min(priorLo,low[i]) }
		recentRange,priorRange:=0.0,0.0
		if recentMean>0 { recentRange=(recentHi-recentLo)/recentMean }
		if priorMean>0 { priorRange=(priorHi-priorLo)/priorMean }
		if priorRange>1e-9 { ratio:=recentRange/priorRange;q.VCPContractionRatio=quantPtr(ratio);if ratio<.65 { signals=append(signals,"VCP波动收缩（相对前20日）") } }
	}

	// 4. KDJ(9,3,3), with deterministic 50/50 initialization.
	kVal,dVal:=50.0,50.0
	kArr,dArr:=make([]float64,n),make([]float64,n)
	for i:=0;i<n;i++ {
		start:=i-8;if start<0 { start=0 }
		lo,hi:=low[start],high[start]
		for j:=start+1;j<=i;j++ { lo=math.Min(lo,low[j]);hi=math.Max(hi,high[j]) }
		rsv:=50.0
		if hi-lo>1e-12 { rsv=(close[i]-lo)*100/(hi-lo) }
		kVal=(2.0/3.0)*kVal+(1.0/3.0)*rsv
		dVal=(2.0/3.0)*dVal+(1.0/3.0)*kVal
		kArr[i],dArr[i]=kVal,dVal
	}
	q.KDJK=kArr[n-1];q.KDJD=dArr[n-1];q.KDJJ=3*q.KDJK-2*q.KDJD
	prevK,prevD:=kArr[n-2],dArr[n-2]
	switch {
	case prevK<=prevD&&q.KDJK>q.KDJD:
		q.KDJStatus="golden_cross";if q.KDJD<35 { q.KDJStatus="golden_cross_low" };signals=append(signals,"KDJ金叉")
	case prevK>=prevD&&q.KDJK<q.KDJD:
		q.KDJStatus="death_cross";if q.KDJD>70 { q.KDJStatus="death_cross_high" };signals=append(signals,"KDJ死叉")
	case q.KDJJ>90||(q.KDJK>80&&q.KDJD>80): q.KDJStatus="overbought"
	case q.KDJJ<15||(q.KDJK<20&&q.KDJD<20): q.KDJStatus="oversold";signals=append(signals,"KDJ处于超卖区")
	}

	// 5. Wilder ADX(14) and directional indicators; stable values need >=28 bars.
	if n>=28 {
		up:=make([]float64,n-1);down:=make([]float64,n-1);trDiff:=make([]float64,n-1)
		for i:=1;i<n;i++ {
			u:=high[i]-high[i-1];d:=low[i-1]-low[i]
			if u>d&&u>0 { up[i-1]=u }
			if d>u&&d>0 { down[i-1]=d }
			trDiff[i-1]=tr[i]
		}
		atrW:=quantWilderSmooth(trDiff,14);plusW:=quantWilderSmooth(up,14);minusW:=quantWilderSmooth(down,14)
		pdi:=make([]float64,n-1);mdi:=make([]float64,n-1);dx:=make([]float64,n-1)
		for i:=range pdi {
			if quantFinite(atrW[i])&&atrW[i]>1e-12 { pdi[i]=plusW[i]/atrW[i]*100;mdi[i]=minusW[i]/atrW[i]*100 }
			sum:=pdi[i]+mdi[i];if sum>1e-12 { dx[i]=math.Abs(pdi[i]-mdi[i])/sum*100 }
		}
		dxValid:=dx[13:]
		if len(dxValid)>=14 {
			adx:=quantMean(dxValid[:14])
			for i:=14;i<len(dxValid);i++ { adx=(adx*13+dxValid[i])/14 }
			lastPDI,lastMDI:=pdi[len(pdi)-1],mdi[len(mdi)-1]
			q.ADX14=quantPtr(adx);q.PlusDI14=quantPtr(lastPDI);q.MinusDI14=quantPtr(lastMDI)
			if adx>=25 { q.ADXRegime="strong_trend" } else if adx>=18 { q.ADXRegime="emerging_trend" } else { q.ADXRegime="range_bound" }
			if lastPDI>lastMDI+1 { q.ADXDirection="bullish" } else if lastMDI>lastPDI+1 { q.ADXDirection="bearish" }
			if q.ADXRegime=="strong_trend" { signals=append(signals,"ADX确认强趋势："+q.ADXDirection) }
		}
	}

	// 6. OBV, VWAP20, and MFI14.
	obv:=make([]float64,n)
	for i:=1;i<n;i++ { if close[i]>close[i-1] { obv[i]=obv[i-1]+volume[i] } else if close[i]<close[i-1] { obv[i]=obv[i-1]-volume[i] } else { obv[i]=obv[i-1] } }
	q.OBV=obv[n-1];q.OBVMA20=quantMean(obv[n-20:])
	totalVolume:=0.0;for _,v:=range volume { totalVolume+=v }
	hasVolume:=totalVolume>0
	if hasVolume {
		volScale:=math.Max(quantMean(volume[n-20:]),1)
		obvDelta:=q.OBV-q.OBVMA20;obv5:=q.OBV-obv[n-6]
		if obvDelta>volScale*.25&&obv5>=0 { q.OBVTrend="rising" } else if obvDelta< -volScale*.25&&obv5<=0 { q.OBVTrend="falling" }
		if floatMin(close[n-10:])<floatMin(close[n-20:n-10])*.99&&floatMin(obv[n-10:])>floatMin(obv[n-20:n-10]) { q.OBVDivergence="bullish_divergence";signals=append(signals,"OBV底背离") } else if floatMax(close[n-10:])>floatMax(close[n-20:n-10])*1.01&&floatMax(obv[n-10:])<floatMax(obv[n-20:n-10]) { q.OBVDivergence="bearish_divergence";signals=append(signals,"OBV顶背离") }

		typical:=make([]float64,n)
		for i:=range typical { typical[i]=(high[i]+low[i]+close[i])/3 }
		vol20:=quantMean(volume[n-20:])*20;weighted:=0.0
		for i:=n-20;i<n;i++ { weighted+=typical[i]*volume[i] }
		if vol20>0 { vwap:=weighted/vol20;q.VWAP20=quantPtr(vwap);if vwap>0 { q.VWAPBiasPct=quantPtr((curr/vwap-1)*100) } }

		posMF,negMF:=0.0,0.0
		for i:=n-14;i<n;i++ {
			raw:=typical[i]*volume[i]
			if typical[i]>typical[i-1] { posMF+=raw } else if typical[i]<typical[i-1] { negMF+=raw }
		}
		if posMF+negMF>0 {
			mfi:=0.0
			if negMF<=1e-12 { mfi=100 } else { ratio:=posMF/negMF;mfi=100-100/(1+ratio) }
			q.MFI14=quantPtr(mfi)
			if mfi>=80 { q.MFIStatus="overbought" } else if mfi<=20 { q.MFIStatus="oversold" } else if mfi>55 { q.MFIStatus="bullish" } else if mfi<45 { q.MFIStatus="bearish" }
		}
	}

	// 7. Cross-horizon momentum and risk.
	if n>=6 { q.ROC5Pct=quantPtr((curr/close[n-6]-1)*100) }
	if n>=21 { q.ROC20Pct=quantPtr((curr/close[n-21]-1)*100) }
	if n>=61 { q.ROC60Pct=quantPtr((curr/close[n-61]-1)*100) }
	if n>=60 {
		win:=close[n-60:];peak:=win[0];maxDD:=0.0
		for _,v:=range win { peak=math.Max(peak,v);dd:=(v/peak-1)*100;maxDD=math.Min(maxDD,dd) }
		q.MaxDrawdown60Pct=quantPtr(maxDD)
		peakHigh:=floatMax(high[n-60:]);if peakHigh>0 { q.DistFromHigh60Pct=quantPtr((curr/peakHigh-1)*100) }
		returns:=make([]float64,0,59)
		for i:=n-59;i<n;i++ { returns=append(returns,close[i]/close[i-1]-1) }
		if len(returns)>=2 {
			mean:=quantMean(returns);ss:=0.0;for _,v:=range returns { d:=v-mean;ss+=d*d }
			std:=math.Sqrt(ss/float64(len(returns)-1));sharpe:=0.0;if std>1e-12 { sharpe=mean/std*math.Sqrt(252) };q.Sharpe60=quantPtr(sharpe)
		}
	}

	// 8. Upstream-compatible standalone factor score/regime. This is not
	// StockPilot's existing rules-v1 score and is never treated as a probability.
	score:=50.0
	if q.ADXRegime=="strong_trend"||q.ADXRegime=="emerging_trend" { if q.ADXDirection=="bullish" { score+=10 } else if q.ADXDirection=="bearish" { score-=10 } }
	switch q.DonchianSignal { case "breakout_20_high":score+=12;case "breakdown_20_low":score-=12;case "breakdown_10_low":score-=6 }
	switch q.KDJStatus { case "golden_cross_low":score+=10;case "golden_cross":score+=5;case "death_cross_high":score-=10;case "death_cross":score-=5 }
	if q.OBVTrend=="rising" { score+=6 } else if q.OBVTrend=="falling" { score-=6 }
	if q.OBVDivergence=="bullish_divergence" { score+=7 } else if q.OBVDivergence=="bearish_divergence" { score-=7 }
	if q.VWAPBiasPct!=nil { if *q.VWAPBiasPct>=0&&*q.VWAPBiasPct<=5 { score+=4 } else if *q.VWAPBiasPct< -2 { score-=4 } }
	if q.MFIStatus=="bullish" { score+=4 } else if q.MFIStatus=="bearish" { score-=4 }
	if q.ROC20Pct!=nil { if *q.ROC20Pct>5 { score+=6 } else if *q.ROC20Pct< -8 { score-=6 } }
	if q.MaxDrawdown60Pct!=nil&&*q.MaxDrawdown60Pct< -20 { score-=5 }
	if q.BollSqueeze||q.BollSqueezeBreakout { score+=3 }
	q.QuantCompositeScore=int(math.Max(0,math.Min(100,math.Round(score))))
	switch {
	case q.ADXRegime=="strong_trend"&&q.ADXDirection=="bullish": q.QuantRegime="trending_bullish"
	case q.ADXRegime=="strong_trend"&&q.ADXDirection=="bearish": q.QuantRegime="trending_bearish"
	case q.BollSqueeze||(q.VCPContractionRatio!=nil&&*q.VCPContractionRatio<.65): q.QuantRegime="volatility_squeeze"
	case q.BollPctB<=.1||q.KDJStatus=="oversold"||q.KDJStatus=="golden_cross_low": q.QuantRegime="oversold_rebound"
	case q.BollPctB>=.95&&(q.KDJStatus=="overbought"||q.MFIStatus=="overbought"): q.QuantRegime="overbought_extension"
	default: q.QuantRegime="range_bound"
	}
	q.FactorSignals=signals
	return q
}

func floatMin(values []float64) float64 { if len(values)==0{return 0};m:=values[0];for _,v:=range values[1:] {m=math.Min(m,v)};return m }
func floatMax(values []float64) float64 { if len(values)==0{return 0};m:=values[0];for _,v:=range values[1:] {m=math.Max(m,v)};return m }
