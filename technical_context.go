package main

import "math"

// TechnicalContext uses the same daily series as the decision dashboard.
// Missing values remain absent rather than appearing as zero or false.
type TechnicalContext struct {
	BiasMA5Pct *float64 `json:"bias_ma5_pct,omitempty"`
	BiasMA10Pct *float64 `json:"bias_ma10_pct,omitempty"`
	BiasMA20Pct *float64 `json:"bias_ma20_pct,omitempty"`
	DailyVolumeRatio *float64 `json:"daily_volume_ratio,omitempty"`
	MAAlignment string `json:"ma_alignment,omitempty"`
	ChaseRisk *bool `json:"chase_risk,omitempty"`
}

const chaseBiasThreshold = 5.0

func positiveFinite(v float64) bool {
	return v > 0 && !math.IsInf(v, 0) && !math.IsNaN(v)
}

func dailyBias(price, ma float64) *float64 {
	if !positiveFinite(price) || !positiveFinite(ma) { return nil }
	v := 100 * (price-ma)/ma
	if math.IsInf(v,0) || math.IsNaN(v) { return nil }
	return &v
}

func buildTechnicalContext(bars []Bar, i Indicators) *TechnicalContext {
	n := len(bars)
	if n < 20 || !positiveFinite(bars[n-1].Close) { return nil }
	last := bars[n-1]
	t := &TechnicalContext{
		BiasMA5Pct: dailyBias(last.Close,i.MA5),
		BiasMA10Pct: dailyBias(last.Close,i.MA10),
		BiasMA20Pct: dailyBias(last.Close,i.MA20),
	}
	if t.BiasMA5Pct != nil {
		// Tolerate floating-point roundoff at the exact 5% boundary.
		risk := *t.BiasMA5Pct > chaseBiasThreshold+1e-9
		t.ChaseRisk = &risk
	}
	if positiveFinite(i.MA5) && positiveFinite(i.MA10) && positiveFinite(i.MA20) {
		switch {
		case i.MA5 > i.MA10 && i.MA10 > i.MA20: t.MAAlignment = "多头排列"
		case i.MA5 < i.MA10 && i.MA10 < i.MA20: t.MAAlignment = "空头排列"
		default: t.MAAlignment = "非严格多空排列"
		}
	}
	// Latest bar is excluded from the denominator. Zero-volume prior bars
	// are retained; an entirely zero or invalid denominator is unavailable.
	sum := 0.0
	valid := last.Volume >= 0 && !math.IsNaN(last.Volume) && !math.IsInf(last.Volume,0)
	for _, b := range bars[n-6:n-1] {
		if b.Volume < 0 || math.IsNaN(b.Volume) || math.IsInf(b.Volume,0) { valid=false; break }
		sum += b.Volume
	}
	if valid && positiveFinite(sum) {
		v := last.Volume/(sum/5)
		if !math.IsNaN(v) && !math.IsInf(v,0) { t.DailyVolumeRatio = &v }
	}
	return t
}
