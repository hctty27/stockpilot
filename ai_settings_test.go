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
func TestAIAgentModePersistence(t *testing.T) {
	a := testApp(t)
	h := a.auth(http.HandlerFunc(a.api))

	req := httptest.NewRequest("PUT", "/api/settings/ai", strings.NewReader(`{"base_url":"http://127.0.0.1:8317/v1","model":"test-model","api_key":"test-key","agent_mode":"multi_tools"}`))
	attachSession(t, a, req)
	req.Header.Set("X-StockPilot", "1")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"agent_mode":"multi_tools"`) {
		t.Fatalf("save mode: status=%d body=%s", w.Code, w.Body.String())
	}

	req = httptest.NewRequest("GET", "/api/settings/ai", nil)
	attachSession(t, a, req)
	w = httptest.NewRecorder()
	h.ServeHTTP(w, req)
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"agent_mode":"multi_tools"`) {
		t.Fatalf("load mode: status=%d body=%s", w.Code, w.Body.String())
	}

	req = httptest.NewRequest("PUT", "/api/settings/ai", strings.NewReader(`{"base_url":"http://127.0.0.1:8317/v1","model":"test-model","agent_mode":"shell"}`))
	attachSession(t, a, req)
	req.Header.Set("X-StockPilot", "1")
	w = httptest.NewRecorder()
	h.ServeHTTP(w, req)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("invalid mode accepted: status=%d body=%s", w.Code, w.Body.String())
	}
}

func TestAIConfigValidation(t *testing.T){
 for _,base:=range []string{"file:///etc/passwd","https://u:p@example.com/v1","http://example.com/v1?q=secret","http://example.com/v1#x"}{
  if (AIConfig{BaseURL:base,Model:"m",APIKey:"k"}).validate()==nil{t.Errorf("accepted %s",base)}
 }
}
