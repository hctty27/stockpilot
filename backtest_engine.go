package main

import (
 "context"
 "database/sql"
 "encoding/json"
 "errors"
 "fmt"
 "io"
 "log"
 "math"
 "net/http"
 "os"
 "sort"
 "strings"
 "sync"
 "time"
)

const maxBacktestStocks=10
const backtestMaxBars=500

type BacktestConfig struct{
 Codes []string `json:"codes"`
 StartDate string `json:"start_date"`
 EndDate string `json:"end_date"`
 InitialCapital float64 `json:"initial_capital"`
 MaxPositions int `json:"max_positions"`
 PositionPct float64 `json:"position_pct"`
 CommissionRate float64 `json:"commission_rate"`
 MinCommission float64 `json:"min_commission"`
 StampDutyRate float64 `json:"stamp_duty_rate"`
 TransferFeeRate float64 `json:"transfer_fee_rate"`
 SlippageRate float64 `json:"slippage_rate"`
}
func defaultBacktestConfig()BacktestConfig{return BacktestConfig{StartDate:"2026-01-01",InitialCapital:100000,MaxPositions:5,PositionPct:20,CommissionRate:.0003,MinCommission:5,StampDutyRate:.0005,TransferFeeRate:.00001,SlippageRate:.001}}
func validateBacktestConfig(c *BacktestConfig,cal MarketCalendar,cutoff string)error{
 if c==nil{return errors.New("回测参数缺失")}
 if len(c.Codes)==0||len(c.Codes)>maxBacktestStocks{return errors.New("请选择1至10只自选股")}
 seen:=map[string]bool{};for _,code:=range c.Codes{if !codeRE.MatchString(code)||seen[code]{return errors.New("股票代码无效或重复")};seen[code]=true}
 parse:=func(s string)(time.Time,error){d,e:=time.Parse("2006-01-02",s);if e!=nil||d.Format("2006-01-02")!=s{return time.Time{},errors.New("日期格式须为 YYYY-MM-DD")};return d,nil}
 if c.StartDate==""{c.StartDate="2026-01-01"};if c.EndDate==""{c.EndDate=cutoff}
 start,e:=parse(c.StartDate);if e!=nil{return e};end,e:=parse(c.EndDate);if e!=nil{return e}
 if start.Year()!=2026||end.Year()!=2026||!cal.verified(start.Year())||!cal.verified(end.Year()){return errors.New("当前仅支持已核验交易日历覆盖的2026年回测")}
 if !start.Before(end)||c.EndDate>cutoff||end.Sub(start)>370*24*time.Hour{return errors.New("回测日期范围无效，结束日不得超过最新已完成交易日，区间最多370天")}
 if !positiveFinite(c.InitialCapital)||c.InitialCapital<1000||c.InitialCapital>1e9{return errors.New("初始资金须在1000至10亿元之间")}
 if c.MaxPositions<1||c.MaxPositions>maxBacktestStocks||!positiveFinite(c.PositionPct)||c.PositionPct>100||float64(c.MaxPositions)*c.PositionPct>100.000001{return errors.New("最大持仓数或单只仓位比例无效，最大仓位总和不得超过100%")}
 if !quantFinite(c.CommissionRate)||c.CommissionRate<0||c.CommissionRate>.003||!quantFinite(c.MinCommission)||c.MinCommission<0||c.MinCommission>100{return errors.New("佣金率或最低佣金无效")}
 if !quantFinite(c.StampDutyRate)||c.StampDutyRate<0||c.StampDutyRate>.001||!quantFinite(c.TransferFeeRate)||c.TransferFeeRate<0||c.TransferFeeRate>.001||!quantFinite(c.SlippageRate)||c.SlippageRate<0||c.SlippageRate>.02{return errors.New("税费或滑点参数超出允许范围")}
 return nil
}

