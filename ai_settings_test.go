package main
import("context";"encoding/json";"net/http";"net/http/httptest";"strings";"testing")
func TestAISettingsRedaction(t *testing.T){
 a:=testApp(t)
 h:=a.auth(http.HandlerFunc(a.api))
 req:=httptest.NewRequest("PUT","/api/settings/ai",strings.NewReader(`{"base_url":"http://host.docker.internal:8317/v1","model":"custom","api_key":"secret-test-key"}`))
 attachSession(t,a,req);req.Header.Set("X-StockPilot","1")
 w:=httptest.NewRecorder();h.ServeHTTP(w,req)
 if w.Code!=200||strings.Contains(w.Body.String(),"secret-test-key"){t.Fatalf("%d %s",w.Code,w.Body.String())}
 req=httptest.NewRequest("GET","/api/settings/ai",nil);attachSession(t,a,req)
 w=httptest.NewRecorder();h.ServeHTTP(w,req)
 if w.Code!=200||strings.Contains(w.Body.String(),"secret-test-key"){t.Fatalf("%d %s",w.Code,w.Body.String())}
}
func TestAIRequest(t *testing.T){
 server:=httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
  if r.URL.Path!="/v1/chat/completions"||r.Header.Get("Authorization")!="Bearer test-key"{t.Error("unexpected request")}
  var b map[string]any;if err:=json.NewDecoder(r.Body).Decode(&b);err!=nil||b["model"]!="model"{t.Error("unexpected body")}
  w.Header().Set("Content-Type","application/json");w.Write([]byte(`{"choices":[{"message":{"content":"OK"}}]}`))
 }));defer server.Close()
 if err:=testAI(context.Background(),AIConfig{BaseURL:server.URL+"/v1",Model:"model",APIKey:"test-key"});err!=nil{t.Fatal(err)}
}
func TestAIConfigValidation(t *testing.T){
 for _,base:=range []string{"file:///etc/passwd","https://u:p@example.com/v1","http://example.com/v1?q=secret","http://example.com/v1#x"}{
  if (AIConfig{BaseURL:base,Model:"m",APIKey:"k"}).validate()==nil{t.Errorf("accepted %s",base)}
 }
}

func TestAgentModeSettingsCompatibility(t *testing.T){
 t.Setenv("AI_AGENT_MODE","multi")
 a:=testApp(t)
 h:=a.auth(http.HandlerFunc(a.api))
 put:=func(body string)*httptest.ResponseRecorder{
  req:=httptest.NewRequest("PUT","/api/settings/ai",strings.NewReader(body))
  attachSession(t,a,req);req.Header.Set("X-StockPilot","1")
  w:=httptest.NewRecorder();h.ServeHTTP(w,req);return w
 }
 get:=func()*httptest.ResponseRecorder{
  req:=httptest.NewRequest("GET","/api/settings/ai",nil);attachSession(t,a,req)
  w:=httptest.NewRecorder();h.ServeHTTP(w,req);return w
 }
 w:=put(`{"base_url":"http://localhost:8317/v1","model":"mock","api_key":"secret-mode-test","agent_mode":"multi_tools"}`)
 if w.Code!=200||strings.Contains(w.Body.String(),"secret-mode-test")||!strings.Contains(w.Body.String(),`"agent_mode":"multi_tools"`){t.Fatalf("%d %s",w.Code,w.Body.String())}
 w=put(`{"base_url":"http://localhost:8317/v1","model":"mock2"}`)
 if w.Code!=200||!strings.Contains(w.Body.String(),`"agent_mode":"multi_tools"`){t.Fatalf("legacy client changed mode: %d %s",w.Code,w.Body.String())}
 w=put(`{"base_url":"http://localhost:8317/v1","model":"mock","agent_mode":"invalid"}`)
 if w.Code!=400{t.Fatalf("invalid mode accepted: %d",w.Code)}
 w=get();if w.Code!=200||!strings.Contains(w.Body.String(),`"agent_mode":"multi_tools"`)||strings.Contains(w.Body.String(),"secret-mode-test"){t.Fatalf("%d %s",w.Code,w.Body.String())}
}
