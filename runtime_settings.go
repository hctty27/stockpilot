package main

import (
 "context"
 "encoding/json"
 "errors"
 "net/http"
 "os"
 "regexp"
 "strings"
 "time"
)

type RuntimeConfig struct {
 ScheduleEnabled bool `json:"schedule_enabled"`
 ScheduleTime string `json:"schedule_time"`
 TavilyKey string `json:"tavily_key"`
 TelegramToken string `json:"telegram_token"`
 TelegramChat string `json:"telegram_chat"`
 BraveKey string `json:"brave_key,omitempty"`
 BochaKey string `json:"bocha_key,omitempty"`
 SerpAPIKey string `json:"serpapi_key,omitempty"`
 MiniMaxKey string `json:"minimax_key,omitempty"`
 NewsOrder string `json:"news_order,omitempty"`
}
var botTokenPattern=regexp.MustCompile(`^[0-9]+:[A-Za-z0-9_-]+$`)
var chatPattern=regexp.MustCompile(`^(-?[0-9]+|@[A-Za-z0-9_]+)$`)
func (a *App) runtimeLocked() RuntimeConfig {
 if a.state.Runtime!=nil{return *a.state.Runtime}
 return RuntimeConfig{ScheduleEnabled:os.Getenv("SCHEDULE_ENABLED")=="true",ScheduleTime:env("SCHEDULE_TIME","08:00"),TavilyKey:os.Getenv("TAVILY_API_KEY"),TelegramToken:os.Getenv("TELEGRAM_BOT_TOKEN"),TelegramChat:os.Getenv("TELEGRAM_CHAT_ID"),BraveKey:os.Getenv("BRAVE_API_KEY"),BochaKey:os.Getenv("BOCHA_API_KEY"),SerpAPIKey:os.Getenv("SERPAPI_API_KEY"),MiniMaxKey:os.Getenv("MINIMAX_SEARCH_API_KEY"),NewsOrder:os.Getenv("NEWS_PROVIDER_ORDER")}
}
func (c RuntimeConfig) validate()error{
 if t,e:=time.Parse("15:04",c.ScheduleTime);e!=nil||t.Format("15:04")!=c.ScheduleTime{return errors.New("定时分析时间必须为 HH:MM")}
 if _,e:=parseNewsOrder(c.NewsOrder);e!=nil{return e}
 for _,key:=range []string{c.BochaKey,c.SerpAPIKey,c.MiniMaxKey}{if len(key)>4096||strings.ContainsAny(key,"\r\n"){return errors.New("新闻密钥格式错误")}}
 if len(c.BraveKey)>4096||strings.ContainsAny(c.BraveKey,"\r\n"){return errors.New("Brave 密钥格式错误")}
 if len(c.TavilyKey)>4096||strings.ContainsAny(c.TavilyKey,"\r\n"){return errors.New("新闻密钥格式错误")}
 if (c.TelegramToken=="")!=(c.TelegramChat==""){return errors.New("Telegram Token 和 Chat ID 必须同时配置或清空")}
 if c.TelegramToken!=""&&(!botTokenPattern.MatchString(c.TelegramToken)||len(c.TelegramToken)>256||!chatPattern.MatchString(c.TelegramChat)||len(c.TelegramChat)>100){return errors.New("Telegram Token 或 Chat ID 格式错误")}
 return nil
}
func runtimePublic(c RuntimeConfig)map[string]any{
 return map[string]any{"schedule_enabled":c.ScheduleEnabled,"schedule_time":c.ScheduleTime,"has_tavily_key":c.TavilyKey!="","has_brave_key":c.BraveKey!="","has_bocha_key":c.BochaKey!="","has_serpapi_key":c.SerpAPIKey!="","has_minimax_key":c.MiniMaxKey!="","has_searxng":searxngEndpoint()!="","news_order":effectiveNewsOrder(c.NewsOrder),"has_telegram_token":c.TelegramToken!="","telegram_chat":c.TelegramChat,"telegram_configured":c.TelegramToken!=""&&c.TelegramChat!=""}
}
func sendTelegram(ctx context.Context,c RuntimeConfig,msg string)error{
 if !botTokenPattern.MatchString(c.TelegramToken)||!chatPattern.MatchString(c.TelegramChat){return errors.New("请配置有效 Telegram 凭据")}
 var res struct{OK bool `json:"ok"`}
 if e:=readJSONWithClient(ctx,aiHTTPClient,"POST","https://api.telegram.org/bot"+c.TelegramToken+"/sendMessage","",map[string]string{"chat_id":c.TelegramChat,"text":msg},&res);e!=nil{return errors.New("Telegram 请求失败，请检查 Token、Chat ID 与网络")}
 if !res.OK{return errors.New("Telegram 拒绝发送")}
 return nil
}
func(a *App) runtimeSettings(w http.ResponseWriter,r *http.Request){
 switch {
 case r.Method=="GET"&&r.URL.Path=="/api/settings/runtime":
  a.mu.Lock();c:=a.runtimeLocked();a.mu.Unlock();result:=runtimePublic(c);result["calendar"]=a.calendar.status(shanghaiNow());write(w,200,result)
 case r.Method=="PUT"&&r.URL.Path=="/api/settings/runtime":
  var input struct{
   ScheduleEnabled bool `json:"schedule_enabled"`
   ScheduleTime string `json:"schedule_time"`
   TavilyKey *string `json:"tavily_key"`
   BraveKey *string `json:"brave_key"`
   BochaKey *string `json:"bocha_key"`
   SerpAPIKey *string `json:"serpapi_key"`
   MiniMaxKey *string `json:"minimax_key"`
   NewsOrder *string `json:"news_order"`
   TelegramToken *string `json:"telegram_token"`
   TelegramChat string `json:"telegram_chat"`
  }
  if e:=json.NewDecoder(http.MaxBytesReader(w,r.Body,32768)).Decode(&input);e!=nil{fail(w,400,"配置格式错误");return}
  a.mu.Lock();defer a.mu.Unlock()
  if a.busy{fail(w,409,"分析执行期间不能修改设置");return}
  c:=a.runtimeLocked();c.ScheduleEnabled=input.ScheduleEnabled;c.ScheduleTime=strings.TrimSpace(input.ScheduleTime);c.TelegramChat=strings.TrimSpace(input.TelegramChat)
  if input.TavilyKey!=nil{c.TavilyKey=strings.TrimSpace(*input.TavilyKey)}
  if input.BraveKey!=nil{c.BraveKey=strings.TrimSpace(*input.BraveKey)}
  if input.BochaKey!=nil{c.BochaKey=strings.TrimSpace(*input.BochaKey)}
  if input.SerpAPIKey!=nil{c.SerpAPIKey=strings.TrimSpace(*input.SerpAPIKey)}
  if input.MiniMaxKey!=nil{c.MiniMaxKey=strings.TrimSpace(*input.MiniMaxKey)}
  if input.NewsOrder!=nil{c.NewsOrder=strings.TrimSpace(*input.NewsOrder)}
  if input.TelegramToken!=nil{c.TelegramToken=strings.TrimSpace(*input.TelegramToken)}
  if e:=c.validate();e!=nil{fail(w,400,e.Error());return}
  old:=a.state.Runtime;a.state.Runtime=&c
  if e:=a.save();e!=nil{a.state.Runtime=old;fail(w,500,"配置保存失败");return}
  write(w,200,runtimePublic(c))
 case r.Method=="POST"&&(r.URL.Path=="/api/settings/runtime/test-news"||r.URL.Path=="/api/settings/runtime/test-telegram"):
  a.mu.Lock();c:=a.runtimeLocked();busy:=a.busy;a.mu.Unlock()
  if busy{fail(w,409,"分析执行期间请勿测试");return}
  ctx,cancel:=context.WithTimeout(r.Context(),35*time.Second);defer cancel()
  var e error
  if strings.HasSuffix(r.URL.Path,"test-news"){
   if !newsConfigured(c){fail(w,400,"请先配置新闻源");return}
   var input struct{Provider string `json:"provider"`}
   if r.ContentLength!=0{if e:=json.NewDecoder(http.MaxBytesReader(w,r.Body,1024)).Decode(&input);e!=nil{fail(w,400,"测试请求格式错误");return}}
   if input.Provider!=""&&input.Provider!="auto"&&!knownNewsProvider(input.Provider){fail(w,400,"未知新闻源");return}
   _,source,err:=searchSelectedNews(ctx,Stock{Code:"600000",Name:"浦发银行"},c,input.Provider)
   if err!=nil{fail(w,502,"新闻接口测试失败，请检查配置和网络");return}
   write(w,200,map[string]string{"source":source});return
  }else{e=sendTelegram(ctx,c,"StockPilot 测试通知：Telegram 推送配置成功。")}
  if e!=nil{fail(w,502,"外部接口测试失败，请检查配置和网络");return}
  write(w,200,map[string]bool{"ok":true})
 default:fail(w,404,"接口不存在")
 }
}