type BacktestMarketData struct{Adjusted []Bar;Raw []Bar;Source string}
type BacktestStockInput struct{Stock Stock;Data BacktestMarketData;Signals []string;StrategySignals map[string][]string}
type BacktestMetrics struct{
 InitialEquity float64 `json:"initial_equity"`
 FinalEquity float64 `json:"final_equity"`
 TotalReturnPct float64 `json:"total_return_pct"`
 AnnualizedReturnPct float64 `json:"annualized_return_pct"`
 MaxDrawdownPct float64 `json:"max_drawdown_pct"`
 Sharpe float64 `json:"sharpe"`
 WinRatePct float64 `json:"win_rate_pct"`
 ProfitFactor *float64 `json:"profit_factor,omitempty"`
 ClosedTrades int `json:"closed_trades"`
 OpenPositions int `json:"open_positions"`
 TotalFees float64 `json:"total_fees"`
 Signals int `json:"signals"`
 SkippedLimitUp int `json:"skipped_limit_up"`
 SkippedLimitDown int `json:"skipped_limit_down"`
 SkippedSuspended int `json:"skipped_suspended"`
 BenchmarkReturnPct *float64 `json:"benchmark_return_pct,omitempty"`
}
type BacktestEquityPoint struct{Date string `json:"date"`;Equity float64 `json:"equity"`;Cash float64 `json:"cash"`;DrawdownPct float64 `json:"drawdown_pct"`;Positions int `json:"positions"`}
type BacktestOrder struct{
 Code string `json:"code"`;Name string `json:"name"`;Side string `json:"side"`
 SignalDate string `json:"signal_date"`;Date string `json:"date"`;Shares int64 `json:"shares"`
 ReferencePrice float64 `json:"reference_price"`;Price float64 `json:"price"`;Gross float64 `json:"gross"`
 Commission float64 `json:"commission"`;StampDuty float64 `json:"stamp_duty"`;TransferFee float64 `json:"transfer_fee"`;SlippageCost float64 `json:"slippage_cost"`;TotalFees float64 `json:"total_fees"`
 Reason string `json:"reason"`
}
type BacktestTrade struct{
 Code string `json:"code"`;Name string `json:"name"`;EntryDate string `json:"entry_date"`;ExitDate string `json:"exit_date"`
 Shares int64 `json:"shares"`;EntryPrice float64 `json:"entry_price"`;ExitPrice float64 `json:"exit_price"`
 EntryFees float64 `json:"entry_fees"`;ExitFees float64 `json:"exit_fees"`;SlippageCost float64 `json:"slippage_cost"`
 PnL float64 `json:"pnl"`;ReturnPct float64 `json:"return_pct"`;HoldingBars int `json:"holding_bars"`;ExitReason string `json:"exit_reason"`
}
type BacktestOpenPosition struct{
 Code string `json:"code"`;Name string `json:"name"`;EntryDate string `json:"entry_date"`;Shares int64 `json:"shares"`
 EntryPrice float64 `json:"entry_price"`;MarkPrice float64 `json:"mark_price"`;MarketValue float64 `json:"market_value"`;UnrealizedPnL float64 `json:"unrealized_pnl"`
}
type BacktestStrategyComparison struct{ID string `json:"id"`;Name string `json:"name"`;Metrics BacktestMetrics `json:"metrics"`}
type BacktestResult struct{
 Status string `json:"status"`;Error string `json:"error,omitempty"`;CreatedAt time.Time `json:"created_at"`
 Config BacktestConfig `json:"config"`;DataSources map[string]string `json:"data_sources"`
 Metrics BacktestMetrics `json:"metrics"`;StrategyComparisons []BacktestStrategyComparison `json:"strategy_comparisons"`;EquityCurve []BacktestEquityPoint `json:"equity_curve"`
 Trades []BacktestTrade `json:"trades"`;Orders []BacktestOrder `json:"orders"`;OpenPositions []BacktestOpenPosition `json:"open_positions"`
 Limitations []string `json:"limitations"`
}
type backtestPosition struct{
 code,name,entryDate,exitSignalDate string;shares int64;entryPrice,entryCost,entryFees,entrySlip float64;exitPending bool;exitReason string
}
type backtestFeeBreakdown struct{Commission,Stamp,Transfer,Total float64}
func money2(v float64)float64{return math.Round(v*100)/100}
func backtestFees(c BacktestConfig,gross float64,sell bool)backtestFeeBreakdown{
 commission:=math.Max(gross*c.CommissionRate,c.MinCommission)
 commission=money2(commission);stamp:=0.0;if sell{stamp=money2(gross*c.StampDutyRate)}
 transfer:=money2(gross*c.TransferFeeRate)
 return backtestFeeBreakdown{commission,stamp,transfer,money2(commission+stamp+transfer)}
}
func boardLimitPct(stock Stock,day string)float64{
 code:=stock.Code
 pct:=.10
 if strings.HasPrefix(code,"300")||strings.HasPrefix(code,"301")||strings.HasPrefix(code,"688")||strings.HasPrefix(code,"689"){pct=.20}
 if strings.HasPrefix(code,"4")||strings.HasPrefix(code,"8")||strings.HasPrefix(code,"92"){pct=.30}
 st:=strings.HasPrefix(strings.ToUpper(strings.TrimSpace(stock.Name)),"ST")||strings.HasPrefix(strings.ToUpper(strings.TrimSpace(stock.Name)),"*ST")
 if st&&(pct==.10){if day<"2026-07-06"{return .05};return .10}
 return pct
}
func priceLimitLocked(stock Stock,raw []Bar,index int,side,day string)bool{
 if index<=0||index<5||index>=len(raw)||raw[index].Volume<=0{return false}
 pct:=boardLimitPct(stock,day);prev:=raw[index-1].Close
 if !positiveFinite(prev){return false}
 up:=math.Round(prev*(1+pct)*100)/100;down:=math.Round(prev*(1-pct)*100)/100
 b:=raw[index]
 if side=="buy"{return b.Open>=up-.005&&b.Low>=up-.005}
 if side=="sell"{return b.Open<=down+.005&&b.High<=down+.005}
 return false
}
func validateBacktestMarketData(d BacktestMarketData)error{
 if len(d.Adjusted)<100||len(d.Adjusted)>backtestMaxBars||len(d.Raw)!=len(d.Adjusted){return errors.New("前复权与原始日线数量不足或不一致")}
 for i,a:=range d.Adjusted{
  r:=d.Raw[i]
  if a.Date!=r.Date{return errors.New("前复权与原始日线交易日期不一致")}
  for _,b:=range []Bar{a,r}{
   if _,e:=time.Parse("2006-01-02",b.Date);e!=nil||(i>0&&b.Date<=d.Adjusted[i-1].Date)||!positiveFinite(b.Open)||!positiveFinite(b.High)||!positiveFinite(b.Low)||!positiveFinite(b.Close)||b.High<math.Max(b.Open,b.Close)||b.Low>math.Min(b.Open,b.Close)||!quantFinite(b.Volume)||b.Volume<0{return errors.New("回测行情包含无效OHLCV")}
  }
 }
 return nil
}
type backtestProvider struct{name string;fetch func(context.Context,string)([]Bar,[]Bar,error)}
func backtestProviders()[]backtestProvider{
 p:=[]backtestProvider{{"腾讯前复权+原始日线",fetchTencentBacktest},{"东方财富前复权+原始日线",fetchEastmoneyBacktest}}
 if strings.TrimSpace(os.Getenv("TUSHARE_TOKEN"))!=""{p=append(p,backtestProvider{"Tushare前复权+原始日线",fetchTushareBacktest})}
 return p
}
func fetchBacktestMarketData(ctx context.Context,code string)(BacktestMarketData,error){
 var failures []string
 for _,p:=range backtestProviders(){
  if ctx.Err()!=nil{return BacktestMarketData{},ctx.Err()}
  c,cancel:=context.WithTimeout(ctx,30*time.Second);adj,raw,e:=p.fetch(c,code);cancel()
  d:=BacktestMarketData{Adjusted:adj,Raw:raw,Source:p.name}
  if e==nil{e=validateBacktestMarketData(d)}
  if e==nil{return d,nil}
  failures=append(failures,p.name+": "+e.Error())
 }
 return BacktestMarketData{},errors.New("无法取得日期严格匹配的原始/前复权日线："+strings.Join(failures,"；"))
}
func buildBacktestStrategySignals(stock Stock,d BacktestMarketData,endDate string,calendar MarketCalendar)map[string][]string{
 signals:=map[string][]string{"combined":make([]string,len(d.Adjusted))}
 for _,def:=range strategyDefinitions{signals[def.ID]=make([]string,len(d.Adjusted))}
 for i:=64;i<len(d.Adjusted);i++{
  date:=d.Adjusted[i].Date;if date>endDate{break}
  day,e:=time.ParseInLocation("2006-01-02",date,shanghaiNow().Location());if e!=nil||!calendar.verified(day.Year())||!calendar.isTradingDay(day){continue}
  start:=i-119;if start<0{start=0}
  bars:=append([]Bar(nil),d.Adjusted[start:i+1]...)
  r:=Report{Stock:stock,Source:d.Source,Bars:bars,Indicators:calc(bars)}
  decision:=buildDecision(r);if decision==nil{continue}
  snap:=buildHistoricalStrategySnapshot(r,decision,day.Add(16*time.Hour),calendar)
  if snap.Status=="ready"&&len(snap.Blockers)==0{signals["combined"][i]=snap.FinalSignal}
  // Each rule opinion is independently evaluated, but global risk blockers
  // suppress buys. A blocked/stale data snapshot contains only unavailable votes.
  if snap.Status=="blocked"&&len(snap.Blockers)==0{continue}
  for _,op:=range snap.Opinions{
   if op.Signal=="buy"&&len(snap.Blockers)>0{continue}
   if op.Signal=="buy"||op.Signal=="sell"{signals[op.ID][i]=op.Signal}
  }
 }
 return signals
}
func buildBacktestSignals(stock Stock,d BacktestMarketData,endDate string,calendar MarketCalendar)[]string{return buildBacktestStrategySignals(stock,d,endDate,calendar)["combined"]}
func backtestSignal(in *BacktestStockInput,index int,key string)string{
 if key=="combined"{if index>=0&&index<len(in.Signals){return in.Signals[index]};return ""}
 if in.StrategySignals!=nil{v:=in.StrategySignals[key];if index>=0&&index<len(v){return v[index]}}
 return ""
}
func maxMarketOrderShares(stock Stock)int64{
 if strings.HasPrefix(stock.Code,"688")||strings.HasPrefix(stock.Code,"689"){return 50000}
 if strings.HasPrefix(stock.Code,"300")||strings.HasPrefix(stock.Code,"301"){return 150000}
 return 1000000
}
func maxAffordableShares(c BacktestConfig,stock Stock,cash,target,price float64)int64{
 if !positiveFinite(price)||cash<=0||target<=0{return 0}
 limit:=math.Min(cash,target);orderCap:=maxMarketOrderShares(stock)
 if strings.HasPrefix(stock.Code,"688")||strings.HasPrefix(stock.Code,"689"){
  shares:=math.Floor(limit/price);if shares>float64(orderCap){shares=float64(orderCap)};lo,hi:=int64(0),int64(shares)
  for lo<hi{mid:=lo+(hi-lo+1)/2;gross:=float64(mid)*price;if gross+backtestFees(c,gross,false).Total<=cash+1e-8{lo=mid}else{hi=mid-1}}
  if lo<200{return 0};return lo
 }
 lots:=math.Floor(limit/(price*100));capLots:=float64(orderCap/100);if lots>capLots{lots=capLots};maxLots:=int64(lots)
 lo,hi:=int64(0),maxLots
 for lo<hi{mid:=lo+(hi-lo+1)/2;gross:=float64(mid*100)*price;if gross+backtestFees(c,gross,false).Total<=cash+1e-8{lo=mid}else{hi=mid-1}}
 return lo*100
}
func markEquity(cash float64,positions map[string]*backtestPosition,prices map[string]float64)float64{
 v:=cash;for code,p:=range positions{price:=prices[code];if !positiveFinite(price){price=p.entryPrice};v+=float64(p.shares)*price};return v
}
func simulateStrategyBacktest(c BacktestConfig,inputs []BacktestStockInput,calendar MarketCalendar)(*BacktestResult,error){return simulateStrategyBacktestFor(c,inputs,calendar,"combined")}
func simulateStrategyBacktestFor(c BacktestConfig,inputs []BacktestStockInput,calendar MarketCalendar,signalKey string)(*BacktestResult,error){
 result:=&BacktestResult{Status:"done",CreatedAt:shanghaiNow(),Config:c,DataSources:map[string]string{},EquityCurve:[]BacktestEquityPoint{},Trades:[]BacktestTrade{},Orders:[]BacktestOrder{},OpenPositions:[]BacktestOpenPosition{},Limitations:[]string{
  "策略信号在每个历史收盘后，仅使用截至当日的前复权日线重新计算；下一根有效日线开盘才允许执行，避免未来函数",
  "前复权价格用于资金曲线和费用名义金额，原始未复权OHLC仅用于涨跌停锁板检查；这是连续价格基准下的模拟资金，不是历史券商对账单",
  "涨跌停按代码板块和当前股票名称中的ST标识估算；无法还原历史ST变更、IPO前五日、停复牌公告及所有特殊交易状态",
  "佣金按用户设置的综合佣金率及最低佣金模拟，默认不另行叠加经手费和证管费，避免与包含规费的券商佣金重复计费；过户费、卖出印花税单列",
  "未模拟分红现金到账、送转股数量变化、配股、退市强制处置、集合竞价队列和盘口深度；成交量只用于排除无成交日，不代表订单可全部成交",
  "策略为当前strategy-rules-v1确定性规则的历史逐日重算，不是AI Agent历史预测；未使用当前AI报告或未来财务/新闻信息",
  "Sharpe 使用日收益率样本标准差、252交易日年化，风险无风险利率按0处理；等权基准为所选自选股区间首日开盘买入持有至末日收盘的等权平均，不是市场指数且不扣基准费用",
  "回测结束时未平仓持仓按最后有效收盘价盯市，不强制平仓；胜率与Profit Factor仅基于已平仓交易",
  "Chandelier ATR追踪防线破位作为日线策略信号在下一有效日线开盘执行；静态ATR止损/2R止盈未作为盘中委托模拟，日线OHLC无法还原盘中触发顺序与真实成交价",
  "本回测是确定性规则组合的资金曲线撮合模拟；上游BacktestEngine主要评估历史AI报告建议与后续行情，不是同一种策略撮合模型，两者收益和胜率不可直接横向比较",
 }}
 if len(inputs)==0{return nil,errors.New("没有可回测的股票行情")}
 for _,in:=range inputs{if e:=validateBacktestMarketData(in.Data);e!=nil{return nil,fmt.Errorf("%s：%w",in.Stock.Code,e)};if signalKey=="combined"&&len(in.Signals)!=len(in.Data.Adjusted){return nil,errors.New("综合策略信号与日线长度不一致")};if signalKey!="combined"&&(in.StrategySignals==nil||len(in.StrategySignals[signalKey])!=len(in.Data.Adjusted)){return nil,errors.New("单策略信号与日线长度不一致")};result.DataSources[in.Stock.Code]=in.Data.Source}
 startIdx:=map[string]int{};endIdx:=map[string]int{}
 for _,in:=range inputs{
  i:=sort.Search(len(in.Data.Adjusted),func(i int)bool{return in.Data.Adjusted[i].Date>=c.StartDate})
  if i<65||i>=len(in.Data.Adjusted){return nil,fmt.Errorf("%s：起始日期前不足65根预热日线",in.Stock.Code)}
  j:=sort.Search(len(in.Data.Adjusted),func(i int)bool{return in.Data.Adjusted[i].Date>c.EndDate})-1
  if j<i||in.Data.Adjusted[j].Date<c.EndDate&&in.Data.Adjusted[len(in.Data.Adjusted)-1].Date<c.EndDate{return nil,fmt.Errorf("%s：行情未覆盖回测结束日期",in.Stock.Code)}
  startIdx[in.Stock.Code]=i;endIdx[in.Stock.Code]=j
 }
 datesMap:=map[string]bool{}
 for _,in:=range inputs{for i:=startIdx[in.Stock.Code];i<=endIdx[in.Stock.Code];i++{d:=in.Data.Raw[i].Date;if d>=c.StartDate&&d<=c.EndDate&&calendar.isTradingDay(mustDay(d)){datesMap[d]=true}}}
 dates:=make([]string,0,len(datesMap));for d:=range datesMap{dates=append(dates,d)};sort.Strings(dates)
 if len(dates)<2{return nil,errors.New("回测区间内有效交易日不足")}
 indexes:=make(map[string]map[string]int,len(inputs))
 for _,in:=range inputs{m:=map[string]int{};for i,b:=range in.Data.Raw{m[b.Date]=i};indexes[in.Stock.Code]=m}
 positions:=map[string]*backtestPosition{};lastPrices:=map[string]float64{};cash:=c.InitialCapital;peak:=c.InitialCapital;totalFees:=0.0;signalsCount:=0;skipUp,skipDown,skipSuspended:=0,0,0;orders:=[]BacktestOrder{};trades:=[]BacktestTrade{};curve:=[]BacktestEquityPoint{};dailyReturns:=[]float64{};prevEquity:=c.InitialCapital
 stocks:=map[string]Stock{};for _,in:=range inputs{stocks[in.Stock.Code]=in.Stock}
 for _,day:=range dates{
  soldToday:=map[string]bool{}
  // Update close marks only after the open orders for this session are processed.
  dayBars:=map[string]int{}
  for _,in:=range inputs{if idx,ok:=indexes[in.Stock.Code][day];ok{dayBars[in.Stock.Code]=idx;if in.Data.Adjusted[idx].Volume>0{lastPrices[in.Stock.Code]=in.Data.Adjusted[idx].Open}}}
  codes:=make([]string,0,len(dayBars));for code:=range dayBars{codes=append(codes,code)};sort.Strings(codes)
  // Sell queued positions first, then allocate freed cash to new buys.
  for _,code:=range codes{
   idx:=dayBars[code];in:=findBacktestInput(inputs,code);if in==nil||idx==0{continue};bar:=in.Data.Adjusted[idx];raw:=in.Data.Raw[idx];signalDate:=in.Data.Adjusted[idx-1].Date
   pos:=positions[code];if pos==nil{continue}
   if backtestSignal(in,idx-1,signalKey)=="sell"&&!pos.exitPending{pos.exitPending=true;pos.exitSignalDate=signalDate;pos.exitReason="策略转为空头/观望"}
   if !pos.exitPending||day<=pos.entryDate{continue}
   if raw.Volume<=0||bar.Volume<=0{skipSuspended++;continue}
   if priceLimitLocked(in.Stock,in.Data.Raw,idx,"sell",day){skipDown++;continue}
   reference:=bar.Open;fill:=math.Max(bar.Low,reference*(1-c.SlippageRate));if fill<bar.Low{fill=bar.Low}
   gross:=money2(float64(pos.shares)*fill);fee:=backtestFees(c,gross,true);slip:=money2(float64(pos.shares)*math.Abs(reference-fill))
   cash=money2(cash+gross-fee.Total);totalFees=money2(totalFees+fee.Total)
   pnl:=money2(gross-fee.Total-pos.entryCost);ret:=0.0;if pos.entryCost>0{ret=100*pnl/pos.entryCost}
   holding:=0;for _,b:=range in.Data.Raw{if b.Date>pos.entryDate&&b.Date<=day&&b.Volume>0{holding++}}
   trades=append(trades,BacktestTrade{Code:code,Name:pos.name,EntryDate:pos.entryDate,ExitDate:day,Shares:pos.shares,EntryPrice:pos.entryPrice,ExitPrice:fill,EntryFees:pos.entryFees,ExitFees:fee.Total,SlippageCost:money2(pos.entrySlip+slip),PnL:pnl,ReturnPct:ret,HoldingBars:holding,ExitReason:pos.exitReason})
   orders=append(orders,BacktestOrder{Code:code,Name:pos.name,Side:"sell",SignalDate:pos.exitSignalDate,Date:day,Shares:pos.shares,ReferencePrice:reference,Price:fill,Gross:gross,Commission:fee.Commission,StampDuty:fee.Stamp,TransferFee:fee.Transfer,SlippageCost:slip,TotalFees:fee.Total,Reason:pos.exitReason})
   delete(positions,code);soldToday[code]=true
  }
  for _,code:=range codes{
   idx:=dayBars[code];in:=findBacktestInput(inputs,code);if in==nil||idx==0{continue};signal:=backtestSignal(in,idx-1,signalKey);if signal=="buy"||signal=="sell"{signalsCount++};if positions[code]!=nil||soldToday[code]||signal!="buy"{continue}
   bar:=in.Data.Adjusted[idx];raw:=in.Data.Raw[idx]
   if raw.Volume<=0||bar.Volume<=0{skipSuspended++;continue}
   if priceLimitLocked(in.Stock,in.Data.Raw,idx,"buy",day){skipUp++;continue}
   if len(positions)>=c.MaxPositions{continue}
   reference:=bar.Open;fill:=math.Min(bar.High,reference*(1+c.SlippageRate));if fill>bar.High{fill=bar.High}
   equityOpen:=markEquity(cash,positions,lastPrices);target:=equityOpen*c.PositionPct/100
   shares:=maxAffordableShares(c,in.Stock,cash,target,fill);if shares<100{continue}
   gross:=money2(float64(shares)*fill);fee:=backtestFees(c,gross,false);slip:=money2(float64(shares)*math.Abs(fill-reference))
   if gross+fee.Total>cash+1e-8{continue}
   cash=money2(cash-gross-fee.Total);totalFees=money2(totalFees+fee.Total)
   pos:=&backtestPosition{code:code,name:in.Stock.Name,entryDate:day,shares:shares,entryPrice:fill,entryCost:money2(gross+fee.Total),entryFees:fee.Total,entrySlip:slip}
   positions[code]=pos
   orders=append(orders,BacktestOrder{Code:code,Name:in.Stock.Name,Side:"buy",SignalDate:in.Data.Adjusted[idx-1].Date,Date:day,Shares:shares,ReferencePrice:reference,Price:fill,Gross:gross,Commission:fee.Commission,TransferFee:fee.Transfer,SlippageCost:slip,TotalFees:fee.Total,Reason:"前一交易日收盘后产生偏多策略信号"})
  }
  // Mark to the adjusted close, which uses the same continuous basis as signals.
  for _,in:=range inputs{if idx,ok:=dayBars[in.Stock.Code];ok&&positiveFinite(in.Data.Adjusted[idx].Close){lastPrices[in.Stock.Code]=in.Data.Adjusted[idx].Close}}
  equity:=markEquity(cash,positions,lastPrices);if !positiveFinite(equity){return nil,errors.New("回测资金曲线出现无效数值")}
  if equity>peak{peak=equity};dd:=0.0;if peak>0{dd=(equity/peak-1)*100}
  curve=append(curve,BacktestEquityPoint{Date:day,Equity:money2(equity),Cash:money2(cash),DrawdownPct:dd,Positions:len(positions)})
  if prevEquity>0{dailyReturns=append(dailyReturns,equity/prevEquity-1)};prevEquity=equity
 }
 open:=[]BacktestOpenPosition{};for code,pos:=range positions{mark:=lastPrices[code];if !positiveFinite(mark){mark=pos.entryPrice};mv:=money2(float64(pos.shares)*mark);open=append(open,BacktestOpenPosition{Code:code,Name:pos.name,EntryDate:pos.entryDate,Shares:pos.shares,EntryPrice:pos.entryPrice,MarkPrice:mark,MarketValue:mv,UnrealizedPnL:money2(mv-pos.entryCost)})}
 sort.Slice(open,func(i,j int)bool{return open[i].Code<open[j].Code})
 final:=curve[len(curve)-1].Equity;totalReturn:=(final/c.InitialCapital-1)*100;maxDD:=0.0;for _,p:=range curve{if p.DrawdownPct<maxDD{maxDD=p.DrawdownPct}}
 days:=0.0;if len(curve)>1{a,_:=time.Parse("2006-01-02",curve[0].Date);b,_:=time.Parse("2006-01-02",curve[len(curve)-1].Date);days=b.Sub(a).Hours()/24}
 annual:=0.0;if days>0&&final>0{annual=(math.Pow(final/c.InitialCapital,365/days)-1)*100}
 mean,variance:=0.0,0.0;for _,v:=range dailyReturns{mean+=v};if len(dailyReturns)>0{mean/=float64(len(dailyReturns));for _,v:=range dailyReturns{variance+=(v-mean)*(v-mean)};if len(dailyReturns)>1{variance/=float64(len(dailyReturns)-1)}}
 sharpe:=0.0;if variance>1e-18{sharpe=mean/math.Sqrt(variance)*math.Sqrt(252)}
 wins,losses,grossWin,grossLoss:=0,0,0.0,0.0;for _,tr:=range trades{if tr.PnL>0{wins++;grossWin+=tr.PnL}else if tr.PnL<0{losses++;grossLoss+=-tr.PnL}}
 winRate:=0.0;if len(trades)>0{winRate=100*float64(wins)/float64(len(trades))}
 var pf *float64;if grossLoss>0{pf=numptr(grossWin/grossLoss)}
 benchmark:=0.0;benchmarkN:=0
 for _,in:=range inputs{i:=sort.Search(len(in.Data.Adjusted),func(i int)bool{return in.Data.Adjusted[i].Date>=c.StartDate});j:=sort.Search(len(in.Data.Adjusted),func(i int)bool{return in.Data.Adjusted[i].Date>c.EndDate})-1;if i>=0&&j>=i&&positiveFinite(in.Data.Adjusted[i].Open){benchmark+=100*(in.Data.Adjusted[j].Close/in.Data.Adjusted[i].Open-1);benchmarkN++}}
 var benchmarkPtr *float64;if benchmarkN>0{benchmarkPtr=numptr(benchmark/float64(benchmarkN))}
 result.Metrics=BacktestMetrics{InitialEquity:c.InitialCapital,FinalEquity:money2(final),TotalReturnPct:totalReturn,AnnualizedReturnPct:annual,MaxDrawdownPct:maxDD,Sharpe:sharpe,WinRatePct:winRate,ProfitFactor:pf,ClosedTrades:len(trades),OpenPositions:len(open),TotalFees:totalFees,Signals:signalsCount,SkippedLimitUp:skipUp,SkippedLimitDown:skipDown,SkippedSuspended:skipSuspended,BenchmarkReturnPct:benchmarkPtr}
 result.EquityCurve=curve;result.Trades=trades;result.Orders=orders;result.OpenPositions=open
 return result,nil
}
func findBacktestInput(inputs []BacktestStockInput,code string)*BacktestStockInput{for i:=range inputs{if inputs[i].Stock.Code==code{return &inputs[i]}};return nil}
func mustDay(s string)time.Time{d,_:=time.Parse("2006-01-02",s);return d}

