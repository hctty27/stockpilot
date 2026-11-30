package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"strings"
	"sync"
	"time"
)

// enqueueLocked persists the complete batch before starting any work.
// Caller holds a.mu. Failed writes leave state unchanged.
func (a *App) enqueueLocked(stocks []Stock, scheduledDay string) error {
	if a.busy { return errors.New("已有任务运行中") }
	if len(stocks)==0 { return errors.New("请选择自选股") }
	old := a.state
	now := time.Now()
	jobs := make([]Report,0,len(stocks))
	for i, stock := range stocks {
		jobs=append(jobs,Report{ID:fmt.Sprintf("%d-%d",now.UnixNano(),i),Stock:stock,Created:now,Status:"queued"})
	}
	a.state.Reports=append(append([]Report(nil),jobs...),old.Reports...)
	if len(a.state.Reports)>100 { a.state.Reports=a.state.Reports[:100] }
	if scheduledDay!="" { a.state.LastScheduled=scheduledDay }
	if e:=a.save();e!=nil { a.state=old;return e }
	a.busy=true
	go a.run(jobs)
	return nil
}
func (a *App) updateReport(r Report) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	for i := range a.state.Reports {
		if a.state.Reports[i].ID==r.ID {
			old:=a.state.Reports[i]
			a.state.Reports[i]=r
			if e:=a.save();e!=nil { a.state.Reports[i]=old;return e }
			return nil
		}
	}
	return errors.New("任务不存在")
}
func (a *App) run(jobs []Report) {
	defer func(){a.mu.Lock();a.busy=false;a.mu.Unlock()}()
	for _, r := range jobs {
		a.mu.Lock()
		runtime:=a.runtimeLocked()
		a.mu.Unlock()
		r.Status="running"
		if e:=a.updateReport(r);e!=nil { log.Print("start report: ",e);continue }
		ctx,cancel:=context.WithTimeout(context.Background(),3*time.Minute)
		var e error
		r.Bars,r.Source,e=fetchBars(ctx,r.Stock.Code)
		if e==nil {
			r.Indicators=calc(r.Bars)
			dailyWarning:=dailyDataWarning(r.Bars,shanghaiNow(),a.calendar)
			if dailyWarning!=""{r.Warning=appendWarning(r.Warning,dailyWarning)}
			var market *MarketContext;var company *CompanyContext;var news []News;var newsErr,chipErr error;var chips *ChipDistribution
			var wg sync.WaitGroup;wg.Add(4)
			go func(){defer wg.Done();market=collectMarketContext(ctx,r.Stock.Code,r.Bars[len(r.Bars)-1].Date)}()
			go func(){defer wg.Done();company=collectCompanyContext(ctx,r.Stock.Code)}()
			go func(){defer wg.Done();news,_,newsErr=searchNews(ctx,r.Stock,runtime)}()
			go func(){defer wg.Done();chipCtx,stop:=context.WithTimeout(ctx,8*time.Second);defer stop();chips,chipErr=fetchChipDistribution(chipCtx,r.Stock.Code,r.Bars[len(r.Bars)-1])}()
			wg.Wait()
			r.Market,r.Company,r.News=market,company,news
			for _,w:=range r.Company.Warnings {r.Warning=appendWarning(r.Warning,w)}
			for _,w:=range r.Market.Warnings {r.Warning=appendWarning(r.Warning,w)}
			if newsErr!=nil {r.Warning=appendWarning(r.Warning,newsErr.Error())}
			a.mu.Lock()
			cfg:=a.aiConfigLocked()
			position,hasPosition:=a.state.Positions[r.Stock.Code]
			a.mu.Unlock()
			if hasPosition&&position.IncludeInAI{r.Position=positionSnapshot(position,r.Market)}
			r.Decision=buildDecision(r)
			if r.Decision!=nil {
				if chipErr!=nil {r.Warning=appendWarning(r.Warning,"筹码数据不可用："+chipErr.Error())} else {r.Decision.Chips=chips;if chips!=nil&&chips.Warning!=""{r.Warning=appendWarning(r.Warning,chips.Warning)}}
				r.Decision.Checklist=buildTradingChecklist(r,r.Decision)
				r.Decision.Strategies=buildStrategySnapshot(r,r.Decision,shanghaiNow(),a.calendar)
			}
			r.Model=cfg.Model
			if cfg.effectiveAgentMode()!="single"&&r.Decision!=nil&&cfg.validate()==nil {r.Decision.Agents=runAgentReview(ctx,r,cfg,callReviewAgent)}
			r.Analysis,e=analyze(ctx,r,cfg)
			if e==nil {r.Research=parseResearch(r.Analysis)}
   if r.Decision!=nil&&r.Decision.Agents!=nil{
    trace:=r.Decision.Agents
    if e!=nil||r.Research==nil{
     if e==nil{e=errors.New("多Agent综合模型未返回有效结构化报告")}
     r.Analysis="";finishAgentDecision(nil,trace,false)
    }else{
     stale:=r.Bars[len(r.Bars)-1].Date!=expectedCompletedDay(shanghaiNow(),a.calendar)
     finishAgentDecision(r.Research,trace,stale)
    }
   }else if r.Research!=nil&&r.Bars[len(r.Bars)-1].Date<expectedCompletedDay(shanghaiNow(),a.calendar){
    r.Research.Forecast5D="uncertain";r.Research.Limitations=appendWarning(r.Research.Limitations,"最新日线过旧，方向假设已标记为不确定")
   }
   if e==nil{if r.Research!=nil{r.Analysis=r.Research.text()}else{r.Warning=appendWarning(r.Warning,"模型未返回有效结构化报告，已保留原文")}}
		}
		cancel()
		if e!=nil {r.Status="failed";r.Error=e.Error()} else {r.Status="done";completed:=time.Now();r.CompletedAt=&completed}
		// Save the completed report before sending external notifications.
		if e=a.updateReport(r);e!=nil {log.Print("save report: ",e);continue}
		if r.Status=="done" {
			if e=notify(r,runtime);e!=nil {
				r.Warning=strings.TrimSpace(r.Warning+"；Telegram 推送失败")
				if e=a.updateReport(r);e!=nil {log.Print("save notification status: ",e)}
			}
		}
	}
}

func (a *App) schedule() {
	lastYear:=shanghaiNow().Year()
	t := time.NewTicker(30 * time.Second)
	defer t.Stop()
	for range t.C {
		now := shanghaiNow()
		if now.Year()!=lastYear{lastYear=now.Year();if !a.calendar.verified(lastYear){log.Print("warning: market calendar unverified for ",lastYear)}}
		day := now.Format("2006-01-02")
		if !a.calendar.isTradingDay(now) {
			continue
		}
		a.mu.Lock()
		cfg:=a.runtimeLocked()
		if scheduledDue(now,cfg,a.state.LastScheduled,a.busy,len(a.state.Stocks)) {
			if e:=a.enqueueLocked(append([]Stock(nil),a.state.Stocks...),day);e!=nil {log.Print("schedule enqueue: ",e)}
		}
		a.mu.Unlock()
	}
}

 // Catch up only within the same trading date, never replay missed past days.
func scheduledDue(now time.Time,c RuntimeConfig,last string,busy bool,stocks int)bool{
 if busy||stocks<=0||!c.ScheduleEnabled||last==now.Format("2006-01-02"){return false}
 t,e:=time.Parse("15:04",c.ScheduleTime)
 return e==nil&&t.Format("15:04")==c.ScheduleTime&&now.Format("15:04")>=c.ScheduleTime
}
