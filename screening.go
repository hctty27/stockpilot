package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"math"
	"net/http"
	"sort"
	"strings"
	"sync"
	"time"
)

const (
	screeningDefaultCandidateLimit = 40
	screeningMaxCandidateLimit     = 60
	screeningDefaultMinAmountCNY   = 50000000
	screeningMaxHistoryRuns        = 30
)

type ScreeningRequest struct {
	CandidateLimit int      `json:"candidate_limit"`
	MinAmountCNY   *float64 `json:"min_amount_cny,omitempty"`
}

type ScreeningCandidate struct {
	Rank           int                `json:"rank"`
	Stock          Stock              `json:"stock"`
	Price          float64            `json:"price"`
	ChangePct      float64            `json:"change_pct"`
	AmountCNY      float64            `json:"amount_cny"`
	TurnoverPct    *float64           `json:"turnover_pct,omitempty"`
	PERatio        *float64           `json:"pe_ttm,omitempty"`
	PBRatio        *float64           `json:"pb,omitempty"`
	MarketCapCNY   *float64           `json:"market_cap_cny,omitempty"`
	Score          float64            `json:"score"`
	FactorScores   map[string]float64 `json:"factor_scores"`
	FactorCoverage int                `json:"factor_coverage"`
	DataDate       string             `json:"data_date"`
	DailySource    string             `json:"daily_source"`
	Quant          *QuantFactorResult `json:"quant,omitempty"`
	Reasons        []string           `json:"reasons"`
	Risks          []string           `json:"risks"`
}

type ScreeningRun struct {
	ID                  string               `json:"id"`
	Status              string               `json:"status"`
	Stage               string               `json:"stage"`
	CreatedAt           time.Time            `json:"created_at"`
	CompletedAt         *time.Time           `json:"completed_at,omitempty"`
	Universe            string               `json:"universe"`
	Source              string               `json:"source"`
	AsOf                string               `json:"as_of,omitempty"`
	SnapshotCount       int                  `json:"snapshot_count"`
	SupportedCount      int                  `json:"supported_count"`
	FilteredCount       int                  `json:"filtered_count"`
	CandidateLimit      int                  `json:"candidate_limit"`
	ProgressDone        int                  `json:"progress_done"`
	ProgressTotal       int                  `json:"progress_total"`
	EvaluatedCount      int                  `json:"evaluated_count"`
	MissingHistoryCount int                  `json:"missing_history_count"`
	MinAmountCNY        float64              `json:"min_amount_cny"`
	Excluded            map[string]int       `json:"excluded"`
	Candidates          []ScreeningCandidate `json:"candidates"`
	Warnings            []string             `json:"warnings"`
	Error               string               `json:"error,omitempty"`
}

type ScreeningRunSummary struct {
	ID                  string     `json:"id"`
	Status              string     `json:"status"`
	Stage               string     `json:"stage"`
	CreatedAt           time.Time  `json:"created_at"`
	CompletedAt         *time.Time `json:"completed_at,omitempty"`
	AsOf                string     `json:"as_of,omitempty"`
	SnapshotCount       int        `json:"snapshot_count"`
	FilteredCount       int        `json:"filtered_count"`
	EvaluatedCount      int        `json:"evaluated_count"`
	MissingHistoryCount int        `json:"missing_history_count"`
	CandidateLimit      int        `json:"candidate_limit"`
	ProgressDone        int        `json:"progress_done"`
	ProgressTotal       int        `json:"progress_total"`
	Error               string     `json:"error,omitempty"`
}

type screeningSnapshotCandidate struct {
	Stock          Stock
	Price          float64
	ChangePct      float64
	AmountCNY      float64
	TurnoverPct    *float64
	PERatio        *float64
	PBRatio        *float64
	MarketCapCNY   *float64
	LiquidityScore *float64
	ValueScore     *float64
	ActivityScore  *float64
	PreScore       float64
}

type screeningPageResult struct {
	page  int
	total int
	rows  []map[string]json.RawMessage
	err   error
}

type screeningDailyResult struct {
	index  int
	bars   []Bar
	source string
	err    error
}

func screeningSummary(run ScreeningRun) ScreeningRunSummary {
	return ScreeningRunSummary{
		ID: run.ID, Status: run.Status, Stage: run.Stage,
		CreatedAt: run.CreatedAt, CompletedAt: run.CompletedAt, AsOf: run.AsOf,
		SnapshotCount: run.SnapshotCount, FilteredCount: run.FilteredCount,
		EvaluatedCount: run.EvaluatedCount, MissingHistoryCount: run.MissingHistoryCount,
		CandidateLimit: run.CandidateLimit, ProgressDone: run.ProgressDone, ProgressTotal: run.ProgressTotal, Error: run.Error,
	}
}

