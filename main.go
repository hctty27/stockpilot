package main

import (
 "embed"
 "encoding/json"
 "log"
 "net/http"
 "os"
 "path/filepath"
 "time"
 _ "time/tzdata"
)

//go:embed web/index.html
var ui embed.FS

func env(k, d string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return d
}

func main() {
	token := os.Getenv("ADMIN_PASSWORD")
	if len(token) < 12 || token == "change-this-to-a-long-random-password" {
		log.Fatal("ADMIN_PASSWORD must be a non-placeholder password of at least 12 characters")
	}
	path := env("STATE_PATH", "data/state.json")
	if e := os.MkdirAll(filepath.Dir(path), 0700); e != nil {
		log.Fatal(e)
	}
	a := &App{path: path, token: token, state: State{Stocks: []Stock{}, Reports: []Report{}}}
	if b, e := os.ReadFile(path); e == nil {
		if e = json.Unmarshal(b, &a.state); e != nil {
			log.Fatal(e)
		}
	} else if !os.IsNotExist(e) {
		log.Fatal(e)
	}
	for i := range a.state.Reports {
		if a.state.Reports[i].Status == "running" || a.state.Reports[i].Status == "queued" {
			a.state.Reports[i].Status = "failed"
			a.state.Reports[i].Error = "服务重启，任务中断"
		}
	}
	if e := a.save(); e != nil {
		log.Fatal(e)
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/api/", a.api)
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}
		b, _ := ui.ReadFile("web/index.html")
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write(b)
	})
	root := http.NewServeMux()
	root.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) { write(w, 200, map[string]bool{"ok": true}) })
	root.Handle("/", a.auth(mux))
	go a.schedule()
	server := &http.Server{Addr: env("HTTP_ADDR", "127.0.0.1:8080"), Handler: root, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second, WriteTimeout: 30 * time.Second, IdleTimeout: 60 * time.Second}
	log.Print("StockPilot listening on ", server.Addr)
	log.Fatal(server.ListenAndServe())
}
