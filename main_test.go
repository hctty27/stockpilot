package main

import (
	"math"
	"context"
	"errors"
	"time"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
)

func TestIndicators(t *testing.T) {
	b := make([]Bar, 40)
	for i := range b {
		b[i].Close = float64(i + 1)
	}
	v := calc(b)
	if v.Price != 40 || v.MA5 != 38 || v.MA10 != 35.5 || v.MA20 != 30.5 || v.RSI != 100 || math.IsNaN(v.MACD) {
		t.Fatalf("%+v", v)
	}
}
func TestAuthAndWatchlist(t *testing.T) {
	a := &App{path: filepath.Join(t.TempDir(), "state.json"), token: "long-password"}
	h := a.auth(http.HandlerFunc(a.api))
	r := httptest.NewRequest("POST", "/api/stocks", strings.NewReader(`{"code":"600105","name":"永鼎股份"}`))
	r.SetBasicAuth("admin", "long-password")
	r.Header.Set("X-StockPilot", "1")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != 201 {
		t.Fatal(w.Code, w.Body.String())
	}
	r = httptest.NewRequest("GET", "/api/state", nil)
	w = httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != 401 {
		t.Fatal(w.Code)
	}
}

func TestProviderFallback(t *testing.T) {
	want:=[]Bar{{Date:"2026-01-01",Close:12}}
	bars,source,err:=fetchWithFallback(context.Background(),"600105",[]marketProvider{
		{"first",func(context.Context,string)([]Bar,error){return nil,errors.New("unavailable")}},
		{"second",func(context.Context,string)([]Bar,error){return want,nil}},
	})
	if err!=nil || source!="second" || len(bars)!=1 || bars[0].Close!=12 {t.Fatalf("%v %s %v",bars,source,err)}
}
func TestEnqueueRollback(t *testing.T) {
	a:=&App{path:filepath.Join(t.TempDir(),"missing","state.json"),state:State{LastScheduled:"old"}}
	err:=a.enqueueLocked([]Stock{{Code:"600105"}},"new")
	if err==nil || a.busy || len(a.state.Reports)!=0 || a.state.LastScheduled!="old" {t.Fatalf("rollback failed: %+v",a.state)}
}
func TestParseBarsValidation(t *testing.T) {
	rows:=make([][]string,0,40)
	for i:=0;i<35;i++ {rows=append(rows,[]string{time.Date(2026,1,1+i,0,0,0,0,time.UTC).Format("2006-01-02"),"10","11","12","9","100"})}
	rows=append(rows,rows[0],[]string{"invalid","10","11","12","9","100"})
	bars,err:=parseBars(rows)
	if err!=nil || len(bars)!=35 {t.Fatalf("%d %v",len(bars),err)}
}