func saveScreeningRun(db *sql.DB, run ScreeningRun) error {
	if db == nil {
		return errors.New("database unavailable")
	}
	payload, err := json.Marshal(run)
	if err != nil {
		return err
	}
	_, err = db.Exec(
		"INSERT INTO screening_runs(id,created_at,status,payload) VALUES(?,?,?,?) "+
			"ON CONFLICT(id) DO UPDATE SET status=excluded.status,payload=excluded.payload",
		run.ID, run.CreatedAt.Unix(), run.Status, payload,
	)
	if err != nil {
		return err
	}
	_, _ = db.Exec(
		"DELETE FROM screening_runs WHERE id NOT IN "+
			"(SELECT id FROM screening_runs ORDER BY created_at DESC LIMIT ?)",
		screeningMaxHistoryRuns,
	)
	return nil
}

func loadScreeningRun(db *sql.DB, id string) (*ScreeningRun, error) {
	if db == nil {
		return nil, errors.New("database unavailable")
	}
	var payload []byte
	var status string
	if err := db.QueryRow("SELECT payload,status FROM screening_runs WHERE id=?", id).Scan(&payload, &status); err != nil {
		return nil, err
	}
	var run ScreeningRun
	if err := json.Unmarshal(payload, &run); err != nil {
		return nil, err
	}
	run.Status = status
	if run.Candidates == nil {
		run.Candidates = []ScreeningCandidate{}
	}
	if run.Warnings == nil {
		run.Warnings = []string{}
	}
	if run.Excluded == nil {
		run.Excluded = map[string]int{}
	}
	return &run, nil
}

func listScreeningRunSummaries(db *sql.DB, limit int) ([]ScreeningRunSummary, error) {
	if db == nil {
		return nil, errors.New("database unavailable")
	}
	if limit < 1 || limit > screeningMaxHistoryRuns {
		limit = screeningMaxHistoryRuns
	}
	rows, err := db.Query("SELECT payload,status FROM screening_runs ORDER BY created_at DESC LIMIT ?", limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]ScreeningRunSummary, 0, limit)
	for rows.Next() {
		var payload []byte
		var status string
		if err := rows.Scan(&payload, &status); err != nil {
			return nil, err
		}
		var run ScreeningRun
		if err := json.Unmarshal(payload, &run); err != nil {
			return nil, err
		}
		run.Status = status
		out = append(out, screeningSummary(run))
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

func fetchAllAShareRows(parent context.Context) ([]map[string]json.RawMessage, error) {
	ctx, cancel := context.WithTimeout(parent, 45*time.Second)
	defer cancel()

	first, total, err := fetchASharePage(ctx, 1)
	if err != nil {
		return nil, err
	}
	if total <= 0 || total > 8000 || len(first) == 0 {
		return nil, errors.New("全市场首屏分页总数或数据无效")
	}
	pages := (total + allASharePageSize - 1) / allASharePageSize
	pageRows := make([][]map[string]json.RawMessage, pages)
	pageRows[0] = first
	if pages == 1 {
		if len(first) != total {
			return nil, fmt.Errorf("全市场首屏快照不完整：取得 %d/%d", len(first), total)
		}
		if err := validateScreeningRowsIdentity(first); err != nil {
			return nil, err
		}
		return first, nil
	}

	jobs := make(chan int, pages-1)
	results := make(chan screeningPageResult, pages-1)
	for page := 2; page <= pages; page++ {
		jobs <- page
	}
	close(jobs)

	workers := 4
	if pages-1 < workers {
		workers = pages - 1
	}
	var wg sync.WaitGroup
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for page := range jobs {
				attempt, stop := context.WithTimeout(ctx, 8*time.Second)
				rows, pageTotal, pageErr := fetchASharePage(attempt, page)
				stop()
				results <- screeningPageResult{page: page, total: pageTotal, rows: rows, err: pageErr}
			}
		}()
	}
	wg.Wait()
	close(results)

	for result := range results {
		if result.err != nil {
			return nil, fmt.Errorf("全市场第 %d 页获取失败：%w", result.page, result.err)
		}
		if result.total != total {
			return nil, errors.New("全市场分页期间股票总数发生变化")
		}
		pageRows[result.page-1] = result.rows
	}

	all := make([]map[string]json.RawMessage, 0, total)
	for _, rows := range pageRows {
		if len(rows) == 0 {
			return nil, errors.New("全市场快照存在缺失分页")
		}
		all = append(all, rows...)
	}
	if len(all) != total {
		return nil, fmt.Errorf("全市场快照不完整：取得 %d/%d", len(all), total)
	}
	if err := validateScreeningRowsIdentity(all); err != nil {
		return nil, err
	}
	return all, nil
}

