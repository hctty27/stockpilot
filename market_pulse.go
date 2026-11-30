package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/url"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
)

type BoardPulse struct {
	Code string `json:"code"`
	Name string `json:"name"`
	Change *float64 `json:"change_pct"`
	Amount *float64 `json:"amount_cny,omitempty"`
	MainNet *float64 `json:"main_net_cny,omitempty"`
	AsOf string `json:"as_of,omitempty"`
}
type BoardRanking struct {
	Label string `json:"label"`
	Rows []BoardPulse `json:"rows"`
}
type IndexSentiment struct {
	Name string `json:"name"`
	UpPct float64 `json:"up_pct"`
	Label string `json:"label"`
}
type MarketPulse struct {
	Source string `json:"source"`
	Day string `json:"day"`
	FetchedAt time.Time `json:"fetched_at"`
	LimitUp *int `json:"limit_up,omitempty"`
	LimitDown *int `json:"limit_down,omitempty"`
	Rankings []BoardRanking `json:"rankings,omitempty"`
	Sentiment []IndexSentiment `json:"sentiment,omitempty"`
	MarketStats *AllMarketStats `json:"market_stats,omitempty"`
	IndustryRotation *IndustryRotation `json:"industry_rotation,omitempty"`
	Warnings []string `json:"warnings,omitempty"`
}

var boardCode=regexp.MustCompile("^BK[0-9]{4,8}$")

