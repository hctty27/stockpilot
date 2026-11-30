package main
import("context";"math";"testing";"time")
func TestCompletedSessionDate(t *testing.T){
 loc:=shanghaiNow().Location();cal,_:=newMarketCalendar("")
 for _,v:=range []struct{at,want string}{{"2026-11-30 08:00","2026-11-27"},{"2026-11-30 15:30","2026-11-30"},{"2026-10-08 08:00","2026-09-30"}}{
  now,_:=time.ParseInLocation("2006-01-02 15:04",v.at,loc)
  if got:=expectedCompletedDay(now,cal);got!=v.want{t.Fatalf("%s %s",got,v.want)}
 }
}
func TestStaleDailyTriesNext(t *testing.T){
 now:=time.Date(2026,11,30,16,0,0,0,shanghaiNow().Location())
 fixture:=func(end time.Time)[]Bar{b:=make([]Bar,40);for i:=range b{b[i]=Bar{Date:end.AddDate(0,0,i-39).Format("2006-01-02"),Open:10,Close:10,High:11,Low:9,Volume:10}};return b}
 stale,fresh:=fixture(now.AddDate(0,0,-3)),fixture(now)
 p:=[]marketProvider{{"stale-test",func(context.Context,string)([]Bar,error){return stale,nil}},{"fresh-test",func(context.Context,string)([]Bar,error){return fresh,nil}}}
 c:=&dailyCircuitSet{states:map[string]dailyCircuit{}}
 b,source,e:=resilientDaily(context.Background(),"600105",p,c,func()time.Time{return now})
 if e!=nil||source!="fresh-test"||b[39].Date!="2026-11-30"{t.Fatal(source,e)}
 b,source,e=resilientDaily(context.Background(),"600105",p[:1],c,func()time.Time{return now})
 if e!=nil||source!="stale-test"||dailyDataWarning(b,now,MarketCalendar{})==""{t.Fatal("old historical fallback")}
}
func TestStaleCompleteSnapshotFallback(t *testing.T){
 loc:=shanghaiNow().Location();now:=time.Date(2026,11,30,10,0,0,0,loc)
 fixture:=func(at time.Time)quoteFetcher{return func(context.Context,string)(*MarketQuote,[]MarketQuote,error){q:=MarketQuote{Code:"600105",Price:numptr(10),Change:numptr(1),AsOf:at.Format(time.RFC3339)};rows:=[]MarketQuote{};for _,code:=range []string{"000001","399001","399006"}{v:=q;v.Code=code;rows=append(rows,v)};return &q,rows,nil}}
 q,idx,e:=freshQuoteFallback(context.Background(),"600105",now,[]quoteFetcher{fixture(now.Add(-24*time.Hour)),fixture(now.Add(-time.Minute))})
 if e!=nil||q==nil||!quoteFresh(q,now)||len(idx)!=3{t.Fatalf("%+v %+v %v",q,idx,e)}
}
func TestChipFlatReplacementExact(t *testing.T){
 d:=chipFixture();last:=d[len(d)-1].date
 d[len(d)-1]=chipDay{last,11.37,11.37,11.37,100}
 c,e:=estimateChips(d);if e!=nil||math.Abs(c.AverageCost-11.37)>1e-10||c.ProfitPct!=0{t.Fatalf("%+v %v",c,e)}
}

func TestTechnicalIndicatorsMatchUpstreamGoldenSample(t *testing.T) {
	bars := make([]Bar, 80)
	start := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	for i := range bars {
		close := 100 + float64(i)*0.17 + math.Sin(float64(i)*0.73)*2.1 + math.Cos(float64(i)*0.19)*0.8
		bars[i] = Bar{
			Date: start.AddDate(0, 0, i).Format("2006-01-02"),
			Open: close, High: close, Low: close, Close: close, Volume: 1_000_000,
		}
	}

	got := calc(bars)
	checks := []struct {
		name string
		got float64
		want float64
	}{
		{"price", got.Price, 114.70850599804753},
		{"change", got.Change, 1.0147559284276575},
		{"ma5", got.MA5, 112.34667293074524},
		{"ma10", got.MA10, 112.89027802322053},
		{"ma20", got.MA20, 112.24858450048353},
		{"wilder_rsi14", got.RSI, 63.13808049126595},
		{"macd_dif", got.DIF, 1.1153434229757124},
		{"macd_dea", got.DEA, 1.1540359520122965},
		{"macd_histogram", got.MACD, -0.07738505807316809},
	}
	for _, check := range checks {
		if math.Abs(check.got-check.want) > 1e-9 {
			t.Errorf("%s mismatch: got %.14f want %.14f", check.name, check.got, check.want)
		}
	}
}