func validateScreeningRowsIdentity(rows []map[string]json.RawMessage) error {
	if len(rows) == 0 || len(rows) > 8000 {
		return errors.New("全市场快照数量无效")
	}
	seen := make(map[string]bool, len(rows))
	for _, row := range rows {
		code := strings.TrimSpace(quoteString(row["f12"]))
		name := strings.TrimSpace(quoteString(row["f14"]))
		if len(code) != 6 || name == "" {
			return errors.New("全市场股票代码或名称缺失")
		}
		for _, digit := range code {
			if digit < '0' || digit > '9' {
				return errors.New("全市场包含非数字股票代码")
			}
		}
		if seen[code] {
			return errors.New("全市场股票代码重复，拒绝生成排名")
		}
		seen[code] = true
	}
	return nil
}

func validateScreeningSnapshotTime(rows []map[string]json.RawMessage, now time.Time) (time.Time, error) {
	active := 0
	stamps := make([]time.Time, 0, len(rows))
	for _, row := range rows {
		amount := quoteNumber(row["f6"])
		price := quoteNumber(row["f2"])
		volume := quoteNumber(row["f5"])
		if amount == nil {
			if (price == nil || !positiveFinite(*price)) && (volume == nil || *volume == 0) {
				continue
			}
			return time.Time{}, errors.New("全市场快照存在行情字段缺失")
		}
		if !validSignal(amount) || *amount < 0 {
			return time.Time{}, errors.New("全市场成交额字段无效")
		}
		if *amount == 0 {
			continue
		}
		active++
		stamp := quoteNumber(row["f124"])
		if !validSignal(stamp) || *stamp <= 0 {
			continue
		}
		at := time.Unix(int64(*stamp), 0).In(shanghaiNow().Location())
		if at.After(now.Add(time.Minute)) {
			return time.Time{}, errors.New("全市场行情时间来自未来")
		}
		stamps = append(stamps, at)
	}
	if active == 0 || len(stamps)*10 < active*9 {
		return time.Time{}, errors.New("全市场行情时间戳覆盖不足，拒绝生成排名")
	}
	minAt, maxAt := stamps[0], stamps[0]
	for _, at := range stamps[1:] {
		if at.Before(minAt) {
			minAt = at
		}
		if at.After(maxAt) {
			maxAt = at
		}
	}
	if minAt.Format("2006-01-02") != maxAt.Format("2006-01-02") {
		return time.Time{}, errors.New("全市场快照跨越多个交易日")
	}
	if maxAt.Sub(minAt) > 2*time.Hour {
		return time.Time{}, errors.New("全市场快照时间跨度过大")
	}
	if now.Sub(maxAt) > 7*24*time.Hour {
		return time.Time{}, errors.New("全市场行情快照超过七天未更新")
	}
	return maxAt, nil
}

