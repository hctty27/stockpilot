package main

import (
 "crypto/hmac"
 "crypto/rand"
 "crypto/sha256"
 "crypto/subtle"
 "database/sql"
 "encoding/hex"
 "encoding/json"
 "errors"
 "net/http"
 "os"
 "strings"
 "time"
)

const sessionCookie = "stockpilot_session"
const sessionTTL = 7*24*time.Hour

func securityHeaders(w http.ResponseWriter) {
 w.Header().Set("Cache-Control","no-store")
 w.Header().Set("X-Content-Type-Options","nosniff")
 w.Header().Set("X-Frame-Options","DENY")
 w.Header().Set("Referrer-Policy","no-referrer")
 w.Header().Set("Content-Security-Policy","default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; connect-src 'self'; frame-ancestors 'none'; base-uri 'none'; form-action 'self'")
}
func (a *App) sessionHash(token string) string {
 h:=hmac.New(sha256.New,[]byte(a.token))
 h.Write([]byte(token))
 return hex.EncodeToString(h.Sum(nil))
}
func (a *App) newSession() (string,time.Time,error) {
 var raw [32]byte
 if _,e:=rand.Read(raw[:]);e!=nil{return "",time.Time{},e}
 token:=hex.EncodeToString(raw[:])
 now:=time.Now()
 exp:=now.Add(sessionTTL)
 tx,e:=a.db.Begin();if e!=nil{return "",time.Time{},e}
 defer tx.Rollback()
 if _,e=tx.Exec("DELETE FROM sessions WHERE expires_at<=?",now.Unix());e!=nil{return "",time.Time{},e}
 if _,e=tx.Exec("INSERT INTO sessions(token_hash,expires_at,created_at) VALUES(?,?,?)",a.sessionHash(token),exp.Unix(),now.UnixNano());e!=nil{return "",time.Time{},e}
 if _,e=tx.Exec("DELETE FROM sessions WHERE token_hash IN (SELECT token_hash FROM sessions ORDER BY created_at DESC LIMIT -1 OFFSET 16)");e!=nil{return "",time.Time{},e}
 if e=tx.Commit();e!=nil{return "",time.Time{},e}
 return token,exp,nil
}
func (a *App) validSession(r *http.Request)(bool,error){
 c,e:=r.Cookie(sessionCookie)
 if e!=nil||len(c.Value)!=64{return false,nil}
 if _,e=hex.DecodeString(c.Value);e!=nil{return false,nil}
 var expiry int64
 e=a.db.QueryRowContext(r.Context(),"SELECT expires_at FROM sessions WHERE token_hash=?",a.sessionHash(c.Value)).Scan(&expiry)
 if errors.Is(e,sql.ErrNoRows){return false,nil}
 if e!=nil{return false,e}
 return expiry>time.Now().Unix(),nil
}
func secureSessionCookie()bool{return os.Getenv("SESSION_COOKIE_SECURE")!="false"}
func cookie(value string,expiry time.Time,maxAge int)*http.Cookie{
 return &http.Cookie{Name:sessionCookie,Value:value,Path:"/",HttpOnly:true,Secure:secureSessionCookie(),SameSite:http.SameSiteStrictMode,Expires:expiry,MaxAge:maxAge}
}
func sameOriginWrite(r *http.Request)bool{
 return r.Header.Get("X-StockPilot")=="1" && r.Header.Get("Sec-Fetch-Site")!="cross-site"
}
func (a *App) auth(next http.Handler)http.Handler{
 return http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
  securityHeaders(w)
  valid,e:=a.validSession(r)
  if e!=nil{fail(w,503,"会话服务暂不可用");return}
  if !valid{
   if (r.URL.Path=="/"||r.URL.Path=="/chat")&&(r.Method=="GET"||r.Method=="HEAD"){http.Redirect(w,r,"/login",http.StatusSeeOther);return}
   fail(w,401,"请重新登录");return
  }
  if r.Method!="GET"&&r.Method!="HEAD"&&!sameOriginWrite(r){fail(w,403,"请求来源无效");return}
  next.ServeHTTP(w,r)
 })
}
func (a *App) loginPage(w http.ResponseWriter,r *http.Request){
 securityHeaders(w)
 if r.Method!="GET"&&r.Method!="HEAD"{fail(w,405,"不支持的方法");return}
 ok,e:=a.validSession(r);if e!=nil{fail(w,503,"会话服务暂不可用");return}
 if ok{http.Redirect(w,r,"/",http.StatusSeeOther);return}
 b,e:=ui.ReadFile("web/login.html");if e!=nil{http.NotFound(w,r);return}
 w.Header().Set("Content-Type","text/html; charset=utf-8")
 _,_=w.Write(b)
}
func (a *App) loginScript(w http.ResponseWriter,r *http.Request){
 securityHeaders(w)
 if r.Method!="GET"&&r.Method!="HEAD"{fail(w,405,"不支持的方法");return}
 b,e:=ui.ReadFile("web/login.js");if e!=nil{http.NotFound(w,r);return}
 w.Header().Set("Content-Type","text/javascript; charset=utf-8")
 _,_=w.Write(b)
}
func (a *App) login(w http.ResponseWriter,r *http.Request){
 securityHeaders(w)
 if r.Method!="POST"{fail(w,405,"不支持的方法");return}
 if !sameOriginWrite(r){fail(w,403,"请求来源无效");return}
 var input struct{Password string `json:"password"`}
 if e:=json.NewDecoder(http.MaxBytesReader(w,r.Body,8192)).Decode(&input);e!=nil{fail(w,400,"无效请求");return}
 now:=time.Now()
 a.loginMu.Lock()
 if now.Sub(a.loginWindow)>=time.Minute{a.loginWindow=now;a.loginFailures=0}
 if a.loginFailures>=8{
  a.loginMu.Unlock();w.Header().Set("Retry-After","60");fail(w,429,"尝试次数过多，请稍后再试");return
 }
 want:=sha256.Sum256([]byte(a.token));got:=sha256.Sum256([]byte(input.Password))
 if subtle.ConstantTimeCompare(want[:],got[:])!=1{
  a.loginFailures++;a.loginMu.Unlock();fail(w,401,"密码错误");return
 }
 a.loginFailures=0;a.loginMu.Unlock()
 token,expiry,e:=a.newSession();if e!=nil{fail(w,503,"无法建立会话");return}
 // Revoke the prior cookie on successful login to avoid session fixation.
 if c,e:=r.Cookie(sessionCookie);e==nil&&len(c.Value)==64{
  if _,e=a.db.ExecContext(r.Context(),"DELETE FROM sessions WHERE token_hash=?",a.sessionHash(c.Value));e!=nil{fail(w,503,"无法更新会话");return}
 }
 http.SetCookie(w,cookie(token,expiry,int(sessionTTL.Seconds())))
 write(w,200,map[string]bool{"ok":true})
}
func (a *App) logout(w http.ResponseWriter,r *http.Request){
 if r.Method!="POST"{fail(w,405,"不支持的方法");return}
 c,e:=r.Cookie(sessionCookie)
 if e==nil && strings.TrimSpace(c.Value)!=""{
  if _,e=a.db.ExecContext(r.Context(),"DELETE FROM sessions WHERE token_hash=?",a.sessionHash(c.Value));e!=nil{fail(w,503,"无法撤销会话");return}
 }
 http.SetCookie(w,cookie("",time.Unix(1,0),-1))
 write(w,200,map[string]bool{"ok":true})
}