func runStrategyBacktest(ctx context.Context,c BacktestConfig,stocks []Stock,calendar MarketCalendar)(*BacktestResult,error){
 inputs:=make([]BacktestStockInput,len(stocks));jobs:=make(chan int,len(stocks));for i:=range stocks{jobs<-i};close(jobs)
 var mu sync.Mutex;var wg sync.WaitGroup;var firstErr error
 for range min(3,len(stocks)){wg.Add(1);go func(){defer wg.Done();for i:=range jobs{if ctx.Err()!=nil{return};data,e:=fetchBacktestMarketData(ctx,stocks[i].Code);if e==nil{start:=sort.Search(len(data.Adjusted),func(j int)bool{return data.Adjusted[j].Date>=c.StartDate});if start<65||start>=len(data.Adjusted){e=errors.New("起始日期前不足65根预热日线")}else if data.Adjusted[len(data.Adjusted)-1].Date<c.EndDate{e=errors.New("行情未覆盖结束日期")}}
   if e==nil{strategySignals:=buildBacktestStrategySignals(stocks[i],data,c.EndDate,calendar);inputs[i]=BacktestStockInput{Stock:stocks[i],Data:data,Signals:strategySignals["combined"],StrategySignals:strategySignals}}
   mu.Lock();if e!=nil&&firstErr==nil{firstErr=fmt.Errorf("%s：%w",stocks[i].Code,e)};mu.Unlock()
  } }()}
 wg.Wait();if firstErr!=nil{return nil,firstErr};if e:=ctx.Err();e!=nil{return nil,e}
 result,e:=simulateStrategyBacktest(c,inputs,calendar);if e!=nil{return nil,e}
 result.StrategyComparisons=append(result.StrategyComparisons,BacktestStrategyComparison{ID:"combined",Name:"五策略综合信号",Metrics:result.Metrics})
 for _,def:=range strategyDefinitions{
  individual,err:=simulateStrategyBacktestFor(c,inputs,calendar,def.ID);if err!=nil{return nil,fmt.Errorf("%s回测失败：%w",def.Name,err)}
  result.StrategyComparisons=append(result.StrategyComparisons,BacktestStrategyComparison{ID:def.ID,Name:def.Name,Metrics:individual.Metrics})
 }
 return result,nil
}
func(a *App)backtestResult()(*BacktestResult,error){
 var b []byte;e:=a.db.QueryRow("SELECT value FROM settings WHERE key='backtest_result'").Scan(&b)
 if errors.Is(e,sql.ErrNoRows){return nil,nil};if e!=nil{return nil,e}
 var v BacktestResult;if e=json.Unmarshal(b,&v);e!=nil{return nil,e};return &v,nil
}
func(a *App)startBacktest(c BacktestConfig,stocks []Stock)bool{
 if !a.backtestMu.TryLock(){return false}
 go func(){
  defer a.backtestMu.Unlock()
  ctx,cancel:=context.WithTimeout(context.Background(),7*time.Minute);defer cancel()
  result,e:=runStrategyBacktest(ctx,c,stocks,a.calendar)
  if e!=nil{result=&BacktestResult{Status:"failed",Error:e.Error(),CreatedAt:shanghaiNow(),Config:c,Limitations:[]string{ "本次回测未产生可用结果；请修正行情或参数后重试"}}}
  b,err:=json.Marshal(result);if err==nil{_,err=a.db.Exec("INSERT INTO settings(key,value) VALUES('backtest_result',?) ON CONFLICT(key) DO UPDATE SET value=excluded.value",b)}
  if err!=nil{log.Print("backtest save: ",err)}
 }()
 return true
}
func(a *App)backtestAPI(w http.ResponseWriter,r *http.Request){
 switch{
 case r.Method=="GET"&&r.URL.Path=="/api/backtest":
  result,e:=a.backtestResult();if e!=nil{fail(w,500,"回测结果读取失败");return}
  busy:=!a.backtestMu.TryLock();if !busy{a.backtestMu.Unlock()}
  write(w,200,map[string]any{"busy":busy,"result":result})
 case r.Method=="POST"&&r.URL.Path=="/api/backtest/run":
  var c BacktestConfig;d:=json.NewDecoder(http.MaxBytesReader(w,r.Body,16<<10));d.DisallowUnknownFields()
  var extra any;if d.Decode(&c)!=nil{fail(w,400,"回测参数格式无效");return};if err:=d.Decode(&extra);err!=io.EOF{fail(w,400,"回测参数格式无效");return}
  cutoff:=expectedCompletedDay(shanghaiNow(),a.calendar)
  if e:=validateBacktestConfig(&c,a.calendar,cutoff);e!=nil{fail(w,400,e.Error());return}
  a.mu.Lock();stocks:=make([]Stock,0,len(c.Codes));for _,code:=range c.Codes{found:=false;for _,s:=range a.state.Stocks{if s.Code==code{stocks=append(stocks,s);found=true;break}};if !found{a.mu.Unlock();fail(w,400,"回测只能选择已添加的自选股");return}};a.mu.Unlock()
  if !a.startBacktest(c,stocks){fail(w,409,"已有回测正在运行");return}
  write(w,202,map[string]bool{"accepted":true})
 default:fail(w,404,"接口不存在")
 }
}
