package main

import (
	"encoding/json"
	"net/http"
	"regexp"
	"strings"
)

var codeRE = regexp.MustCompile(`^[036][0-9]{5}$`)

func write(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(data)
}
func fail(w http.ResponseWriter, status int, msg string) {
	write(w, status, map[string]string{"error": msg})
}
func (a *App) api(w http.ResponseWriter, r *http.Request) {
	if strings.HasPrefix(r.URL.Path, "/api/chat/") { a.chatAPI(w,r); return }
	if strings.HasPrefix(r.URL.Path, "/api/screening") { a.screeningAPI(w,r); return }
	if r.URL.Path=="/api/source-health"&&r.Method=="GET"{write(w,200,sourceHealth());return}
	if r.URL.Path=="/api/ask"{a.askAPI(w,r);return}
	if strings.HasPrefix(r.URL.Path,"/api/settings/ai") { a.aiSettings(w,r);return }
	if strings.HasPrefix(r.URL.Path,"/api/settings/runtime") { a.runtimeSettings(w,r);return }
	if r.Method=="GET"&&r.URL.Path=="/api/stocks/search"{a.stockSearch(w,r);return}
	if strings.HasPrefix(r.URL.Path,"/api/positions/"){a.positionAPI(w,r);return}
	if r.URL.Path=="/api/ledger"||strings.HasPrefix(r.URL.Path,"/api/ledger/"){a.ledgerAPI(w,r);return}
	if r.URL.Path=="/api/monitor"||r.URL.Path=="/api/monitor/review"{a.monitorAPI(w,r);return}
	if r.URL.Path=="/api/evaluation"||r.URL.Path=="/api/evaluation/run"{a.evaluationAPI(w,r);return}
	if r.URL.Path=="/api/backtest"||r.URL.Path=="/api/backtest/run"{a.backtestAPI(w,r);return}
	a.mu.Lock()
	defer a.mu.Unlock()
	switch {
	case r.Method == "GET" && r.URL.Path == "/api/state":
		write(w, 200, map[string]any{"stocks": a.state.Stocks, "portfolio":summarizePortfolio(a.state), "reports": summarizeReports(a.state.Reports), "busy": a.busy || a.screeningBusy, "screening_busy": a.screeningBusy, "schedule": a.runtimeLocked().ScheduleTime, "schedule_enabled": a.runtimeLocked().ScheduleEnabled, "ai_configured": a.aiConfigLocked().validate()==nil, "news_configured": newsConfigured(a.runtimeLocked())})
	case r.Method=="GET" && strings.HasPrefix(r.URL.Path,"/api/reports/"):
		id:=strings.TrimPrefix(r.URL.Path,"/api/reports/")
		for _,report:=range a.state.Reports{if report.ID==id{write(w,200,report);return}}
		fail(w,404,"报告不存在")
	case r.Method == "POST" && r.URL.Path == "/api/stocks":
		var s Stock
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&s) != nil || !codeRE.MatchString(s.Code) || len([]rune(s.Name)) > 40 {
			fail(w, 400, "请输入沪深六位股票代码及有效名称")
			return
		}
		if strings.TrimSpace(s.Name) == "" {
			s.Name = s.Code
		}
		for _, v := range a.state.Stocks {
			if v.Code == s.Code {
				fail(w, 409, "已存在")
				return
			}
		}
		if len(a.state.Stocks) >= 30 {
			fail(w, 400, "最多30只自选股")
			return
		}
		a.state.Stocks = append(a.state.Stocks, s)
		if e := a.save(); e != nil {
			a.state.Stocks = a.state.Stocks[:len(a.state.Stocks)-1]
			fail(w, 500, "保存失败")
			return
		}
		write(w, 201, s)
	case r.Method == "DELETE" && strings.HasPrefix(r.URL.Path, "/api/stocks/"):
		code := strings.TrimPrefix(r.URL.Path, "/api/stocks/")
		if _,ok:=a.state.Ledgers[code];ok{fail(w,409,"该股票存在交易账本，为保留历史暂不支持移除");return}
		if _,ok:=a.state.Positions[code];ok{fail(w,409,"请先清除该股票的持仓记录");return}
		old := append([]Stock(nil), a.state.Stocks...)
		for i, s := range a.state.Stocks {
			if s.Code == code {
				a.state.Stocks = append(append([]Stock(nil),a.state.Stocks[:i]...), a.state.Stocks[i+1:]...)
				if e := a.save(); e != nil {
					a.state.Stocks = old
					fail(w, 500, "保存失败")
					return
				}
				write(w, 200, map[string]bool{"ok": true})
				return
			}
		}
		fail(w, 404, "股票不存在")
	case r.Method == "POST" && r.URL.Path == "/api/analyze":
		if a.busy || a.screeningBusy {
			fail(w, 409, "已有分析或选股任务运行中")
			return
		}
		var v struct {
			Code string `json:"code"`
		}
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&v) != nil {
			fail(w, 400, "无效请求")
			return
		}
		var selected []Stock
		for _, s := range a.state.Stocks {
			if v.Code == "" || v.Code == s.Code {
				selected = append(selected, s)
			}
		}
		if len(selected) == 0 {
			fail(w, 400, "请选择自选股")
			return
		}
		if e:=a.enqueueLocked(selected,"");e!=nil { fail(w,500,"任务保存失败");return }
		write(w,202,map[string]bool{"accepted":true})
	case r.Method=="POST" && strings.HasPrefix(r.URL.Path,"/api/reports/") && strings.HasSuffix(r.URL.Path,"/retry"):
		if a.busy || a.screeningBusy { fail(w,409,"已有分析或选股任务运行中");return }
		id:=strings.TrimSuffix(strings.TrimPrefix(r.URL.Path,"/api/reports/"),"/retry")
		for _, old:=range a.state.Reports {
			if old.ID!=id {continue}
			if old.Status!="failed" {fail(w,409,"仅失败任务可以重试");return}
			if e:=a.enqueueLocked([]Stock{old.Stock},"");e!=nil {fail(w,500,"任务保存失败");return}
			write(w,202,map[string]bool{"accepted":true});return
		}
		fail(w,404,"任务不存在")
	default:
		fail(w, 404, "接口不存在")
	}
}
