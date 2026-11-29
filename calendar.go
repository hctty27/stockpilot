package main

import (
 "fmt"
 "strings"
 "time"
)

type closedRange struct{start,end string}

// SSE annual market closure notice, published 2025-12-22.
// https://www.sse.com.cn/disclosure/dealinstruc/closed/c/c_20251222_10802510.shtml
// Weekend make-up working days are still exchange holidays.
var officialClosures=map[int][]closedRange{
 2026:{
  {"2026-01-01","2026-01-03"},
  {"2026-02-15","2026-02-23"},
  {"2026-04-04","2026-04-06"},
  {"2026-05-01","2026-05-05"},
  {"2026-06-19","2026-06-21"},
  {"2026-09-25","2026-09-27"},
  {"2026-10-01","2026-10-07"},
 },
}
type MarketCalendar struct {
 extra map[string]bool
}
func newMarketCalendar(raw string)(MarketCalendar,error){
 c:=MarketCalendar{extra:map[string]bool{}}
 for _,part:=range strings.Split(raw,","){
  day:=strings.TrimSpace(part)
  if day==""{continue}
  if parsed,e:=time.Parse("2006-01-02",day);e!=nil||parsed.Format("2006-01-02")!=day{return c,fmt.Errorf("invalid MARKET_CLOSED_DATES entry %q (expected YYYY-MM-DD)",day)}
  c.extra[day]=true
 }
 return c,nil
}
func(c MarketCalendar) isTradingDay(now time.Time)bool{
 if now.Weekday()==time.Saturday||now.Weekday()==time.Sunday{return false}
 day:=now.Format("2006-01-02")
 if c.extra[day]{return false}
 for _,p:=range officialClosures[now.Year()]{if day>=p.start&&day<=p.end{return false}}
 return true
}
func(c MarketCalendar) verified(year int)bool{
 _,ok:=officialClosures[year]
 return ok
}
func(c MarketCalendar) status(now time.Time)map[string]any{
 return map[string]any{"calendar_year":now.Year(),"calendar_verified":c.verified(now.Year()),"trading_day":c.isTradingDay(now),"extra_closed_days":len(c.extra)}
}
func shanghaiNow()time.Time{
 loc,e:=time.LoadLocation("Asia/Shanghai")
 if e!=nil{loc=time.FixedZone("CST",8*60*60)}
 return time.Now().In(loc)
}
