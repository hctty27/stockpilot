package main

import (
 "net/http"
 "net/http/httptest"
 "strings"
 "testing"
)
func TestRuntimeSettings(t *testing.T){
 a:=testApp(t)
 h:=a.auth(http.HandlerFunc(a.api))
 call:=func(method,body string)*httptest.ResponseRecorder{
  r:=httptest.NewRequest(method,"/api/settings/runtime",strings.NewReader(body));attachSession(t,a,r);r.Header.Set("X-StockPilot","1")
  w:=httptest.NewRecorder();h.ServeHTTP(w,r);return w
 }
 w:=call("PUT",`{"schedule_enabled":true,"schedule_time":"08:30","tavily_key":"secret-news","brave_key":"secret-brave","telegram_token":"123:secret-token","telegram_chat":"1234"}`)
 if w.Code!=200||strings.Contains(w.Body.String(),"secret"){t.Fatal(w.Code,w.Body.String())}
 s,e:=loadState(a.db);if e!=nil||s.Runtime==nil||s.Runtime.ScheduleTime!="08:30"||s.Runtime.TavilyKey!="secret-news"||s.Runtime.BraveKey!="secret-brave"{t.Fatal("persistence",e)}
 w=call("PUT",`{"schedule_enabled":false,"schedule_time":"09:00","telegram_chat":"1234"}`)
 if w.Code!=200||a.state.Runtime.TavilyKey!="secret-news"||a.state.Runtime.BraveKey!="secret-brave"{t.Fatal("preserve key",w.Code)}
 w=call("PUT",`{"schedule_enabled":false,"schedule_time":"25:00","telegram_chat":"1234"}`)
 if w.Code!=400{t.Fatal("bad time",w.Code)}
 w=call("PUT",`{"schedule_enabled":false,"schedule_time":"09:00","tavily_key":"","brave_key":"","telegram_token":"","telegram_chat":""}`)
 if w.Code!=200||a.state.Runtime.TavilyKey!=""||a.state.Runtime.BraveKey!=""||a.state.Runtime.TelegramToken!=""{t.Fatal("clear",w.Code)}
 w=call("GET","");if w.Code!=200||strings.Contains(w.Body.String(),"secret"){t.Fatal("redaction",w.Code)}
}
