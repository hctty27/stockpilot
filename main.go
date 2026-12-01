package main

import (
 "embed"
 "log"
 "net/http"
 "os"
 "path/filepath"
 "time"
 _ "time/tzdata"
)

//go:embed web/index.html web/style.css web/app.js web/login.html web/login.js web/chat.html web/chat.js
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
	calendar,err:=newMarketCalendar(os.Getenv("MARKET_CLOSED_DATES"))
	if err!=nil{log.Fatal(err)}
	if !calendar.verified(shanghaiNow().Year()){log.Print("warning: current year trading calendar not verified; using weekdays and custom closures")}
	legacy := env("STATE_PATH", "data/state.json")
	dbPath := env("DATABASE_PATH", filepath.Join(filepath.Dir(legacy),"stockpilot.db"))
	db, state, err := openState(dbPath,legacy)
	if err != nil { log.Fatal("open database: ",err) }
	defer db.Close()
	a := &App{db:db, token: token, state:state, calendar:calendar}
	if os.Getenv("CONFIG_ENCRYPTION_KEY")==""{log.Print("warning: persisted provider credentials are not encrypted; configure CONFIG_ENCRYPTION_KEY") }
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
	mux.HandleFunc("/assets/", func(w http.ResponseWriter,r *http.Request){
		var path, contentType string
		switch r.URL.Path {
		case "/assets/style.css":path,contentType="web/style.css","text/css; charset=utf-8"
		case "/assets/app.js":path,contentType="web/app.js","text/javascript; charset=utf-8"
		case "/assets/chat.js":path,contentType="web/chat.js","text/javascript; charset=utf-8"
		default:http.NotFound(w,r);return
		}
		b,err:=ui.ReadFile(path);if err!=nil{http.NotFound(w,r);return}
		w.Header().Set("Content-Type",contentType)
		_,_=w.Write(b)
	})
	mux.HandleFunc("/chat", func(w http.ResponseWriter, r *http.Request) {
		if r.Method!="GET" && r.Method!="HEAD" { fail(w,405,"不支持的方法"); return }
		b,_:=ui.ReadFile("web/chat.html");w.Header().Set("Content-Type","text/html; charset=utf-8");_,_=w.Write(b)
	})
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
	root.HandleFunc("/login",a.loginPage)
	root.HandleFunc("/assets/login.js",a.loginScript)
	root.HandleFunc("/api/auth/login",a.login)
	root.HandleFunc("/api/auth/logout",a.auth(http.HandlerFunc(a.logout)).ServeHTTP)
	root.Handle("/", a.auth(mux))
	if _,e:=db.Exec("UPDATE monitor_events SET status='interrupted' WHERE status='running'");e!=nil{log.Fatal(e)}
	if _,e:=db.Exec("UPDATE screening_runs SET status='interrupted' WHERE status IN ('queued','running')");e!=nil{log.Fatal(e)}
	go a.schedule()
	go a.monitorLoop()
	go a.evaluationLoop()
	server := &http.Server{Addr: env("HTTP_ADDR", "127.0.0.1:8080"), Handler: root, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second, WriteTimeout: 60 * time.Second, IdleTimeout: 60 * time.Second}
	log.Print("StockPilot listening on ", server.Addr)
	log.Fatal(server.ListenAndServe())
}
