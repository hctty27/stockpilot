package main

import (
	"math"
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
