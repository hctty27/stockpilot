package main

import (
	"fmt"
	"math"
	"strings"
	"time"
)

type TradingCheck struct {
	Key string `json:"key"`
	Label string `json:"label"`
	Status string `json:"status"`
	Detail string `json:"detail"`
}

type TradingChecklist struct {
	Version string `json:"version"`
	Date string `json:"date"`
	Items []TradingCheck `json:"items"`
	Counts map[string]int `json:"counts"`
}

func buildTradingChecklist(r Report,d *DecisionDashboard)*TradingChecklist{
	if d==nil{return nil}
	c:=&TradingChecklist{Version:"discipline-v1",Date:d.Date,Items:[]TradingCheck{},Counts:map[string]int{"pass":0,"watch":0,"fail":0,"unknown":0}}
	add:=func(key,label,status,detail string){c.Items=append(c.Items,TradingCheck{key,label,status,detail});c.Counts[status]++}
	t:=d.Technical
	switch{
	case t==nil||t.MAAlignment=="":add("trend","多头排列","unknown","均线数据不足")
	case t.MAAlignment=="多头排列":add("trend","多头排列","pass","MA5 > MA10 > MA20")
	default:add("trend","多头排列","fail",t.MAAlignment+"，不满足严格多头条件")
	}
	switch{
	case t==nil||t.ChaseRisk==nil||!validSignal(t.BiasMA5Pct):add("chase","不追高","unknown","MA5乖离率不足")
	case *t.ChaseRisk:add("chase","不追高","fail",fmt.Sprintf("MA5正乖离 %.2f%%，超过固定5%%阈值",*t.BiasMA5Pct))
	default:add("chase","不追高","pass",fmt.Sprintf("MA5乖离 %.2f%%，未触发固定5%%正乖离阈值；不代表趋势安全",*t.BiasMA5Pct))
	}
	switch{
	case t==nil||!validSignal(t.DailyVolumeRatio)||*t.DailyVolumeRatio<0||len(r.Bars)<2||!positiveFinite(r.Bars[len(r.Bars)-2].Close)||!positiveFinite(r.Bars[len(r.Bars)-1].Close):add("volume","量价观察","unknown","日线放量倍数或价格数据不足")
	default:
		v:=*t.DailyVolumeRatio
		down:=r.Bars[len(r.Bars)-1].Close<r.Bars[len(r.Bars)-2].Close
		if down&&v>=1.5{add("volume","量价观察","watch",fmt.Sprintf("日线下跌且成交量为前5根均量的 %.2f 倍，关注放量下跌；日线可能未收盘",v))}else{add("volume","量价观察","watch",fmt.Sprintf("日线放量倍数 %.2f；需结合趋势及日线是否收盘判断，不自动确认缩量回踩",v))}
	}
	switch{
	case math.IsNaN(d.ATRPercent)||math.IsInf(d.ATRPercent,0)||!positiveFinite(d.ATR14)||d.ATRPercent<=0:add("volatility","波动控制","unknown","ATR数据不足")
	case d.ATRPercent>=5:add("volatility","波动控制","fail",fmt.Sprintf("ATR14/收盘价 %.2f%%，达到5%%高波动阈值",d.ATRPercent))
	case d.ATRPercent>=3:add("volatility","波动控制","watch",fmt.Sprintf("ATR14/收盘价 %.2f%%，达到3%%较高波动阈值",d.ATRPercent))
	default:add("volatility","波动控制","pass",fmt.Sprintf("ATR14/收盘价 %.2f%%，低于3%%阈值，不代表整体低风险",d.ATRPercent))
	}
	if d.Levels==nil{add("reward_risk","参考收益风险比","unknown","未计算参考场景")}else if len(d.Levels.Scenarios)==0{add("reward_risk","参考收益风险比","unknown","没有有效回踩场景，无法计算")}else{
		best:=0.0
		for _,s:=range d.Levels.Scenarios{if positiveFinite(s.RewardRiskRatio){best=math.Max(best,s.RewardRiskRatio)}}
		switch{case best==0:add("reward_risk","参考收益风险比","unknown","有效收益风险比不足")
		case best>=2:add("reward_risk","参考收益风险比","pass",fmt.Sprintf("至少一个历史假设场景达到2:1（最高 %.2f:1），不代表当前可以成交",best))
		default:add("reward_risk","参考收益风险比","fail",fmt.Sprintf("历史假设场景最高 %.2f:1，低于固定2:1阈值",best))}
	}
	chips:=d.Chips
	if chips==nil||chips.Date!=d.Date||math.IsNaN(chips.SeedResidualPct)||math.IsInf(chips.SeedResidualPct,0)||chips.SeedResidualPct<0||chips.SeedResidualPct>100{add("chips","筹码成本观察","unknown","缺少同日有效筹码估算")}else{
		add("chips","筹码成本观察","watch",fmt.Sprintf("估算初始残留权重 %.2f%%；成本分布为模型结果，不能证明真实持仓或支撑压力",chips.SeedResidualPct))
	}
	if r.Company==nil||len(r.Company.Financials)==0||!validSignal(r.Company.Financials[0].NetProfit){add("profit","最新报告期归母净利润","unknown","最新财务数据不足")}else{
		f:=r.Company.Financials[0]
		switch{case *f.NetProfit<0:add("profit","最新报告期归母净利润","fail",f.Period+" 归母净利润为负")
		case *f.NetProfit==0:add("profit","最新报告期归母净利润","watch",f.Period+" 归母净利润为零")
		default:add("profit","最新报告期归母净利润","pass",f.Period+" 归母净利润为正；不代表未来业绩或估值合理")}
	}
	if r.Market==nil||len(r.Market.Flows)==0{add("flow","主力资金观察","unknown","未取得资金流")}else{
		last:=r.Market.Flows[len(r.Market.Flows)-1]
		if last.Date!=d.Date||math.IsNaN(last.Main)||math.IsInf(last.Main,0){add("flow","主力资金观察","unknown","资金流日期与日线不一致或数值无效")}else{
			add("flow","主力资金观察","watch",fmt.Sprintf("%s 供应商估算净流入 %.2f 万元，不等于真实机构持仓变化",last.Date,last.Main/10000))
		}
	}
	status,detail:=checkNewsFreshness(r)
	add("news","新闻时效与风险核查",status,detail)
	if r.Company==nil||len(r.Company.Announcements)==0{add("announcement","公告风险核查","unknown","未取得公告索引，不代表没有公告风险")}else{
		detail:=fmt.Sprintf("取得 %d 条公告索引，需核查原文及重大事项，不能自动排除风险",len(r.Company.Announcements))
		if d.Notices!=nil{detail+=fmt.Sprintf("；其中 %d 条标题触发优先核查",d.Notices.PriorityCount)}
		add("announcement","公告风险核查","watch",detail)
	}
	return c
}

