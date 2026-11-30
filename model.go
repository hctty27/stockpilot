package main

import (
	"database/sql"
	"sync"
	"time"
)

type Stock struct {
	Code string `json:"code"`
	Name string `json:"name"`
}
type Bar struct {
	Date   string  `json:"date"`
	Open   float64 `json:"open"`
	Close  float64 `json:"close"`
	High   float64 `json:"high"`
	Low    float64 `json:"low"`
	Volume float64 `json:"volume"`
}
type Indicators struct {
	Price  float64 `json:"price"`
	Change float64 `json:"change"`
	MA5    float64 `json:"ma5"`
	MA10   float64 `json:"ma10"`
	MA20   float64 `json:"ma20"`
	RSI    float64 `json:"rsi"`
	DIF    float64 `json:"dif"`
	DEA    float64 `json:"dea"`
	MACD   float64 `json:"macd"`
}
type News struct {
	Title   string `json:"title"`
	URL     string `json:"url"`
	Content string `json:"content"`
	Provider string `json:"provider,omitempty"`
	Date string `json:"date,omitempty"`
}
type Report struct {
	ID         string     `json:"id"`
	Stock      Stock      `json:"stock"`
	Created    time.Time  `json:"created"`
	CompletedAt *time.Time `json:"completed_at,omitempty"`
	Status     string     `json:"status"`
	Error      string     `json:"error,omitempty"`
	Warning    string     `json:"warning,omitempty"`
	Source     string     `json:"source,omitempty"`
	Bars       []Bar      `json:"bars,omitempty"`
	Indicators Indicators `json:"indicators"`
	Market *MarketContext `json:"market,omitempty"`
	Company *CompanyContext `json:"company,omitempty"`
	News       []News     `json:"news,omitempty"`
	Analysis   string     `json:"analysis,omitempty"`
	Position *PositionSnapshot `json:"position,omitempty"`
	Decision *DecisionDashboard `json:"decision,omitempty"`
	Research *ResearchReport `json:"research,omitempty"`
	Model string `json:"model,omitempty"`
}
type State struct {
	Stocks        []Stock  `json:"stocks"`
	Reports       []Report `json:"reports"`
	LastScheduled string   `json:"last_scheduled"`
	AI *AIConfig `json:"ai,omitempty"`
	Runtime *RuntimeConfig `json:"runtime,omitempty"`
	Positions map[string]Position `json:"positions,omitempty"`
	Ledgers map[string]TradeLedger `json:"ledgers,omitempty"`
}
type App struct {
	mu    sync.Mutex
	state State
	db *sql.DB
	busy  bool
	token string
	loginMu sync.Mutex
	loginWindow time.Time
	loginFailures int
	calendar MarketCalendar
	reviewMu sync.Mutex
	evaluationMu sync.Mutex
	backtestMu sync.Mutex
	screeningBusy bool
}