func parseBoardPulse(rows []map[string]json.RawMessage,day string,loc *time.Location,now time.Time,descending bool)[]BoardPulse{
	out:=[]BoardPulse{};seen:=map[string]bool{}
	for _,r:=range rows{
		code,name:=quoteString(r["f12"]),strings.TrimSpace(quoteString(r["f14"]))
		change:=quoteNumber(r["f3"])
		if !boardCode.MatchString(code)||name==""||len([]rune(name))>80||seen[code]||!validSignal(change){continue}
		b:=BoardPulse{Code:code,Name:name,Change:change,Amount:quoteNumber(r["f6"]),MainNet:quoteNumber(r["f62"])}
		if b.Amount!=nil&&*b.Amount<0{b.Amount=nil}
		if stamp:=quoteNumber(r["f124"]);stamp!=nil&&*stamp>0{
			if *stamp>float64(now.Add(time.Minute).Unix()){continue}
			t:=time.Unix(int64(*stamp),0).In(loc)
			if t.Format("2006-01-02")!=day||t.Hour()*60+t.Minute()<900{continue}
			b.AsOf=t.Format(time.RFC3339)
		}
		seen[code]=true;out=append(out,b)
	}
	sort.SliceStable(out,func(i,j int)bool{if descending{return *out[i].Change>*out[j].Change};return *out[i].Change<*out[j].Change})
	if len(out)>5{out=out[:5]}
	return out
}
func decodeBoardRows(raw json.RawMessage)([]map[string]json.RawMessage,error){
	var rows []map[string]json.RawMessage
	if json.Unmarshal(raw,&rows)==nil&&len(rows)>0{return rows,nil}
	var keyed map[string]map[string]json.RawMessage
	if json.Unmarshal(raw,&keyed)!=nil||len(keyed)==0{return nil,errors.New("板块行情为空")}
	keys:=make([]string,0,len(keyed));for k:=range keyed{keys=append(keys,k)};sort.Strings(keys)
	for _,k:=range keys{rows=append(rows,keyed[k])}
	return rows,nil
}
func fetchBoardPulse(ctx context.Context,kind string,descending bool,day string,loc *time.Location)([]BoardPulse,error){
	fs:="m:90+t:2+f:!50";if kind=="concept"{fs="m:90+t:3+f:!50"}
	order:="0";if descending{order="1"}
	q:=url.Values{"pn":{"1"},"pz":{"10"},"po":{order},"fid":{"f3"},"fs":{fs},"np":{"1"},"fltt":{"2"},"fields":{"f12,f14,f3,f6,f62,f124"}}
	var v struct{Data *struct{Diff json.RawMessage `json:"diff"`} `json:"data"`}
	if e:=readJSON(ctx,"GET","https://push2.eastmoney.com/api/qt/clist/get?"+q.Encode(),"",nil,&v);e!=nil{return nil,e}
	if v.Data==nil{return nil,errors.New("板块行情为空")}
	rows,e:=decodeBoardRows(v.Data.Diff);if e!=nil{return nil,e}
	out:=parseBoardPulse(rows,day,loc,time.Now(),descending)
	if len(out)==0{return nil,errors.New("无有效板块快照")}
	return out,nil
}
func parsePoolCount(raw json.RawMessage,day string)(*int,error){
	var v struct{
		Count *int `json:"tc"`
		Date json.RawMessage `json:"qdate"`
		Pool json.RawMessage `json:"pool"`
	}
	if json.Unmarshal(raw,&v)!=nil||v.Count==nil||*v.Count<0||*v.Count>10000{return nil,errors.New("股池统计缺失或无效")}
	// qdate is optional in the public response; explicit mismatches must be rejected.
	if len(v.Date)>0&&string(v.Date)!="null"{
		if strings.Trim(string(v.Date),"\"")!=strings.ReplaceAll(day,"-",""){return nil,errors.New("股池日期不匹配")}
	}
	if *v.Count==0{
		// Do not turn a missing/empty response into an asserted zero without echoed date.
		if len(v.Date)==0||string(v.Date)=="null"||len(v.Pool)==0||string(v.Pool)=="null"{return nil,errors.New("零家数缺少日期或股池确认")}
	}
	return v.Count,nil
}
func fetchPoolCount(ctx context.Context,up bool,day string)(*int,error){
	path,order:="getTopicDTPool","fund:asc";if up{path,order="getTopicZTPool","fbt:asc"}
	q:=url.Values{"ut":{"7eea3edcaed734bea9cbfc24409ed989"},"dpt":{"wz.ztzt"},"Pageindex":{"0"},"pagesize":{"1"},"sort":{order},"date":{strings.ReplaceAll(day,"-","")}}
	var v struct{Data json.RawMessage `json:"data"`}
	if e:=readJSON(ctx,"GET","https://push2ex.eastmoney.com/"+path+"?"+q.Encode(),"",nil,&v);e!=nil{return nil,e}
	return parsePoolCount(v.Data,day)
}
func deriveIndexSentiment(indices []MarketQuote,breadth []IndexBreadth)[]IndexSentiment{
	out:=[]IndexSentiment{}
	for _,b:=range breadth{
		total:=b.Up+b.Down+b.Flat
		if total<=0||b.Up<0||b.Down<0||b.Flat<0{continue}
		pct:=100*float64(b.Up)/float64(total)
		label:="成分涨跌相对均衡"
		if pct>=60{label="成分上涨占比较高"}else if pct<=40{label="成分上涨占比较低"}
		for _,q:=range indices{
			if strings.HasSuffix(b.Code,"."+q.Code)&&validSignal(q.Change){
				if *q.Change>0&&pct<=40{label+="；指数上涨但多数成分未上涨"}else if *q.Change<0&&pct>=60{label+="；指数下跌但多数成分上涨"}
				break
			}
		}
		out=append(out,IndexSentiment{b.Name,pct,label})
	}
	return out
}
func collectMarketPulse(ctx context.Context,day string,loc *time.Location)*MarketPulse{
	ctx,cancel:=context.WithTimeout(ctx,65*time.Second);defer cancel()
	p:=&MarketPulse{Source:"东方财富沪深京A股全市场快照、行业/概念板块及涨跌停池（第三方公开接口）",Day:day}
	tasks:=[]struct{kind,label string;desc bool}{{"industry","行业涨幅前列",true},{"industry","行业跌幅前列",false},{"concept","概念涨幅前列",true},{"concept","概念跌幅前列",false}}
	type result struct{rows []BoardPulse;err error}
	r:=make([]result,len(tasks));var poolErr [2]error;var marketErr,rotationErr error
	var wg sync.WaitGroup
	for i,t:=range tasks{wg.Add(1);go func(i int,kind string,desc bool){defer wg.Done();r[i].rows,r[i].err=fetchBoardPulse(ctx,kind,desc,day,loc)}(i,t.kind,t.desc)}
	wg.Add(4)
	go func(){defer wg.Done();p.LimitUp,poolErr[0]=fetchPoolCount(ctx,true,day)}()
	go func(){defer wg.Done();p.LimitDown,poolErr[1]=fetchPoolCount(ctx,false,day)}()
	go func(){defer wg.Done();p.MarketStats,marketErr=fetchAllMarketStats(ctx,day,time.Now())}()
	go func(){defer wg.Done();p.IndustryRotation,rotationErr=fetchIndustryRotation(ctx,day)}()
	wg.Wait();p.FetchedAt=time.Now()
	for i,t:=range tasks{
		if r[i].err!=nil{p.Warnings=append(p.Warnings,t.label+"不可用");continue}
		p.Rankings=append(p.Rankings,BoardRanking{t.label,r[i].rows})
		for _,b:=range r[i].rows{if b.AsOf==""{p.Warnings=append(p.Warnings,t.label+"含未核实行情时间的快照");break}}
	}
	for i,e:=range poolErr{if e!=nil{label:="涨停池";if i==1{label="跌停池"};p.Warnings=append(p.Warnings,label+"统计不可用")}}
	if marketErr!=nil{p.Warnings=append(p.Warnings,"全市场涨跌家数/成交额不可用："+marketErr.Error())}else if p.MarketStats!=nil&&strings.HasPrefix(p.MarketStats.Source,"Tushare"){p.Source+="；全市场备用数据源：Tushare daily";p.Warnings=append(p.Warnings,"全市场已降级为 Tushare 收盘日线统计；交易日期已核验，但不含逐股票盘中时间戳，不能当作实时行情；无成交数按上市基础列表减去有成交日线推算，并非交易所停复牌名单")}else if p.MarketStats!=nil&&!p.MarketStats.TimestampVerified{p.Warnings=append(p.Warnings,"全市场快照未取得完整交易所时间戳，数值可供观察但时效未完全核实")}
	if rotationErr!=nil{p.Warnings=append(p.Warnings,"5/10日行业轮动覆盖不完整："+rotationErr.Error())}else if p.IndustryRotation!=nil&&p.IndustryRotation.CoveredCount<p.IndustryRotation.UniverseCount{p.Warnings=append(p.Warnings,fmt.Sprintf("行业轮动覆盖 %d/%d 个行业板块（%.1f%%），排名仅代表有效样本",p.IndustryRotation.CoveredCount,p.IndustryRotation.UniverseCount,p.IndustryRotation.CoveragePct))}
	p.Warnings=append(p.Warnings,"指数成分统计仅作分组观察，不可相加为全市场；全市场统计按沪深京A股快照计算，无成交股票不计入涨跌家数；板块之间存在重叠，不汇总板块成交额或资金流；涨跌停池仍为供应商口径")
	return p
}
func(p *MarketPulse)notification()string{
	if p==nil{return ""}
	var b strings.Builder
	if p.LimitUp!=nil{fmt.Fprintf(&b,"涨停池 %d 家（供应商口径）\n",*p.LimitUp)}
	if p.LimitDown!=nil{fmt.Fprintf(&b,"跌停池 %d 家（供应商口径）\n",*p.LimitDown)}
	if s:=p.MarketStats;s!=nil{fmt.Fprintf(&b,"沪深京A股：上涨%d / 下跌%d / 平盘%d，成交额 %.0f 亿元\n",s.Up,s.Down,s.Flat,s.TotalAmountCNY/1e8)}
	if s:=p.IndustryRotation;s!=nil&&len(s.Top5D)>0{fmt.Fprintf(&b,"行业近5日领涨：%s %.2f%%\n",s.Top5D[0].Name,s.Top5D[0].Return5D)}
	for _,s:=range p.Sentiment{if !math.IsNaN(s.UpPct){fmt.Fprintf(&b,"%s 成分上涨 %.1f%% · %s\n",s.Name,s.UpPct,s.Label)}}
	return b.String()
}
