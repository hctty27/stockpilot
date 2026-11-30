package main

import "math"

type ActionScenario struct {
	Kind string `json:"kind"`
	Entry float64 `json:"entry"`
	EntryLow float64 `json:"entry_low"`
	EntryHigh float64 `json:"entry_high"`
	StopLoss float64 `json:"stop_loss"`
	TakeProfit float64 `json:"take_profit"`
	RiskPct float64 `json:"risk_pct"`
	RewardPct float64 `json:"reward_pct"`
	RewardRiskRatio float64 `json:"reward_risk_ratio"`
}

type ActionLevels struct {
	Version string `json:"version"`
	Date string `json:"date"`
	PriceBasis string `json:"price_basis"`
	Reason string `json:"reason"`
	Scenarios []ActionScenario `json:"scenarios"`
}

func buildActionLevels(r Report,d *DecisionDashboard)*ActionLevels{
	if d==nil||len(r.Bars)<35{return nil}
	last:=r.Bars[len(r.Bars)-1]
	out:=&ActionLevels{Version:"ma-pullback-v1",Date:last.Date,PriceBasis:"forward_adjusted_daily",Scenarios:[]ActionScenario{}}
	i:=r.Indicators
	if !positiveFinite(last.Close)||!positiveFinite(i.MA5)||!positiveFinite(i.MA10)||!positiveFinite(i.MA20)||!positiveFinite(d.ATR14)||!positiveFinite(d.RangeHigh){
		out.Reason="有效均线、ATR或历史高点不足，不生成价位场景"
		return out
	}
	if !(i.MA5>i.MA10&&i.MA10>i.MA20&&last.Close>=i.MA5){
		out.Reason="不满足严格多头排列及收盘价不低于MA5的条件，不生成多头回踩场景"
		return out
	}
	stop:=i.MA20-.5*d.ATR14
	target:=d.RangeHigh
	for _,candidate:=range []struct{kind string;entry float64}{{"ideal",i.MA5},{"secondary",i.MA10}}{
		entry:=candidate.entry
		low:=entry-.25*d.ATR14
		high:=math.Min(entry+.25*d.ATR14,last.Close)
		// Require the entire entry interval to lie between the risk and target levels.
		if !positiveFinite(stop)||!positiveFinite(low)||!positiveFinite(high)||!(stop<low&&low<=entry&&entry<=high&&high<target){continue}
		risk,reward:=entry-stop,target-entry
		riskPct,rewardPct,ratio:=100*risk/entry,100*reward/entry,reward/risk
		if !positiveFinite(riskPct)||!positiveFinite(rewardPct)||!positiveFinite(ratio){continue}
		out.Scenarios=append(out.Scenarios,ActionScenario{candidate.kind,entry,low,high,stop,target,riskPct,rewardPct,ratio})
	}
	if len(out.Scenarios)==0{out.Reason="风险参考位、回踩区间或历史目标顺序无效，不生成价位场景";return out}
	out.Reason="满足历史均线条件，以下仅为假设回踩观察区间"
	if d.Technical!=nil&&d.Technical.ChaseRisk!=nil&&*d.Technical.ChaseRisk{out.Reason="MA5正乖离超过5%，仅供等待回踩的假设场景，不代表当前入场条件成立"}
	return out
}
