package main

import (
 "net/http"
 "net/http/httptest"
 "strings"
 "testing"
 "time"
)
func attachSession(t *testing.T,a *App,r *http.Request){
 t.Helper()
 token,exp,e:=a.newSession();if e!=nil{t.Fatal(e)}
 r.AddCookie(cookie(token,exp,int(sessionTTL.Seconds())))
}
func TestLoginLogout(t *testing.T){
 a:=testApp(t)
 r:=httptest.NewRequest("POST","/api/auth/login",strings.NewReader(`{"password":"long-password"}`))
 r.Header.Set("X-StockPilot","1")
 w:=httptest.NewRecorder();a.login(w,r)
 if w.Code!=200{t.Fatal(w.Code,w.Body.String())}
 cs:=w.Result().Cookies();if len(cs)!=1||!cs[0].HttpOnly||!cs[0].Secure||cs[0].SameSite!=http.SameSiteStrictMode{t.Fatal("invalid session cookie")}
 c:=cs[0]
 r=httptest.NewRequest("GET","/api/state",nil);r.AddCookie(c)
 w=httptest.NewRecorder();a.auth(http.HandlerFunc(a.api)).ServeHTTP(w,r)
 if w.Code!=200{t.Fatal(w.Code)}
 r=httptest.NewRequest("POST","/api/auth/logout",nil);r.AddCookie(c)
 w=httptest.NewRecorder();a.auth(http.HandlerFunc(a.logout)).ServeHTTP(w,r)
 if w.Code!=403{t.Fatal("missing CSRF rejection",w.Code)}
 r.Header.Set("X-StockPilot","1")
 w=httptest.NewRecorder();a.auth(http.HandlerFunc(a.logout)).ServeHTTP(w,r)
 if w.Code!=200{t.Fatal(w.Code)}
 r=httptest.NewRequest("GET","/api/state",nil);r.AddCookie(c)
 w=httptest.NewRecorder();a.auth(http.HandlerFunc(a.api)).ServeHTTP(w,r)
 if w.Code!=401{t.Fatal("revoked session accepted",w.Code)}
}
func TestSessionExpiryAndPasswordRotation(t *testing.T){
 a:=testApp(t);r:=httptest.NewRequest("GET","/api/state",nil);attachSession(t,a,r)
 if _,e:=a.db.Exec("UPDATE sessions SET expires_at=?",time.Now().Add(-time.Hour).Unix());e!=nil{t.Fatal(e)}
 ok,e:=a.validSession(r);if e!=nil||ok{t.Fatal("expired accepted",e)}
 r=httptest.NewRequest("GET","/api/state",nil);attachSession(t,a,r)
 a.token="different-password"
 ok,e=a.validSession(r);if e!=nil||ok{t.Fatal("old password session accepted",e)}
}
func TestLoginRateLimit(t *testing.T){
 a:=testApp(t)
 for i:=0;i<9;i++{
  r:=httptest.NewRequest("POST","/api/auth/login",strings.NewReader(`{"password":"wrong"}`));r.Header.Set("X-StockPilot","1")
  w:=httptest.NewRecorder();a.login(w,r)
  want:=401;if i==8{want=429};if w.Code!=want{t.Fatal(i,w.Code)}
 }
}