func screeningSnapshotFromRow(row map[string]json.RawMessage, minAmount float64) (screeningSnapshotCandidate, string) {
	code := strings.TrimSpace(quoteString(row["f12"]))
	name := strings.TrimSpace(quoteString(row["f14"]))
	if !codeRE.MatchString(code) {
		return screeningSnapshotCandidate{}, "unsupported_market"
	}
	if name == "" || strings.Contains(strings.ToUpper(name), "ST") || strings.Contains(name, "退") {
		return screeningSnapshotCandidate{}, "st_or_delisted"
	}
	price := quoteNumber(row["f2"])
	preClose := quoteNumber(row["f18"])
	amount := quoteNumber(row["f6"])
	if amount == nil || !validSignal(amount) || *amount <= 0 {
		return screeningSnapshotCandidate{}, "no_trade_or_invalid_amount"
	}
	if *amount < minAmount {
		return screeningSnapshotCandidate{}, "low_liquidity"
	}
	if !positiveFinitePtr(price) || !positiveFinitePtr(preClose) {
		return screeningSnapshotCandidate{}, "invalid_quote"
	}
	change := quoteNumber(row["f3"])
	if !validSignal(change) {
		v := (*price / *preClose - 1) * 100
		if !quantFinite(v) {
			return screeningSnapshotCandidate{}, "invalid_quote"
		}
		change = &v
	}
	turnover := quoteNumber(row["f8"])
	if !validSignal(turnover) || *turnover < 0 || *turnover > 100 {
		turnover = nil
	}
	pe := quoteNumber(row["f9"])
	if !validSignal(pe) || *pe <= 0 || *pe >= 500 {
		pe = nil
	}
	pb := quoteNumber(row["f23"])
	if !validSignal(pb) || *pb <= 0 || *pb >= 50 {
		pb = nil
	}
	marketCap := quoteNumber(row["f20"])
	if !positiveFinitePtr(marketCap) {
		marketCap = nil
	}
	return screeningSnapshotCandidate{
		Stock: Stock{Code: code, Name: name}, Price: *price, ChangePct: *change,
		AmountCNY: *amount, TurnoverPct: turnover, PERatio: pe, PBRatio: pb,
		MarketCapCNY: marketCap,
	}, ""
}

func positiveFinitePtr(v *float64) bool {
	return v != nil && positiveFinite(*v)
}

func screeningPercentileScores(items []screeningSnapshotCandidate, value func(screeningSnapshotCandidate) *float64, higherIsBetter bool) map[string]float64 {
	type entry struct {
		code  string
		value float64
	}
	entries := make([]entry, 0, len(items))
	for _, item := range items {
		v := value(item)
		if validSignal(v) {
			entries = append(entries, entry{code: item.Stock.Code, value: *v})
		}
	}
	sort.Slice(entries, func(i, j int) bool {
		if entries[i].value == entries[j].value {
			return entries[i].code < entries[j].code
		}
		return entries[i].value < entries[j].value
	})
	out := make(map[string]float64, len(entries))
	if len(entries) == 1 {
		out[entries[0].code] = 50
		return out
	}
	for start := 0; start < len(entries); {
		end := start + 1
		for end < len(entries) && entries[end].value == entries[start].value {
			end++
		}
		averageRank := (float64(start) + float64(end-1)) / 2
		score := averageRank / float64(len(entries)-1) * 100
		if !higherIsBetter {
			score = 100 - score
		}
		for i := start; i < end; i++ {
			out[entries[i].code] = score
		}
		start = end
	}
	return out
}

func screeningActivityScore(turnover *float64) *float64 {
	if !validSignal(turnover) || *turnover < 0 || *turnover > 100 {
		return nil
	}
	score := math.Max(0, math.Min(100, 100-math.Abs(*turnover-4)*10))
	return &score
}

