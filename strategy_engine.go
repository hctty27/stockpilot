package main

import (
 "math"
 "time"
)

// StrategyOpinion is a deterministic research observation, not an order.
type StrategyOpinion struct {
 ID string `json:"id"`
 Name string `json:"name"`
 Signal string `json:"signal"`
 Reasons []string `json:"reasons"`
}
type StrategySnapshot struct {
 Version string `json:"version"`
 DataDate string `json:"data_date"`
 Status string `json:"status"`
 FinalSignal string `json:"final_signal,omitempty"`
 ValidCount int `json:"valid_count"`
 AgreementPct *float64 `json:"agreement_pct,omitempty"`
 Opinions []StrategyOpinion `json:"opinions"`
 Blockers []string `json:"blockers"`
}
var strategyDefinitions=[]struct{ID,Name string}{
 {"bull_trend","多头趋势"},{"turtle_donchian","唐奇安趋势"},{"bollinger_squeeze","布林收口突破"},{"rsi_mean_reversion","RSI/KDJ 均值回归"},{"vcp_breakout","VCP 波动收敛"},
}
func strategyOpinion(i int,signal,reason string)StrategyOpinion{
 d:=strategyDefinitions[i]
 return StrategyOpinion{ID:d.ID,Name:d.Name,Signal:signal,Reasons:[]string{reason}}
}
func unavailableStrategies(reason string)[]StrategyOpinion{
 out:=make([]StrategyOpinion,0,len(strategyDefinitions))
 for i:=range strategyDefinitions{out=append(out,strategyOpinion(i,"unavailable",reason))}
 return out
}
// Count only valid canonical observations. Conflict cannot be outweighed by
// additional correlated indicators. Agreement describes votes, not confidence.
func synthesizeStrategies(s *StrategySnapshot){
 buy,sell,hold:=0,0,0
 seen:=map[string]bool{}
 s.FinalSignal="";s.AgreementPct=nil;s.ValidCount=0
 for _,o:=range s.Opinions{
  if o.ID==""||seen[o.ID]{s.Status="insufficient";return}
  seen[o.ID]=true
  switch o.Signal{case "buy":buy++;case "sell":sell++;case "hold":hold++}
 }
 s.ValidCount=buy+sell+hold
 if s.ValidCount<3{s.Status="insufficient";return}
 if buy>0&&sell>0{s.Status="conflict";s.FinalSignal="hold";return}
 s.Status="ready";s.FinalSignal="hold"
 n:=hold
 if buy>=2&&buy>hold{s.FinalSignal="buy";n=buy}
 if sell>=2&&sell>hold{s.FinalSignal="sell";n=sell}
 s.AgreementPct=numptr(100*float64(n)/float64(s.ValidCount))
}

