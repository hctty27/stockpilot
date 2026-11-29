package main
import("context";"encoding/json";"net/http";"net/http/httptest";"strings";"testing")
func TestAskValidation(t *testing.T){
 v:=AskInput{ReportID:"1",Turns:[]AskTurn{{Role:"user",Content:"为什么上涨"}}}
 if !validAsk(v){t.Fatal("valid")}
 v.Turns[0].Role="system";if validAsk(v){t.Fatal("system role")}
 v.Turns[0].Role="user";v.Turns[0].Content=strings.Repeat("a",2001);if validAsk(v){t.Fatal("length")}
}
func TestAskContextPrivacy(t *testing.T){
 r:=Report{Position:&PositionSnapshot{Position:Position{Shares:123456,Cost:12.34}},Analysis:"SECRET_POSITION",Research:&ResearchReport{Summary:"SECRET_POSITION"},Bars:make([]Bar,40)}
 b,e:=json.Marshal(askContext(r));if e!=nil{t.Fatal(e)}
 if strings.Contains(string(b),"SECRET_POSITION")||strings.Contains(string(b),"123456")||len(askContext(r)["bars"].([]Bar))!=35{t.Fatal("private context or unbounded bars")}
}
func TestAskAI(t *testing.T){
 srv:=httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
  var v struct{Messages []AskTurn `json:"messages"`}
  if e:=json.NewDecoder(r.Body).Decode(&v);e!=nil||len(v.Messages)!=5||v.Messages[4].Content!="追问"{t.Error("unexpected conversation")}
  w.Header().Set("Content-Type","application/json");_,_=w.Write([]byte(`{"choices":[{"message":{"content":"回答"},"finish_reason":"stop"}]}`))
 }));defer srv.Close()
 answer,e:=askAI(context.Background(),AIConfig{BaseURL:srv.URL,APIKey:"test",Model:"test"},Report{},[]AskTurn{{"user","问题"},{"assistant","初步回答"},{"user","追问"}})
 if e!=nil||answer!="回答"{t.Fatal(answer,e)}
}