func screeningWeightedScore(scores, weights map[string]float64) float64 {
	keys := make([]string, 0, len(scores))
	for key := range scores {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	total, weightTotal := 0.0, 0.0
	for _, key := range keys {
		score := scores[key]
		weight, ok := weights[key]
		if !ok || weight <= 0 || !quantFinite(score) {
			continue
		}
		total += math.Max(0, math.Min(100, score)) * weight
		weightTotal += weight
	}
	if weightTotal <= 0 {
		return 0
	}
	return total / weightTotal
}

func screeningPreScore(item screeningSnapshotCandidate) float64 {
	scores := map[string]float64{}
	if item.LiquidityScore != nil {
		scores["liquidity"] = *item.LiquidityScore
	}
	if item.ValueScore != nil {
		scores["value"] = *item.ValueScore
	}
	if item.ActivityScore != nil {
		scores["activity"] = *item.ActivityScore
	}
	return screeningWeightedScore(scores, map[string]float64{
		"liquidity": 0.60, "value": 0.25, "activity": 0.15,
	})
}

func screeningMomentumScore(q *QuantFactorResult) *float64 {
	if q == nil {
		return nil
	}
	values := make([]float64, 0, 2)
	weights := make([]float64, 0, 2)
	if validSignal(q.ROC20Pct) {
		values = append(values, math.Max(0, math.Min(100, 50+*q.ROC20Pct*1.5)))
		weights = append(weights, 0.7)
	}
	if validSignal(q.ROC60Pct) {
		values = append(values, math.Max(0, math.Min(100, 50+*q.ROC60Pct*0.8)))
		weights = append(weights, 0.3)
	}
	if len(values) == 0 {
		return nil
	}
	total, weightTotal := 0.0, 0.0
	for i, value := range values {
		total += value * weights[i]
		weightTotal += weights[i]
	}
	score := total / weightTotal
	return &score
}

func buildScreeningCandidate(item screeningSnapshotCandidate, source string, q *QuantFactorResult, dataWarning string) ScreeningCandidate {
	scores := map[string]float64{
		"technical": float64(q.QuantCompositeScore),
	}
	if item.LiquidityScore != nil {
		scores["liquidity"] = *item.LiquidityScore
	}
	if item.ValueScore != nil {
		scores["value"] = *item.ValueScore
	}
	if item.ActivityScore != nil {
		scores["activity"] = *item.ActivityScore
	}
	if momentum := screeningMomentumScore(q); momentum != nil {
		scores["momentum"] = *momentum
	}
	score := screeningWeightedScore(scores, map[string]float64{
		"technical": 0.40, "momentum": 0.25, "liquidity": 0.20,
		"value": 0.10, "activity": 0.05,
	})
	reasons := make([]string, 0, 6)
	risks := make([]string, 0, 6)
	if q.QuantCompositeScore >= 65 {
		reasons = append(reasons, "量化技术因子得分较高")
	}
	if q.ROC20Pct != nil && *q.ROC20Pct > 5 {
		reasons = append(reasons, fmt.Sprintf("20 日动量 %+0.1f%%", *q.ROC20Pct))
	}
	if item.LiquidityScore != nil && *item.LiquidityScore >= 80 {
		reasons = append(reasons, "成交额处于全市场高分位")
	}
	if item.ValueScore != nil && *item.ValueScore >= 75 {
		reasons = append(reasons, "估值因子相对占优")
	}
	if item.ActivityScore != nil && *item.ActivityScore >= 75 {
		reasons = append(reasons, "换手活跃度处于适中区间")
	}
	for _, signal := range q.FactorSignals {
		if len(reasons) >= 6 {
			break
		}
		appendScreeningUnique(&reasons, signal)
	}
	if q.ATRPercent >= 6 {
		risks = append(risks, "ATR 波动率偏高")
	}
	if q.MaxDrawdown60Pct != nil && *q.MaxDrawdown60Pct <= -20 {
		risks = append(risks, "近 60 日最大回撤超过 20%")
	}
	if q.QuantRegime == "trending_bearish" {
		risks = append(risks, "技术状态偏空")
	}
	if item.TurnoverPct != nil && *item.TurnoverPct >= 15 {
		risks = append(risks, "换手率过高，注意短线波动")
	}
	if q.ROC60Pct == nil {
		risks = append(risks, "历史日线不足 61 根，60 日动量不可用")
	}
	if dataWarning != "" {
		risks = append(risks, dataWarning)
	}
	if len(scores) < 4 {
		risks = append(risks, "可用因子少于 4 项，综合分覆盖不完整")
	}
	if len(reasons) == 0 {
		reasons = append(reasons, "通过基础流动性与数据质量筛选，技术信号中性")
	}
	return ScreeningCandidate{
		Stock: item.Stock, Price: item.Price, ChangePct: item.ChangePct,
		AmountCNY: item.AmountCNY, TurnoverPct: item.TurnoverPct,
		PERatio: item.PERatio, PBRatio: item.PBRatio, MarketCapCNY: item.MarketCapCNY,
		Score: score, FactorScores: scores, FactorCoverage: len(scores),
		DataDate: q.DataDate, DailySource: source, Quant: q,
		Reasons: reasons, Risks: risks,
	}
}

func appendScreeningUnique(items *[]string, value string) {
	value = strings.TrimSpace(value)
	if value == "" {
		return
	}
	for _, existing := range *items {
		if existing == value {
			return
		}
	}
	*items = append(*items, value)
}

func (a *App) screeningAPI(w http.ResponseWriter, r *http.Request) {
	switch {
	case r.Method == http.MethodGet && r.URL.Path == "/api/screening":
		a.mu.Lock()
		busy := a.screeningBusy
		a.mu.Unlock()
		history, err := listScreeningRunSummaries(a.db, 20)
		if err != nil {
			fail(w, http.StatusInternalServerError, "读取选股历史失败")
			return
		}
		var latest *ScreeningRun
		if len(history) > 0 {
			latest, err = loadScreeningRun(a.db, history[0].ID)
			if err != nil {
				fail(w, http.StatusInternalServerError, "读取最近选股结果失败")
				return
			}
		}
		write(w, http.StatusOK, map[string]any{"busy": busy, "latest": latest, "history": history})
	case r.Method == http.MethodGet && r.URL.Path == "/api/screening/runs":
		history, err := listScreeningRunSummaries(a.db, 20)
		if err != nil {
			fail(w, http.StatusInternalServerError, "读取选股历史失败")
			return
		}
		write(w, http.StatusOK, history)
	case r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/api/screening/runs/"):
		id := strings.TrimPrefix(r.URL.Path, "/api/screening/runs/")
		if id == "" || strings.Contains(id, "/") {
			fail(w, http.StatusBadRequest, "无效选股任务编号")
			return
		}
		run, err := loadScreeningRun(a.db, id)
		if errors.Is(err, sql.ErrNoRows) {
			fail(w, http.StatusNotFound, "选股任务不存在")
			return
		}
		if err != nil {
			fail(w, http.StatusInternalServerError, "读取选股任务失败")
			return
		}
		write(w, http.StatusOK, run)
	case r.Method == http.MethodPost && r.URL.Path == "/api/screening/run":
		a.startScreening(w, r)
	case r.Method == http.MethodPost && r.URL.Path == "/api/screening/promote":
		a.promoteScreeningCandidates(w, r)
	default:
		fail(w, http.StatusNotFound, "选股接口不存在")
	}
}

func (a *App) startScreening(w http.ResponseWriter, r *http.Request) {
	var input ScreeningRequest
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&input); err != nil {
		fail(w, http.StatusBadRequest, "无效选股请求")
		return
	}
	if input.CandidateLimit == 0 {
		input.CandidateLimit = screeningDefaultCandidateLimit
	}
	if input.CandidateLimit < 5 || input.CandidateLimit > screeningMaxCandidateLimit {
		fail(w, http.StatusBadRequest, "二阶段评分数量必须为 5 至 60")
		return
	}
	minAmount := float64(screeningDefaultMinAmountCNY)
	if input.MinAmountCNY != nil {
		if !validSignal(input.MinAmountCNY) || *input.MinAmountCNY < 0 || *input.MinAmountCNY > 1e12 {
			fail(w, http.StatusBadRequest, "最低成交额必须为 0 至 1 万亿元")
			return
		}
		minAmount = *input.MinAmountCNY
	}
	now := shanghaiNow()
	run := ScreeningRun{
		ID: fmt.Sprintf("screen-%d", now.UnixNano()), Status: "queued", Stage: "queued",
		CreatedAt: now, Universe: "沪深 A 股（全 A 股快照，当前技术评分仅覆盖系统支持的沪深代码）",
		Source: "东方财富全 A 股分页快照 + 前复权日线容灾",
		CandidateLimit: input.CandidateLimit, MinAmountCNY: minAmount,
		Excluded: map[string]int{}, Candidates: []ScreeningCandidate{}, Warnings: []string{},
	}
	a.mu.Lock()
	if a.busy || a.screeningBusy {
		a.mu.Unlock()
		fail(w, http.StatusConflict, "已有分析或选股任务运行中")
		return
	}
	a.screeningBusy = true
	a.mu.Unlock()
	if err := saveScreeningRun(a.db, run); err != nil {
		a.mu.Lock()
		a.screeningBusy = false
		a.mu.Unlock()
		fail(w, http.StatusInternalServerError, "选股任务保存失败")
		return
	}
	go a.runScreening(run)
	write(w, http.StatusAccepted, map[string]any{"accepted": true, "run_id": run.ID})
}

