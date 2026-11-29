package main

import (
 "encoding/json"
 "errors"
 "math"
 "math/big"
 "net/http"
 "regexp"
 "strings"
 "time"
)

const maxLedgerTrades=500
type Trade struct{
 ID string `json:"id"`
 Day string `json:"day"`
 Side string `json:"side"`
 Shares int64 `json:"shares"`
 PriceFen int64 `json:"price_fen"`
 FeeFen int64 `json:"fee_fen"`
}
type TradeLedger struct{
 OpeningShares int64 `json:"opening_shares"`
 OpeningCostFen int64 `json:"opening_cost_fen"`
 IncludeInAI bool `json:"include_in_ai"`
 Trades []Trade `json:"trades"`
}
type LedgerBalance struct{
 Shares int64 `json:"shares"`
 CostFen int64 `json:"cost_fen"`
 RealizedFen int64 `json:"realized_fen"`
 FeesFen int64 `json:"fees_fen"`
}
var tradeID=regexp.MustCompile("^[a-zA-Z0-9_-]{16,64}$")
func validTrade(t Trade)bool{
 day,e:=time.Parse("2006-01-02",t.Day)
 return e==nil&&day.Format("2006-01-02")==t.Day&&t.Day<=shanghaiNow().Format("2006-01-02")&&tradeID.MatchString(t.ID)&&(t.Side=="buy"||t.Side=="sell")&&t.Shares>0&&t.Shares<=1000000000&&t.PriceFen>0&&t.PriceFen<=100000000&&t.FeeFen>=0&&t.FeeFen<=10000000000
}
// Allocate remaining cost to a partial sale, rounded half up to fen.
// big.Int avoids overflowing the intermediate multiplication.
func allocatedCost(cost,shares,sold int64)int64{
 if sold==shares{return cost}
 n:=new(big.Int).Mul(big.NewInt(cost),big.NewInt(sold))
 n.Add(n,big.NewInt(shares/2))
 return n.Quo(n,big.NewInt(shares)).Int64()
}
func replayLedger(l TradeLedger)(LedgerBalance,error){
 const maxCost int64=100000000000000000
 if l.OpeningShares<0||l.OpeningShares>1000000000||l.OpeningCostFen<0||l.OpeningCostFen>maxCost||(l.OpeningShares==0)!=(l.OpeningCostFen==0)||len(l.Trades)>maxLedgerTrades{return LedgerBalance{},errors.New("无效期初持仓或流水数量超限")}
 b:=LedgerBalance{Shares:l.OpeningShares,CostFen:l.OpeningCostFen}
 seen:=map[string]bool{};day:=""
 for _,t:=range l.Trades{
  if !validTrade(t)||seen[t.ID]||t.Day<day{return LedgerBalance{},errors.New("流水格式、日期顺序或重复编号错误")}
  seen[t.ID]=true;day=t.Day;gross:=t.Shares*t.PriceFen
  if t.Side=="buy"{
   if b.Shares+t.Shares>1000000000||b.CostFen+gross+t.FeeFen>maxCost{return LedgerBalance{},errors.New("持仓金额或数量超限")}
   b.Shares+=t.Shares;b.CostFen+=gross+t.FeeFen
  }else{
   if t.Shares>b.Shares{return LedgerBalance{},errors.New("卖出数量超过持仓")}
   if t.FeeFen>gross{return LedgerBalance{},errors.New("卖出费用超过成交金额")}
   removed:=allocatedCost(b.CostFen,b.Shares,t.Shares)
   gain:=gross-t.FeeFen-removed
   if gain>0&&b.RealizedFen>math.MaxInt64-gain||gain<0&&b.RealizedFen<math.MinInt64-gain{return LedgerBalance{},errors.New("累计盈亏超限")}
   b.RealizedFen+=gain;b.Shares-=t.Shares;b.CostFen-=removed
  }
  b.FeesFen+=t.FeeFen
 }
 return b,nil
}
func ledgerPosition(l TradeLedger,b LedgerBalance,now time.Time)(Position,bool){
 if b.Shares==0{return Position{},false}
 p:=Position{Shares:b.Shares,Cost:float64(b.CostFen)/100/float64(b.Shares),IncludeInAI:l.IncludeInAI,UpdatedAt:now}
 return p,p.valid()
}
func validateLedgers(s State)error{
 stocks:=map[string]bool{};for _,stock:=range s.Stocks{stocks[stock.Code]=true}
 for code,l:=range s.Ledgers{
  if !stocks[code]{return errors.New("流水股票不存在")}
  b,e:=replayLedger(l);if e!=nil{return e}
  expected,ok:=ledgerPosition(l,b,time.Time{});p,exists:=s.Positions[code]
  if b.Shares>0&&!ok{return errors.New("流水成本超出持仓支持范围")}
  if ok!=exists||(ok&&(p.Shares!=expected.Shares||math.Abs(p.Cost-expected.Cost)>1e-8||p.IncludeInAI!=expected.IncludeInAI)){return errors.New("流水与持仓不一致")}
 }
 return nil
}
func(a *App)commitLedger(code string,l TradeLedger)error{
 b,e:=replayLedger(l);if e!=nil{return e}
 p,open:=ledgerPosition(l,b,time.Now());if b.Shares>0&&!open{return errors.New("流水成本超出持仓支持范围")}
 old,had:=a.state.Ledgers[code];oldP,hadP:=a.state.Positions[code]
 if a.state.Ledgers==nil{a.state.Ledgers=map[string]TradeLedger{}}
 if a.state.Positions==nil{a.state.Positions=map[string]Position{}}
 a.state.Ledgers[code]=l
 if open{a.state.Positions[code]=p}else{delete(a.state.Positions,code)}
 if e=a.save();e!=nil{
  if had{a.state.Ledgers[code]=old}else{delete(a.state.Ledgers,code)}
  if hadP{a.state.Positions[code]=oldP}else{delete(a.state.Positions,code)}
  return errors.New("流水保存失败")
 }
 return nil
}
type LedgerView struct{
 Stock Stock `json:"stock"`
 Ledger *TradeLedger `json:"ledger,omitempty"`
 Balance *LedgerBalance `json:"balance,omitempty"`
 Manual *Position `json:"manual,omitempty"`
}
func(a *App)ledgerAPI(w http.ResponseWriter,r *http.Request){
 a.mu.Lock();defer a.mu.Unlock()
 if r.URL.Path=="/api/ledger"&&r.Method=="GET"{
  rows:=[]LedgerView{}
  for _,s:=range a.state.Stocks{v:=LedgerView{Stock:s};if l,ok:=a.state.Ledgers[s.Code];ok{b,e:=replayLedger(l);if e!=nil{fail(w,500,"流水读取失败");return};v.Ledger=&l;v.Balance=&b}else if p,ok:=a.state.Positions[s.Code];ok{v.Manual=&p};rows=append(rows,v)}
  write(w,200,rows);return
 }
 code:=strings.TrimPrefix(r.URL.Path,"/api/ledger/")
 if !codeRE.MatchString(code){fail(w,400,"无效股票代码");return}
 found:=false;for _,s:=range a.state.Stocks{if s.Code==code{found=true;break}}
 if !found{fail(w,404,"请先添加自选股");return}
 l,exists:=a.state.Ledgers[code]
 switch r.Method{
 case "PUT":
  var input struct{ConfirmOpening bool `json:"confirm_opening"`;IncludeInAI bool `json:"include_in_ai"`}
  d:=json.NewDecoder(http.MaxBytesReader(w,r.Body,4096));d.DisallowUnknownFields()
  if d.Decode(&input)!=nil{fail(w,400,"配置无效");return}
  if !exists{
   if !input.ConfirmOpening{fail(w,409,"请确认期初持仓");return}
   l=TradeLedger{Trades:[]Trade{}}
   if p,ok:=a.state.Positions[code];ok{l.OpeningShares=p.Shares;l.OpeningCostFen=int64(math.Round(float64(p.Shares)*p.Cost*100))}
  }
  l.IncludeInAI=input.IncludeInAI
 case "POST":
  if !exists{fail(w,409,"请先建立流水账本");return}
  var t Trade;d:=json.NewDecoder(http.MaxBytesReader(w,r.Body,4096));d.DisallowUnknownFields()
  if d.Decode(&t)!=nil||!validTrade(t){fail(w,400,"流水参数无效");return}
  for _,old:=range l.Trades{if old.ID==t.ID{if old==t{write(w,200,map[string]bool{"ok":true});return};fail(w,409,"流水编号冲突");return}}
  l.Trades=append(append([]Trade(nil),l.Trades...),t)
 case "DELETE":
  if !exists||len(l.Trades)==0||r.URL.Query().Get("id")!=l.Trades[len(l.Trades)-1].ID{fail(w,409,"只能撤销最后一条流水");return}
  l.Trades=append([]Trade{},l.Trades[:len(l.Trades)-1]...)
 default:fail(w,405,"不支持的方法");return
 }
 if e:=a.commitLedger(code,l);e!=nil{fail(w,400,e.Error());return}
 write(w,200,map[string]bool{"ok":true})
}
