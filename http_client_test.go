package main
import("context";"net/http";"net/http/httptest";"sync/atomic";"testing")
func TestMarketGETRetry(t *testing.T){
 var calls atomic.Int32
 srv:=httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
  if calls.Add(1)==1{w.WriteHeader(503);return}
  w.Header().Set("Content-Type","application/json");_,_=w.Write([]byte(`{"ok":true}`))
 }));defer srv.Close()
 var out map[string]bool
 if e:=readJSON(context.Background(),"GET",srv.URL,"",nil,&out);e!=nil||!out["ok"]||calls.Load()!=2{t.Fatal(e,calls.Load())}
}
func TestPOSTNotRetried(t *testing.T){
 var calls atomic.Int32
 srv:=httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){calls.Add(1);w.WriteHeader(503)}));defer srv.Close()
 var out map[string]bool
 if e:=readJSON(context.Background(),"POST",srv.URL,"",map[string]string{"x":"y"},&out);e==nil||calls.Load()!=1{t.Fatal(e,calls.Load())}
}
