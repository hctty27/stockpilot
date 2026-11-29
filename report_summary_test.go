package main

import (
 "encoding/json"
 "net/http"
 "net/http/httptest"
 "strings"
 "testing"
)
func TestReportSummaryAndDetail(t *testing.T){
 a:=testApp(t)
 a.state.Reports=[]Report{{ID:"sample",Stock:Stock{Code:"600105"},Status:"done",Analysis:"unique-full-report",Bars:[]Bar{{Date:"2026-11-27",Close:10}},News:[]News{{Content:"unique-full-news"}}}}
 if e:=a.save();e!=nil{t.Fatal(e)}
 h:=a.auth(http.HandlerFunc(a.api))
 for _,path:=range []string{"/api/state","/api/reports/sample","/api/reports/missing"}{
  r:=httptest.NewRequest("GET",path,nil);attachSession(t,a,r);w:=httptest.NewRecorder();h.ServeHTTP(w,r)
  body:=w.Body.String()
  switch path{
  case "/api/state":
   if w.Code!=200||strings.Contains(body,"unique-full")||strings.Contains(body,`"bars"`)||!strings.Contains(body,"2026-11-27"){t.Fatal(w.Code,body)}
  case "/api/reports/sample":
   var report Report
   if w.Code!=200||json.Unmarshal(w.Body.Bytes(),&report)!=nil||report.Analysis!="unique-full-report"||len(report.Bars)!=1{t.Fatal(w.Code,body)}
  default:if w.Code!=404{t.Fatal(w.Code)}
  }
 }
}
func TestIncrementalSave(t *testing.T){
 a:=testApp(t);a.state.Stocks=[]Stock{{Code:"600105",Name:"old"},{Code:"002185",Name:"other"}}
 a.state.Reports=[]Report{{ID:"r1",Status:"done"},{ID:"r2",Status:"failed"}}
 if e:=a.save();e!=nil{t.Fatal(e)}
 if _,e:=a.db.Exec(`CREATE TABLE audit (n INTEGER); CREATE TRIGGER report_update AFTER UPDATE ON reports BEGIN INSERT INTO audit VALUES(1); END; CREATE TRIGGER report_delete AFTER DELETE ON reports BEGIN INSERT INTO audit VALUES(1); END;`);e!=nil{t.Fatal(e)}
 if e:=a.save();e!=nil{t.Fatal(e)}
 var n int
 if e:=a.db.QueryRow("SELECT count(*) FROM audit").Scan(&n);e!=nil||n!=0{t.Fatal("unchanged rows written",n,e)}
 a.state.Stocks=a.state.Stocks[1:];a.state.Reports[1].Status="done"
 if e:=a.save();e!=nil{t.Fatal(e)}
 if e:=a.db.QueryRow("SELECT count(*) FROM audit").Scan(&n);e!=nil||n!=1{t.Fatal("unexpected writes",n,e)}
 s,e:=loadState(a.db);if e!=nil||len(s.Stocks)!=1||s.Stocks[0].Code!="002185"||s.Reports[1].Status!="done"{t.Fatal("state mismatch",e)}
}