func (a *App) runScreening(run ScreeningRun) {
	defer func() {
		if recovered := recover(); recovered != nil {
			now := shanghaiNow()
			run.Status, run.Stage = "failed", "failed"
			run.Error = "选股任务发生内部错误"
			run.CompletedAt = &now
			_ = saveScreeningRun(a.db, run)
			log.Printf("screening task panic: %v", recovered)
		}
		a.mu.Lock()
		a.screeningBusy = false
		a.mu.Unlock()
	}()

	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Minute)
	defer cancel()
	persist := func() {
		if err := saveScreeningRun(a.db, run); err != nil {
			log.Printf("persist screening run %s: %v", run.ID, err)
		}
	}
	failRun := func(err error) {
		now := shanghaiNow()
		run.Status, run.Stage = "failed", "failed"
		run.Error = err.Error()
		run.CompletedAt = &now
		persist()
	}

	run.Status, run.Stage = "running", "snapshot"
	persist()
	rows, err := fetchAllAShareRows(ctx)
	if err != nil {
		failRun(err)
		return
	}
	run.SnapshotCount = len(rows)
	snapshotAt, err := validateScreeningSnapshotTime(rows, shanghaiNow())
	if err != nil {
		failRun(err)
		return
	}
	run.AsOf = snapshotAt.Format(time.RFC3339)
	snapshotDate := snapshotAt.Format("2006-01-02")
	now := shanghaiNow()
	if snapshotDate < expectedCompletedDay(now, a.calendar) {
		failRun(errors.New("全市场快照未覆盖最新已完成交易日"))
		return
	}
	if tradingSession(now) && now.Sub(snapshotAt) > 20*time.Minute {
		failRun(errors.New("交易时段内全市场快照超过 20 分钟未更新"))
		return
	}
	run.Stage = "hard_filter"
	persist()

	eligible := make([]screeningSnapshotCandidate, 0, len(rows))
	for _, row := range rows {
		code := strings.TrimSpace(quoteString(row["f12"]))
		if !codeRE.MatchString(code) {
			run.Excluded["unsupported_market"]++
			continue
		}
		run.SupportedCount++
		candidate, reason := screeningSnapshotFromRow(row, run.MinAmountCNY)
		if reason != "" {
			run.Excluded[reason]++
			continue
		}
		eligible = append(eligible, candidate)
	}
	run.FilteredCount = len(eligible)
	if len(eligible) == 0 {
		appendScreeningUnique(&run.Warnings, "没有股票通过当前硬过滤条件；可降低最低成交额后重试")
		now := shanghaiNow()
		run.Status, run.Stage = "completed", "completed"
		run.CompletedAt = &now
		persist()
		return
	}
	liquidity := screeningPercentileScores(eligible, func(v screeningSnapshotCandidate) *float64 {
		return &v.AmountCNY
	}, true)
	peScores := screeningPercentileScores(eligible, func(v screeningSnapshotCandidate) *float64 {
		return v.PERatio
	}, false)
	pbScores := screeningPercentileScores(eligible, func(v screeningSnapshotCandidate) *float64 {
		return v.PBRatio
	}, false)
	for i := range eligible {
		item := &eligible[i]
		if score, ok := liquidity[item.Stock.Code]; ok {
			item.LiquidityScore = &score
		}
		pe, hasPE := peScores[item.Stock.Code]
		pb, hasPB := pbScores[item.Stock.Code]
		switch {
		case hasPE && hasPB:
			score := (pe + pb) / 2
			item.ValueScore = &score
		case hasPE:
			score := pe
			item.ValueScore = &score
		case hasPB:
			score := pb
			item.ValueScore = &score
		}
		item.ActivityScore = screeningActivityScore(item.TurnoverPct)
		item.PreScore = screeningPreScore(*item)
	}
	sort.Slice(eligible, func(i, j int) bool {
		if eligible[i].PreScore != eligible[j].PreScore {
			return eligible[i].PreScore > eligible[j].PreScore
		}
		if eligible[i].AmountCNY != eligible[j].AmountCNY {
			return eligible[i].AmountCNY > eligible[j].AmountCNY
		}
		return eligible[i].Stock.Code < eligible[j].Stock.Code
	})
	if len(eligible) > run.CandidateLimit {
		eligible = eligible[:run.CandidateLimit]
	}
	run.Stage = "daily_factors"
	run.ProgressDone, run.ProgressTotal = 0, len(eligible)
	if run.Excluded["unsupported_market"] > 0 {
		appendScreeningUnique(&run.Warnings, fmt.Sprintf("有 %d 只非沪深代码未进入日线评分；当前版本暂不对北交所证券排名", run.Excluded["unsupported_market"]))
	}
	persist()

	jobs := make(chan int, len(eligible))
	results := make(chan screeningDailyResult, len(eligible))
	for i := range eligible {
		jobs <- i
	}
	close(jobs)
	workers := 4
	if len(eligible) < workers {
		workers = len(eligible)
	}
	var wg sync.WaitGroup
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for index := range jobs {
				attempt, stop := context.WithTimeout(ctx, 18*time.Second)
				bars, source, fetchErr := fetchBars(attempt, eligible[index].Stock.Code)
				stop()
				results <- screeningDailyResult{index: index, bars: bars, source: source, err: fetchErr}
			}
		}()
	}
	go func() {
		wg.Wait()
		close(results)
	}()

	evaluated := make([]ScreeningCandidate, 0, len(eligible))
	for result := range results {
		run.ProgressDone++
		if result.err != nil {
			run.MissingHistoryCount++
			run.Excluded["daily_history_unavailable"]++
		} else {
			q := buildQuantFactors(result.bars, eligible[result.index].Stock.Code, result.source)
			if q == nil || !q.SufficientData || q.DataDate == "" {
				run.MissingHistoryCount++
				run.Excluded["daily_history_insufficient"]++
			} else if q.DataDate > snapshotDate {
				run.MissingHistoryCount++
				run.Excluded["daily_history_future_date"]++
			} else {
				warning := dailyDataWarning(result.bars, shanghaiNow(), a.calendar)
				candidate := buildScreeningCandidate(eligible[result.index], result.source, q, warning)
				evaluated = append(evaluated, candidate)
			}
		}
		run.EvaluatedCount = len(evaluated)
		if run.ProgressDone%5 == 0 || run.ProgressDone == run.ProgressTotal {
			persist()
		}
	}
	if ctx.Err() != nil {
		failRun(errors.New("选股任务超时，未完成全部候选日线评分"))
		return
	}
	sort.Slice(evaluated, func(i, j int) bool {
		if evaluated[i].Score != evaluated[j].Score {
			return evaluated[i].Score > evaluated[j].Score
		}
		if evaluated[i].AmountCNY != evaluated[j].AmountCNY {
			return evaluated[i].AmountCNY > evaluated[j].AmountCNY
		}
		return evaluated[i].Stock.Code < evaluated[j].Stock.Code
	})
	for i := range evaluated {
		evaluated[i].Rank = i + 1
	}
	run.Candidates = evaluated
	run.EvaluatedCount = len(evaluated)
	if run.MissingHistoryCount > 0 {
		appendScreeningUnique(&run.Warnings, fmt.Sprintf("%d 只候选未取得足够有效日线，已从最终排名排除", run.MissingHistoryCount))
	}
	if len(run.Candidates) == 0 {
		appendScreeningUnique(&run.Warnings, "没有候选取得足够的有效日线，未生成排名")
	}
	now = shanghaiNow()
	run.Status, run.Stage = "completed", "completed"
	run.CompletedAt = &now
	persist()
}

