package main
import("testing";"time")
func TestMonitorSession(t *testing.T){
 loc:=time.FixedZone("CST",8*3600)
 for _,v:=range []struct{h,m int;want bool}{{9,29,false},{9,30,true},{11,29,true},{11,30,false},{12,59,false},{13,0,true},{14,59,true},{15,0,false}}{
  now:=time.Date(2026,11,27,v.h,v.m,0,0,loc);if tradingSession(now)!=v.want{t.Fatalf("unexpected %s",now)}
 }
}
func TestAlertFreshness(t *testing.T){
 now:=time.Date(2026,11,27,10,0,0,0,time.FixedZone("CST",8*3600));price,change:=12.,5.
 q:=&MarketQuote{Price:&price,Change:&change,AsOf:now.Add(-time.Minute).Format(time.RFC3339)}
 if alertDirection(q,5,now)!="up"{t.Fatal("valid alert rejected")}
 change=-5;if alertDirection(q,5,now)!="down"{t.Fatal("negative alert rejected")}
 q.AsOf=now.Add(-11*time.Minute).Format(time.RFC3339);if alertDirection(q,5,now)!=""{t.Fatal("stale alert accepted")}
 q.AsOf="";if alertDirection(q,5,now)!=""{t.Fatal("missing date accepted")}
}
func TestMonitorConfig(t *testing.T){
 c:=defaultMonitorConfig();if !c.valid(){t.Fatal("default invalid")}
 c.ReviewTime="15:00";if c.valid(){t.Fatal("before close accepted")}
 c.ReviewTime="15:30";c.Threshold=0;if c.valid(){t.Fatal("invalid threshold accepted")}
}
func TestCloseQuote(t *testing.T){
 loc:=time.FixedZone("CST",8*3600);p,c:=12.,1.
 q:=MarketQuote{Price:&p,Change:&c,AsOf:"2026-11-27T15:00:00+08:00"}
 if !closeQuote(q,"2026-11-27",loc)||closeQuote(q,"2026-11-30",loc){t.Fatal("incorrect date")}
}
