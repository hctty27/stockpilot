package main

import (
 "fmt"
 "math"
)

type SignalDimension struct {
 Key string `json:"key"`
 Score *int `json:"score,omitempty"`
 Signals []string `json:"signals"`
 Available int `json:"available"`
 Total int `json:"total"`
}
type DecisionDashboard struct {
 Version string `json:"version"`
 QuantFactors *QuantFactorResult `json:"quant_factors,omitempty"`
 Strategies *StrategySnapshot `json:"strategy_snapshot,omitempty"`
 Agents *AgentTrace `json:"agent_trace,omitempty"`
 Technical *TechnicalContext `json:"technical_context,omitempty"`
 Chips *ChipDistribution `json:"chip_distribution,omitempty"`
 Levels *ActionLevels `json:"action_levels,omitempty"`
 Checklist *TradingChecklist `json:"trading_checklist,omitempty"`
 Fundamental *FundamentalReview `json:"fundamental_review,omitempty"`
 Notices *NoticeReview `json:"notice_review,omitempty"`
 Date string `json:"date"`
 Dimensions []SignalDimension `json:"dimensions"`
 Score *int `json:"score,omitempty"`
 Coverage int `json:"coverage_pct"`
 ShortTrend string `json:"short_trend"`
 MediumTrend string `json:"medium_trend"`
 RangeLow float64 `json:"range_low"`
 RangeHigh float64 `json:"range_high"`
 ATR14 float64 `json:"atr14"`
 ATRPercent float64 `json:"atr_pct"`
 RiskLevel string `json:"risk_level"`
 Risks []string `json:"risks"`
 Missing []string `json:"missing"`
}
type signalRule struct{label string;value *float64;threshold float64}
func numptr(v float64)*float64{return &v}
func validSignal(p *float64)bool{return p!=nil&&!math.IsNaN(*p)&&!math.IsInf(*p,0)}
func evaluateDimension(key string,rules []signalRule,min int)SignalDimension{
 d:=SignalDimension{Key:key,Total:len(rules),Signals:[]string{}}
 sum:=0
 for _,r:=range rules{
  if !validSignal(r.value){d.Signals=append(d.Signals,r.label+"：缺失");continue}
  d.Available++
  switch{case *r.value>r.threshold:sum+=100;d.Signals=append(d.Signals,r.label+"：正向")
  case *r.value<r.threshold:d.Signals=append(d.Signals,r.label+"：负向")
  default:sum+=50;d.Signals=append(d.Signals,r.label+"：中性")}
 }
 if d.Available>=min{v:=int(math.Round(float64(sum)/float64(d.Available)));d.Score=&v}
 return d
}
func trendLabel(a,b float64)string{
 if a>b{return "偏强"};if a<b{return "偏弱"};return "持平"
}
// Levels and ATR use the same adjusted historical bars, not intraday quotes.
// Scores are transparent heuristic signals, never return probabilities.
func buildDecision(r Report)*DecisionDashboard{
 n:=len(r.Bars);if n<35{return nil}
 last:=r.Bars[n-1];if last.Close<=0{return nil}
 i:=r.Indicators
 d:=&DecisionDashboard{Version:"rules-v1",Date:last.Date,QuantFactors:buildQuantFactors(r.Bars,r.Stock.Code,r.Source),ShortTrend:trendLabel(i.MA5,i.MA10),MediumTrend:trendLabel(i.MA10,i.MA20),RangeLow:math.Inf(1),RangeHigh:math.Inf(-1),Risks:[]string{},Missing:[]string{}}
 for _,b:=range r.Bars[n-20:]{d.RangeLow=math.Min(d.RangeLow,b.Low);d.RangeHigh=math.Max(d.RangeHigh,b.High)}
 for k:=n-14;k<n;k++{b:=r.Bars[k];prev:=r.Bars[k-1].Close;d.ATR14+=math.Max(b.High-b.Low,math.Max(math.Abs(b.High-prev),math.Abs(b.Low-prev)))}
 d.ATR14/=14;d.ATRPercent=100*d.ATR14/last.Close
 d.Technical=buildTechnicalContext(r.Bars,i)
 d.Levels=buildActionLevels(r,d)
 if d.Technical!=nil&&d.Technical.ChaseRisk!=nil&&*d.Technical.ChaseRisk{d.Risks=append(d.Risks,"收盘价高于MA5超过5%（固定规则阈值），关注追高风险")}
 tech:=evaluateDimension("technical",[]signalRule{{"收盘价相对MA20",numptr(last.Close-i.MA20),0},{"MA5相对MA10",numptr(i.MA5-i.MA10),0},{"MA10相对MA20",numptr(i.MA10-i.MA20),0},{"MACD柱",numptr(i.MACD),0}},4)
 var f FinancialPeriod
 if r.Company!=nil&&len(r.Company.Financials)>0{f=r.Company.Financials[0]}
 fundamental:=evaluateDimension("fundamental",[]signalRule{{"归母净利润",f.NetProfit,0},{"营收同比",f.RevenueYoY,0},{"归母净利润同比",f.ProfitYoY,0},{"加权ROE",f.ROE,0}},2)
 var latest,sum *float64
 var indices [3]*float64
 if r.Market!=nil{
  if fs:=r.Market.Flows;len(fs)>0{
   latest=numptr(fs[len(fs)-1].Main)
   if len(fs)>=3{v:=0.;for _,flow:=range fs{v+=flow.Main};sum=&v}
  }
  for _,q:=range r.Market.Indices{switch q.Code{case "000001":indices[0]=q.Change;case "399001":indices[1]=q.Change;case "399006":indices[2]=q.Change}}
 }
 flow:=evaluateDimension("flow",[]signalRule{{"最新主力净流入",latest,0},{"近3至5条主力净流入合计",sum,0}},2)
 market:=evaluateDimension("market",[]signalRule{{"上证指数涨跌",indices[0],0},{"深证成指涨跌",indices[1],0},{"创业板指涨跌",indices[2],0}},2)
 d.Dimensions=[]SignalDimension{tech,fundamental,flow,market}
 available,total,weighted,weights:=0,0,0,0
 for j,dim:=range d.Dimensions{
  available+=dim.Available;total+=dim.Total
  if dim.Score!=nil{w:=[]int{40,30,20,10}[j];weighted+=w**dim.Score;weights+=w}else{d.Missing=append(d.Missing,dim.Key)}
 }
 d.Coverage=int(math.Round(100*float64(available)/float64(total)))
 // Require all four dimensions and at least 80% of rule inputs for comparability.
 if weights==100&&d.Coverage>=80{v:=int(math.Round(float64(weighted)/100));d.Score=&v}
 d.RiskLevel="常规波动提示"
 if d.ATRPercent>=5{d.RiskLevel="高波动";d.Risks=append(d.Risks,"ATR14/收盘价达到5%（规则阈值）")}else if d.ATRPercent>=3{d.RiskLevel="较高波动";d.Risks=append(d.Risks,"ATR14/收盘价达到3%（规则阈值）")}
 if i.RSI>=70{d.Risks=append(d.Risks,"RSI14达到70，关注过热风险")}else if i.RSI<=30{d.Risks=append(d.Risks,"RSI14低于或等于30，关注弱势及反弹不确定性")}
 if validSignal(f.NetProfit)&&*f.NetProfit<0{d.Risks=append(d.Risks,"最近披露报告期归母净利润为负")}
 if len(d.Missing)>0||d.Coverage<100{d.Risks=append(d.Risks,"部分量化规则数据缺失，结论受限")}
 if len(r.News)==0{d.Risks=append(d.Risks,"未取得新闻检索结果")}
 if r.Company==nil||len(r.Company.Announcements)==0{d.Risks=append(d.Risks,"未取得公司公告索引")}
 d.Fundamental=buildFundamentalReview(r)
 d.Notices=buildNoticeReview(r.Company)
 d.Checklist=buildTradingChecklist(r,d)
 return d
}
func(d *DecisionDashboard)notification()string{
 if d==nil{return ""}
 score:="数据不足，未评分";if d.Score!=nil{score=fmt.Sprintf("%d/100",*d.Score)}
 return fmt.Sprintf("规则评分：%s（非上涨概率）｜规则输入完整度：%d%%\n日线日期：%s｜短线%s｜中期%s\n20日历史区间：%.2f–%.2f（复权口径）｜ATR14：%.2f%%\n波动提示：%s\n\n",score,d.Coverage,d.Date,d.ShortTrend,d.MediumTrend,d.RangeLow,d.RangeHigh,d.ATRPercent,d.RiskLevel)
}
