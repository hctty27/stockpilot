package main
import("context";"encoding/json";"errors";"math";"strings";"testing";"time")

func TestDailyCircuitRecovery(t *testing.T){
 c:=&dailyCircuitSet{states:map[string]dailyCircuit{}};now:=time.Now()
 for i:=0;i<3;i++{if !c.allow("a",now){t.Fatal("early open")};c.finish("a",now,errExternalConnection,false)}
 if c.allow("a",now)||!c.allow("b",now){t.Fatal("circuit isolation")}
 later:=now.Add(time.Minute)
 if !c.allow("a",later)||c.allow("a",later){t.Fatal("half open probe")}
 c.finish("a",later,nil,false)
 if !c.allow("a",later){t.Fatal("recovery")}
 c.finish("a",later,&httpStatusError{code:429},false)
 if c.allow("a",later){t.Fatal("rate limit")}
}
func TestDailyValidationFallback(t *testing.T){
 now:=time.Date(2026,11,30,12,0,0,0,time.UTC)
 b:=make([]Bar,40);for i:=range b{b[i]=Bar{Date:now.AddDate(0,0,i-40).Format("2006-01-02"),Open:10,Close:10,High:11,Low:9,Volume:1}}
 c:=&dailyCircuitSet{states:map[string]dailyCircuit{}}
 got,source,e:=resilientDaily(context.Background(),"600105",[]marketProvider{{"bad-fixture",func(context.Context,string)([]Bar,error){return b[:2],nil}},{"good-fixture",func(context.Context,string)([]Bar,error){return b,nil}}},c,func()time.Time{return now})
 if e!=nil||source!="good-fixture"||len(got)!=40{t.Fatalf("%s %v",source,e)}
 if c.states["bad-fixture"].failures!=0{t.Fatal("invalid symbol opened global circuit")}
 b[39].Date="2099-01-01";if validateDailySeries(b,now)==nil{t.Fatal("future")}
}
func TestTushareFactorJoin(t *testing.T){
 var d,a tushareTable
 json.Unmarshal([]byte(`{"fields":["ts_code","trade_date","open","high","low","close","vol"],"items":[["600105.SH","20261127",20,21,19,20,100],["600105.SH","20261126",40,42,38,40,200]]}`),&d)
 json.Unmarshal([]byte(`{"fields":["ts_code","trade_date","adj_factor"],"items":[["600105.SH","20261127",2],["600105.SH","20261126",1]]}`),&a)
 got,e:=buildTushareBars(d,a,"600105.SH");if e!=nil||len(got)!=2||got[0].Close!=20||got[1].Close!=20||got[0].Volume!=200{t.Fatalf("%+v %v",got,e)}
 a.Items=a.Items[:1];if _,e=buildTushareBars(d,a,"600105.SH");e==nil{t.Fatal("missing factor")}
}
func TestSinaNumericSnapshot(t *testing.T){
 f:=make([]string,32);f[0]="ignored GBK";f[2]="10";f[3]="11";f[9]="1000";f[30]="2026-11-27";f[31]="15:00:00"
 body:="var hq_str_sh600105=\""+strings.Join(f,",")+"\";"
 q,_,e:=parseSinaQuotes(body,"600105",time.Date(2026,11,30,10,0,0,0,time.UTC))
 if e==nil||q==nil||math.Abs(*q.Change-10)>1e-8||*q.Amount!=1000||q.PE!=nil{t.Fatalf("%+v %v",q,e)}
 if newerCompleteQuote(q,&MarketQuote{Price:numptr(12),Change:numptr(1),AsOf:"2020-01-01T15:00:00+08:00"}){t.Fatal("accepted older quote")}
 if !errors.Is(errExternalConnection,errExternalConnection){t.Fatal("error identity")}
}
