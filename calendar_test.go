package main

import (
 "testing"
 "time"
)
func TestMarketCalendar(t *testing.T){
 c,e:=newMarketCalendar("2027-01-04, 2026-11-30");if e!=nil{t.Fatal(e)}
 for _,tc:=range []struct{date string;open bool}{
  {"2026-01-02",false},{"2026-01-05",true},{"2026-02-14",false},
  {"2026-02-16",false},{"2026-02-23",false},{"2026-02-24",true},
  {"2026-04-06",false},{"2026-05-04",false},{"2026-06-19",false},
  {"2026-09-25",false},{"2026-10-07",false},{"2026-10-08",true},
  {"2026-11-29",false},{"2026-11-30",false},{"2026-12-01",true},
  {"2027-01-04",false},{"2027-01-05",true},
 }{
  d,e:=time.Parse("2006-01-02",tc.date);if e!=nil{t.Fatal(e)}
  if got:=c.isTradingDay(d);got!=tc.open{t.Errorf("%s: got %v want %v",tc.date,got,tc.open)}
 }
 if !c.verified(2026)||c.verified(2027){t.Fatal("calendar verification status")}
 if _,e:=newMarketCalendar("2027-02-30");e==nil{t.Fatal("invalid date accepted")}
}
