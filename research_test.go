package main

import (
 "context"
 "net/http"
 "net/http/httptest"
 "strings"
 "testing"
)

const sampleResearch=`{"summary":"总结","trend":"趋势","positives":[],"negatives":["风险事件"],"risks":["波动"],"watch":["观察成交量"],"limitations":"仅历史数据"}`
func TestResearchParsing(t *testing.T){
 for _,input:=range []string{sampleResearch,"```json\n"+sampleResearch+"\n```"}{
  r:=parseResearch(input);if r==nil||r.Summary!="总结"||!strings.Contains(r.text(),"暂无明确依据"){t.Fatal("valid report rejected")}
 }
 for _,input:=range []string{"plain text","{}",sampleResearch+"{}",strings.Replace(sampleResearch,`"positives":[]`,`"positives":null`,1),strings.Replace(sampleResearch,`"summary":"总结"`,`"summary":""`,1),strings.Replace(sampleResearch,`"summary":"总结"`,`"unknown":true,"summary":"总结"`,1)}{
  if parseResearch(input)!=nil{t.Fatal("invalid report accepted")}
 }
}
func TestAnalysisCompletionHandling(t *testing.T){
 for _,tc:=range []struct{name,body string;wantErr bool}{
  {"plain",`{"choices":[{"message":{"content":"普通文本"},"finish_reason":"stop"}]}`,false},
  {"truncated",`{"choices":[{"message":{"content":"partial"},"finish_reason":"length"}]}`,true},
  {"refusal",`{"choices":[{"message":{"refusal":"refused","content":""}}]}`,true},
  {"empty",`{"choices":[]}`,true},
 }{
  t.Run(tc.name,func(t *testing.T){
   srv:=httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){w.Header().Set("Content-Type","application/json");_,_=w.Write([]byte(tc.body))}));defer srv.Close()
   got,e:=analyze(context.Background(),Report{Bars:make([]Bar,35)},AIConfig{BaseURL:srv.URL,APIKey:"test",Model:"test"})
   if (e!=nil)!=tc.wantErr{t.Fatalf("got %q err=%v",got,e)}
  })
 }
 if _,e:=analyze(context.Background(),Report{},AIConfig{BaseURL:"https://example.com",APIKey:"test",Model:"test"});e==nil{t.Fatal("short bars accepted")}
}
