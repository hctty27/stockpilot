package main
import("testing";"time";"encoding/json";"math")
func TestStrategySynthesis(t *testing.T){
 cases:=[]struct{votes []string;status,signal string;valid int}{
 {[]string{"buy","buy","hold","unavailable"},"ready","buy",3},
 {[]string{"buy","buy","sell","hold"},"conflict","hold",4},
 {[]string{"buy","buy","unavailable","unavailable"},"insufficient","",2},
 {[]string{"hold","hold","buy","unavailable"},"ready","hold",3},
 {[]string{"sell","sell","hold","unavailable"},"ready","sell",3},
 {[]string{"buy","buy","hold","hold"},"ready","hold",4},
 {[]string{"buy","buy","unknown","unavailable"},"insufficient","",2},
 }
 for _,tc:=range cases{s:=&StrategySnapshot{};for i,v:=range tc.votes{s.Opinions=append(s.Opinions,strategyOpinion(i,v,"test"))};synthesizeStrategies(s);if s.Status!=tc.status||s.FinalSignal!=tc.signal||s.ValidCount!=tc.valid{t.Fatalf("%v: %+v",tc.votes,s)}}
 s:=&StrategySnapshot{Opinions:[]StrategyOpinion{strategyOpinion(0,"buy",""),strategyOpinion(0,"buy",""),strategyOpinion(1,"buy","")}};synthesizeStrategies(s);if s.FinalSignal!=""{t.Fatal("duplicate opinions accepted")}
}
func strategyFixture()(Report,*DecisionDashboard,time.Time,MarketCalendar){
 loc:=shanghaiNow().Location();now:=time.Date(2026,11,30,16,0,0,0,loc);cal,_:=newMarketCalendar("")
 bars:=make([]Bar,0,65)
 for day:=now;len(bars)<65;day=day.AddDate(0,0,-1){if cal.isTradingDay(day){bars=append(bars,Bar{Date:day.Format("2006-01-02"),Open:100,Close:100,High:101,Low:99,Volume:1000})}}
 for i,j:=0,len(bars)-1;i<j;i,j=i+1,j-1{bars[i],bars[j]=bars[j],bars[i]}
 for i:=range bars{v:=100+float64(i)*.15;bars[i].Open=v;bars[i].Close=v;bars[i].High=v+.5;bars[i].Low=v-.5}
 r:=Report{Stock:Stock{Code:"600000"},Source:"test",Bars:bars,Indicators:calc(bars)}
 d:=buildDecision(r)
 return r,d,now,cal
}
func TestStrategyFreshnessAndMissing(t *testing.T){
 r,d,now,cal:=strategyFixture()
 s:=buildStrategySnapshot(r,d,now,cal);if s.Status=="blocked"||len(s.Opinions)!=5{t.Fatalf("valid fixture blocked: %+v",s)}
 for _,at:=range []time.Time{now.AddDate(0,0,1),now.Add(-2*time.Hour),now.AddDate(1,0,0)}{
  v:=buildStrategySnapshot(r,d,at,cal);if v.Status!="blocked"||v.FinalSignal!=""||v.ValidCount!=0{t.Fatalf("stale/incomplete calendar accepted: %+v",v)}
 }
 r.Bars[len(r.Bars)-1].Volume=0
 v:=buildStrategySnapshot(r,d,now,cal);if v.Status!="blocked"||v.FinalSignal!=""{t.Fatalf("no-trade accepted: %+v",v)}
}
func TestStrategyRiskGateAndSerialization(t *testing.T){
 r,d,now,cal:=strategyFixture()
 q:=d.QuantFactors;tctx:=d.Technical
 q.DonchianSignal="breakout_20_high";q.ADX14=numptr(26);q.ADXDirection="bullish";q.OBVTrend="rising";q.BollSqueezeBreakout=true;q.BollPctB=1;q.VWAP20=numptr(r.Bars[len(r.Bars)-1].Close-1);q.KDJJ=50;q.VCPContractionRatio=numptr(.5);q.BollSqueezePrior=true;q.DistFromHigh60Pct=numptr(-2);q.ROC60Pct=numptr(10);q.ATRTrailingStopBreached=false;q.ATRTrailingStopLong=numptr(90);q.ATRPercent=2
 tctx.DailyVolumeRatio=numptr(2);flag:=false;tctx.ChaseRisk=&flag
 s:=buildStrategySnapshot(r,d,now,cal);if s.FinalSignal!="buy"{t.Fatalf("expected multi-strategy observation: %+v",s)}
 flag=true;s=buildStrategySnapshot(r,d,now,cal);if s.Status!="blocked"||s.FinalSignal!=""{t.Fatalf("chase risk did not block bullish synthesis: %+v",s)}
 flag=false;q.ATRPercent=5;s=buildStrategySnapshot(r,d,now,cal);if s.Status!="blocked"{t.Fatalf("high volatility accepted: %+v",s)}
 q.ATRPercent=2;q.ADX14=numptr(math.NaN());s=buildStrategySnapshot(r,d,now,cal);if _,err:=json.Marshal(s);err!=nil{t.Fatal(err)}
}