func buildStrategySnapshot(r Report,d *DecisionDashboard,now time.Time,calendar MarketCalendar)*StrategySnapshot{return buildStrategySnapshotMode(r,d,now,calendar,false)}
func buildHistoricalStrategySnapshot(r Report,d *DecisionDashboard,day time.Time,calendar MarketCalendar)*StrategySnapshot{return buildStrategySnapshotMode(r,d,day,calendar,true)}
func buildStrategySnapshotMode(r Report,d *DecisionDashboard,now time.Time,calendar MarketCalendar,historical bool)*StrategySnapshot{
 s:=&StrategySnapshot{Version:"strategy-rules-v1",Status:"blocked",Opinions:[]StrategyOpinion{},Blockers:[]string{}}
 fail:=func(reason string)*StrategySnapshot{s.Blockers=append(s.Blockers,reason);s.Opinions=unavailableStrategies(reason);return s}
 if len(r.Bars)>0{s.DataDate=r.Bars[len(r.Bars)-1].Date}
 if d==nil||d.QuantFactors==nil||d.Technical==nil{return fail("量化因子或技术上下文缺失")}
 local:=now.In(shanghaiNow().Location())
 date,e:=time.Parse("2006-01-02",s.DataDate)
 if e!=nil||!calendar.verified(local.Year())||!calendar.verified(date.Year()){return fail("交易日历或日线日期未经核验")}
 if historical {if !calendar.isTradingDay(local)||date.Format("2006-01-02")!=s.DataDate{return fail("历史信号日期不是已核验交易日")}} else {expected:=expectedCompletedDay(local,calendar);if expected==""||s.DataDate!=expected{return fail("日线不是预期已完成交易日（延迟或盘中未完成）")}}
 if e:=validateDailySeries(r.Bars,local);e!=nil{return fail("历史日线完整性校验失败")}
 q,t:=d.QuantFactors,d.Technical
 last:=r.Bars[len(r.Bars)-1]
 if !q.SufficientData||q.DataDate!=s.DataDate||q.Code!=r.Stock.Code||d.Date!=s.DataDate||q.BarsAnalyzed!=len(r.Bars)||!positiveFinite(q.CurrentPrice)||math.Abs(q.CurrentPrice-last.Close)>1e-8{return fail("因子日期、股票身份、价格或样本与报告不一致")}
 if last.Volume<=0{return fail("最新日线无成交")}
 i:=r.Indicators
 validMA:=positiveFinite(i.MA5)&&positiveFinite(i.MA10)&&positiveFinite(i.MA20)
 volumeOK:=validSignal(t.DailyVolumeRatio)&&*t.DailyVolumeRatio>0
 adxOK:=validSignal(q.ADX14)&&*q.ADX14>=0&&*q.ADX14<=100&&(q.ADXDirection=="bullish"||q.ADXDirection=="bearish"||q.ADXDirection=="neutral")
 flowOK:=volumeOK&&validSignal(q.VWAP20)&&*q.VWAP20>0
 bullish:=validMA&&i.MA5>i.MA10&&i.MA10>i.MA20
 bearish:=validMA&&i.MA5<i.MA10&&i.MA10<i.MA20
 price:=last.Close
 priorMA20:=0.0
 for _,b:=range r.Bars[len(r.Bars)-21:len(r.Bars)-1]{priorMA20+=b.Close/20}
 risingMA:=i.MA20>priorMA20
 downBreak:=q.DonchianSignal=="breakdown_10_low"||q.DonchianSignal=="breakdown_20_low"
 upBreak:=q.DonchianSignal=="breakout_20_high"
 emit:=func(idx int,signal,reason string){s.Opinions=append(s.Opinions,strategyOpinion(idx,signal,reason))}
 switch{
 case !validMA||!volumeOK||t.ChaseRisk==nil:emit(0,"unavailable","均线、乖离或成交量数据不足")
 case bearish&&price<i.MA20:emit(0,"sell","空头排列且收盘低于MA20")
 case bullish&&risingMA&&price>=i.MA5&&!*t.ChaseRisk&&*t.DailyVolumeRatio>=1:emit(0,"buy","多头排列、MA20上行、价格站上MA5且量能确认")
 default:emit(0,"hold","趋势或量能尚未满足方向条件")
 }
 switch{
 case !validSignal(q.DonchianHigh20)||!validSignal(q.DonchianLow20)||!adxOK:emit(1,"unavailable","前20日通道或ADX不足")
 case downBreak||q.ATRTrailingStopBreached:emit(1,"sell","前序通道或Chandelier追踪防线破位")
 case upBreak&&(risingMA||q.ADXDirection=="bullish")&&flowOK&&q.OBVTrend=="rising":emit(1,"buy","突破前20日最高点并获趋势和OBV确认")
 default:emit(1,"hold","通道突破或确认条件不足")
 }
 switch{
 case !flowOK||!adxOK||!quantFinite(q.BollPctB)||!validSignal(q.PrevBollBandwidthPct):emit(2,"unavailable","布林前序带宽、量价或ADX不足")
 case q.BollPctB<0&&q.ADXDirection=="bearish"&&*t.DailyVolumeRatio>=1.5:emit(2,"sell","放量跌破布林下轨且方向偏空")
 case q.BollSqueezeBreakout&&q.ADXDirection=="bullish"&&price>*q.VWAP20&&(*t.DailyVolumeRatio>=1.5||q.OBVTrend=="rising"):emit(2,"buy","前一日收口释放，向上突破且量价确认")
 default:emit(2,"hold","收口或方向突破尚未得到确认")
 }
 switch{
 case !adxOK||!flowOK||!validSignal(q.MFI14)||!quantFinite(q.KDJJ)||!quantFinite(i.RSI)||i.RSI<0||i.RSI>100:emit(3,"unavailable","ADX、MFI、VWAP或RSI/KDJ不足")
 case *q.ADX14>=28&&q.ADXDirection=="bearish":emit(3,"hold","强空头趋势，禁止逆势反弹判断")
 case q.KDJJ>80&&price>=q.BollMid:emit(3,"sell","反弹至均值且KDJ过热，仅为兑现观察")
 case *q.ADX14<25&&q.KDJStatus=="golden_cross_low"&&(i.RSI<=30||*q.MFI14<=25||q.KDJJ<15)&&(q.BollPctB<=.1||(validSignal(q.VWAPBiasPct)&&*q.VWAPBiasPct<=-4)):emit(3,"buy","非强趋势、超卖偏离及低位金叉共振（使用RSI14）")
 default:emit(3,"hold","均值回归确认条件不足")
 }
 switch{
 case !validMA||!flowOK||!validSignal(q.VCPContractionRatio)||!validSignal(q.ROC60Pct)||!validSignal(q.DistFromHigh60Pct):emit(4,"unavailable","VCP或60日动量、高点数据不足")
 case *q.DistFromHigh60Pct< -15||*q.VCPContractionRatio>1.2:emit(4,"sell","远离60日高点或波动反扩")
 case bullish&&risingMA&&price>i.MA20&&*q.ROC60Pct>0&&*q.DistFromHigh60Pct>=-12&&*q.VCPContractionRatio<.70&&(q.BollSqueezePrior||q.BollSqueeze)&&*t.DailyVolumeRatio>=1.5&&(upBreak||(q.BollSqueezeBreakout&&q.OBVTrend=="rising")):emit(4,"buy","多头趋势中波动收敛并放量突破")
 default:emit(4,"hold","收敛或放量枢轴突破条件不足")
 }
 synthesizeStrategies(s)
 if s.FinalSignal=="buy"{
  if t.ChaseRisk==nil||*t.ChaseRisk{s.Blockers=append(s.Blockers,"MA5乖离数据缺失或超过5%")}
  if !positiveFinite(q.ATRPercent)||q.ATRPercent>=5{s.Blockers=append(s.Blockers,"ATR波动数据缺失或达到5%")}
  if q.ATRTrailingStopLong==nil||q.ATRTrailingStopBreached{s.Blockers=append(s.Blockers,"追踪防线数据缺失或已破位")}
  if len(s.Blockers)>0{s.Status="blocked";s.FinalSignal="";s.AgreementPct=nil}
 }
 return s
}