func (a *App) promoteScreeningCandidates(w http.ResponseWriter, r *http.Request) {
	var input struct {
		RunID string   `json:"run_id"`
		Codes []string `json:"codes"`
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&input); err != nil || strings.TrimSpace(input.RunID) == "" || len(input.Codes) == 0 || len(input.Codes) > 30 {
		fail(w, http.StatusBadRequest, "请选择 1 至 30 只候选股票")
		return
	}
	run, err := loadScreeningRun(a.db, input.RunID)
	if errors.Is(err, sql.ErrNoRows) {
		fail(w, http.StatusNotFound, "选股任务不存在")
		return
	}
	if err != nil {
		fail(w, http.StatusInternalServerError, "读取选股任务失败")
		return
	}
	allowed := make(map[string]Stock, len(run.Candidates))
	for _, candidate := range run.Candidates {
		allowed[candidate.Stock.Code] = candidate.Stock
	}
	selected := make([]Stock, 0, len(input.Codes))
	seen := map[string]bool{}
	for _, code := range input.Codes {
		code = strings.TrimSpace(code)
		if seen[code] {
			continue
		}
		seen[code] = true
		stock, ok := allowed[code]
		if !ok {
			fail(w, http.StatusBadRequest, "只能晋升本次选股结果中的候选")
			return
		}
		selected = append(selected, stock)
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	old := append([]Stock(nil), a.state.Stocks...)
	present := make(map[string]bool, len(old))
	for _, stock := range old {
		present[stock.Code] = true
	}
	added := make([]Stock, 0, len(selected))
	existing := make([]string, 0, len(selected))
	for _, stock := range selected {
		if present[stock.Code] {
			existing = append(existing, stock.Code)
			continue
		}
		added = append(added, stock)
		present[stock.Code] = true
	}
	if len(old)+len(added) > 30 {
		fail(w, http.StatusBadRequest, "自选股最多 30 只，请先移除部分自选股")
		return
	}
	a.state.Stocks = append(a.state.Stocks, added...)
	if err := a.save(); err != nil {
		a.state.Stocks = old
		fail(w, http.StatusInternalServerError, "保存自选股失败")
		return
	}
	write(w, http.StatusOK, map[string]any{"added": added, "already_present": existing, "total": len(a.state.Stocks)})
}