func checkNewsFreshness(r Report)(string,string){
	if len(r.News)==0{return "unknown","未取得新闻检索结果，不代表没有风险"}
	if r.Created.IsZero(){return "unknown","报告创建时间缺失，无法判断新闻时效"}
	loc:=time.FixedZone("CST",8*3600)
	now:=r.Created.In(loc)
	today:=time.Date(now.Year(),now.Month(),now.Day(),0,0,0,0,loc)
	recent,older,unknown:=0,0,0
	for _,n:=range r.News{
		s:=strings.TrimSpace(n.Date)
		var day time.Time
		if parsed,err:=time.Parse(time.RFC3339,s);err==nil{
			local:=parsed.In(loc)
			day=time.Date(local.Year(),local.Month(),local.Day(),0,0,0,0,loc)
			if parsed.After(r.Created){unknown++;continue}
		}else if parsed,err:=time.ParseInLocation("2006-01-02",s,loc);err==nil{day=parsed}else{unknown++;continue}
		if day.After(today){unknown++;continue}
		if !day.Before(today.AddDate(0,0,-3)){recent++}else{older++}
	}
	detail:=fmt.Sprintf("近3日（含当日及前3个日历日）%d 条，较早 %d 条，日期未知或未来 %d 条；供应商日期可能是更新时间，需核查原文",recent,older,unknown)
	if recent==0&&older==0{return "unknown",detail}
	return "watch",detail
}
