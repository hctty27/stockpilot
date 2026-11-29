package main

import (
 "encoding/json"
 "errors"
 "math"
 "net/http"
 "strings"
 "time"
)

type Position struct {
 Shares int64 `json:"shares"`
 Cost float64 `json:"cost_price"`
 IncludeInAI bool `json:"include_in_ai"`
 UpdatedAt time.Time `json:"updated_at"`
}
func(p Position)valid()bool{return p.Shares>0&&p.Shares<=1000000000&&p.Cost>0&&p.Cost<=1000000&&!math.IsNaN(p.Cost)&&!math.IsInf(p.Cost,0)}
type PositionSnapshot struct {
 Position Position `json:"position"`
 CostTotal float64 `json:"cost_total_cny"`
 Price *float64 `json:"price,omitempty"`
 MarketValue *float64 `json:"market_value_cny,omitempty"`
 Profit *float64 `json:"profit_cny,omitempty"`
 ProfitPct *float64 `json:"profit_pct,omitempty"`
 QuoteSource string `json:"quote_source,omitempty"`
 QuoteAsOf string `json:"quote_as_of,omitempty"`
 CollectedAt *time.Time `json:"collected_at,omitempty"`
}
func positionSnapshot(p Position,m *MarketContext)*PositionSnapshot{
 if !p.valid(){return nil}
 v:=&PositionSnapshot{Position:p,CostTotal:float64(p.Shares)*p.Cost}
 // Never compare a cost price to a historical adjusted close.
 if m==nil||m.Quote==nil||!validSignal(m.Quote.Price)||*m.Quote.Price<=0{return v}
 q:=m.Quote;v.Price=q.Price;v.QuoteSource=q.Source
 if v.QuoteSource==""{v.QuoteSource=m.Source}
 v.QuoteAsOf=q.AsOf
 if !m.FetchedAt.IsZero(){t:=m.FetchedAt;v.CollectedAt=&t}
 value:=float64(p.Shares)**q.Price;profit:=value-v.CostTotal;pct:=100*profit/v.CostTotal
 if !validSignal(&value)||!validSignal(&profit)||!validSignal(&pct){return v}
 v.MarketValue=&value;v.Profit=&profit;v.ProfitPct=&pct
 return v
}
type PortfolioRow struct {
 Stock Stock `json:"stock"`
 Snapshot *PositionSnapshot `json:"snapshot"`
 LedgerManaged bool `json:"ledger_managed"`
 Weight *float64 `json:"weight_pct,omitempty"`
}
type PortfolioSummary struct {
 Rows []PortfolioRow `json:"rows"`
 TotalCost float64 `json:"total_cost_cny"`
 QuotedCost float64 `json:"quoted_cost_cny"`
 QuotedValue float64 `json:"quoted_value_cny"`
 QuotedProfit float64 `json:"quoted_profit_cny"`
 QuotedCount int `json:"quoted_count"`
 RealizedFen int64 `json:"realized_fen"`
 LedgerCount int `json:"ledger_count"`
 LargestWeight *float64 `json:"largest_weight_pct,omitempty"`
}
func summarizePortfolio(s State)PortfolioSummary{
 out:=PortfolioSummary{Rows:[]PortfolioRow{}}
 for _,stock:=range s.Stocks{
  l,managed:=s.Ledgers[stock.Code];if managed{if b,e:=replayLedger(l);e==nil{out.LedgerCount++;out.RealizedFen+=b.RealizedFen}}
  p,ok:=s.Positions[stock.Code];if !ok||!p.valid(){continue}
  var market *MarketContext
  for _,r:=range s.Reports{
   if r.Stock.Code==stock.Code&&r.Market!=nil&&r.Market.Quote!=nil&&validSignal(r.Market.Quote.Price)&&*r.Market.Quote.Price>0{if market==nil||r.Market.FetchedAt.After(market.FetchedAt){market=r.Market}}
  }
  v:=positionSnapshot(p,market);out.Rows=append(out.Rows,PortfolioRow{Stock:stock,Snapshot:v,LedgerManaged:managed});out.TotalCost+=v.CostTotal
  if v.MarketValue!=nil{out.QuotedCount++;out.QuotedCost+=v.CostTotal;out.QuotedValue+=*v.MarketValue;out.QuotedProfit+=*v.Profit}
 }
 if len(out.Rows)>0&&out.QuotedCount==len(out.Rows)&&out.QuotedValue>0{largest:=0.;for j:=range out.Rows{weight:=100*(*out.Rows[j].Snapshot.MarketValue)/out.QuotedValue;out.Rows[j].Weight=&weight;if weight>largest{largest=weight}};out.LargestWeight=&largest}
 return out
}
func(a *App)positionAPI(w http.ResponseWriter,r *http.Request){
 code:=strings.TrimPrefix(r.URL.Path,"/api/positions/")
 if !codeRE.MatchString(code){fail(w,400,"无效股票代码");return}
 a.mu.Lock();defer a.mu.Unlock()
 found:=false;for _,s:=range a.state.Stocks{if s.Code==code{found=true;break}}
 if !found{fail(w,404,"请先添加自选股");return}
 if _,ok:=a.state.Ledgers[code];ok{fail(w,409,"该持仓由交易流水管理，请在交易流水页面修改");return}
 old,exists:=a.state.Positions[code]
 switch r.Method{
 case http.MethodPut:
  var p Position
  dec:=json.NewDecoder(http.MaxBytesReader(w,r.Body,4096));dec.DisallowUnknownFields()
  if dec.Decode(&p)!=nil||!p.valid(){fail(w,400,"持股数量须为正整数，成本价须为有效正数");return}
  p.UpdatedAt=time.Now()
  if a.state.Positions==nil{a.state.Positions=map[string]Position{}}
  a.state.Positions[code]=p
 case http.MethodDelete:
  delete(a.state.Positions,code)
 default:fail(w,405,"不支持的请求方法");return
 }
 if e:=a.save();e!=nil{
  if exists{a.state.Positions[code]=old}else{delete(a.state.Positions,code)}
  fail(w,500,"持仓保存失败");return
 }
 write(w,200,map[string]bool{"ok":true})
}
func validatePositions(s State)error{
 seen:=map[string]bool{};for _,v:=range s.Stocks{seen[v.Code]=true}
 for code,p:=range s.Positions{if !seen[code]||!p.valid(){return errors.New("invalid position: "+code)}}
 return nil
}
