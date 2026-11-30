package main

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// All optional numerical fields remain absent when the provider has no value.
// Snapshot collection time is not an exchange timestamp.
type MarketQuote struct {
	Code string `json:"code"`
	Name string `json:"name"`
	Source string `json:"source,omitempty"`
	AsOf string `json:"as_of,omitempty"`
	Price *float64 `json:"price,omitempty"`
	Change *float64 `json:"change_pct,omitempty"`
	Amount *float64 `json:"amount_cny,omitempty"`
	Turnover *float64 `json:"turnover_pct,omitempty"`
	VolumeRatio *float64 `json:"volume_ratio,omitempty"`
	PE *float64 `json:"pe_dynamic,omitempty"`
	PB *float64 `json:"pb,omitempty"`
	MarketCap *float64 `json:"market_cap_cny,omitempty"`
	Industry string `json:"industry,omitempty"`
}
type FundFlow struct {
	Date string `json:"date"`
	Main float64 `json:"main_net_cny"`
	Large *float64 `json:"large_net_cny,omitempty"`
	SuperLarge *float64 `json:"super_large_net_cny,omitempty"`
}
type MarketContext struct {
	Source string `json:"source"`
	FetchedAt time.Time `json:"fetched_at"`
	Quote *MarketQuote `json:"quote,omitempty"`
	Indices []MarketQuote `json:"indices,omitempty"`
	LeadingIndustries []MarketQuote `json:"leading_industries,omitempty"`
	Flows []FundFlow `json:"flows,omitempty"`
	Sector *StockSectorLinkage `json:"sector_linkage,omitempty"`
	Warnings []string `json:"warnings,omitempty"`
}
func marketNumber(s string) *float64 {
	n,e:=strconv.ParseFloat(strings.TrimSpace(s),64)
	if e!=nil||math.IsNaN(n)||math.IsInf(n,0){return nil}
	return &n
}
func quoteNumber(raw json.RawMessage)*float64{
	return marketNumber(strings.Trim(string(raw),"\""))
}
func quoteString(raw json.RawMessage)string{
	var s string
	_ = json.Unmarshal(raw,&s)
	return s
}
func decodeQuote(row map[string]json.RawMessage)MarketQuote{
	return MarketQuote{Code:quoteString(row["f12"]),Name:quoteString(row["f14"]),Price:quoteNumber(row["f2"]),Change:quoteNumber(row["f3"]),Amount:quoteNumber(row["f6"]),Turnover:quoteNumber(row["f8"]),PE:quoteNumber(row["f9"]),VolumeRatio:quoteNumber(row["f10"]),MarketCap:quoteNumber(row["f20"]),PB:quoteNumber(row["f23"]),Industry:quoteString(row["f100"])}
}
func eastSecID(code string)string{
	if strings.HasPrefix(code,"6"){return "1."+code}
	return "0."+code
}
const quoteFields="f2,f3,f6,f8,f9,f10,f12,f13,f14,f20,f23,f100,f124"
func eastQuotes(ctx context.Context,path string,q url.Values)([]map[string]json.RawMessage,error){
	q.Set("fltt","2")
	q.Set("np","1")
	q.Set("fields",quoteFields)
	var response struct{Data *struct{Diff []map[string]json.RawMessage `json:"diff"`} `json:"data"`}
	if e:=readJSON(ctx,"GET","https://push2.eastmoney.com/api/qt/"+path+"?"+q.Encode(),"",nil,&response);e!=nil{return nil,e}
	if response.Data==nil||len(response.Data.Diff)==0{return nil,errors.New("行情快照为空")}
	return response.Data.Diff,nil
}
func fetchQuoteContext(ctx context.Context, code string)(*MarketQuote,[]MarketQuote,error){
	rows,e:=eastQuotes(ctx,"ulist.np/get",url.Values{"secids":{eastSecID(code)+",1.000001,0.399001,0.399006"}})
	if e!=nil{return nil,nil,e}
	var stock *MarketQuote
	indices:=make([]MarketQuote,0,3)
	for _,row:=range rows{
		q:=decodeQuote(row)
		q.Source="东方财富"
		if ts:=quoteNumber(row["f124"]);ts!=nil&&*ts>0&&*ts<=float64(time.Now().Add(5*time.Minute).Unix()){q.AsOf=time.Unix(int64(*ts),0).Format(time.RFC3339)}
		if q.Price==nil||*q.Price<=0{continue}
		market:=strings.Trim(string(row["f13"]),"\"")
		secid:=market+"."+q.Code
		switch secid{
		case eastSecID(code): stock=&q
		case "1.000001","0.399001","0.399006":
			// Index PE/PB/turnover are not needed for market context.
			indices=append(indices,MarketQuote{Code:q.Code,Name:q.Name,Source:q.Source,AsOf:q.AsOf,Price:q.Price,Change:q.Change})
		}
	}
	if stock==nil||len(indices)!=3{return stock,indices,errors.New("个股快照或部分指数缺失")}
	return stock,indices,nil
}
func parseFlows(rows []string)[]FundFlow{
	out:=make([]FundFlow,0,len(rows))
	seen:=map[string]bool{}
	for _,row:=range rows{
		f:=strings.Split(row,",")
		if len(f)<6{continue}
		if _,e:=time.Parse("2006-01-02",f[0]);e!=nil||seen[f[0]]{continue}
		main:=marketNumber(f[1]);if main==nil{continue}
		seen[f[0]]=true
		out=append(out,FundFlow{Date:f[0],Main:*main,Large:marketNumber(f[4]),SuperLarge:marketNumber(f[5])})
	}
	sort.Slice(out,func(i,j int)bool{return out[i].Date<out[j].Date})
	if len(out)>5{out=out[len(out)-5:]}
	return out
}
func fetchFlows(ctx context.Context,code string)([]FundFlow,error){
	q:=url.Values{"secid":{eastSecID(code)},"fields1":{"f1,f2,f3,f7"},"fields2":{"f51,f52,f53,f54,f55,f56"},"klt":{"101"},"lmt":{"5"}}
	var response struct{Data *struct{Klines []string `json:"klines"`} `json:"data"`}
	if e:=readJSON(ctx,"GET","https://push2his.eastmoney.com/api/qt/stock/fflow/daykline/get?"+q.Encode(),"",nil,&response);e!=nil{return nil,e}
	if response.Data==nil{return nil,errors.New("资金流为空")}
	out:=parseFlows(response.Data.Klines)
	if len(out)==0{return nil,errors.New("有效资金流为空")}
	return out,nil
}
func fetchLeadingIndustries(ctx context.Context)([]MarketQuote,error){
	rows,e:=eastQuotes(ctx,"clist/get",url.Values{"pn":{"1"},"pz":{"5"},"po":{"1"},"fid":{"f3"},"fs":{"m:90+t:2+f:!50"}})
	if e!=nil{return nil,e}
	var out []MarketQuote
	for _,row:=range rows{
		q:=decodeQuote(row)
		if q.Name!=""&&q.Change!=nil{
			out=append(out,MarketQuote{Code:q.Code,Name:q.Name,Change:q.Change})
		}
		if len(out)==5{break}
	}
	if len(out)==0{return nil,errors.New("有效行业行情为空")}
	return out,nil
}
func collectMarketContext(ctx context.Context,code string,referenceDate ...string)*MarketContext{
	if cached,ok:=marketContextCache.get(code,time.Now());ok{return cached}
	ctx,cancel:=context.WithTimeout(ctx,24*time.Second)
	defer cancel()
	m:=&MarketContext{Source:"东方财富；腾讯财经快照备用（非官方公开接口，可能延迟）"}
	var wg sync.WaitGroup
	var quoteErr,flowErr,industryErr error
	wg.Add(3)
	go func(){defer wg.Done();m.Quote,m.Indices,quoteErr=quoteFallbackWithSina(ctx,code,fetchQuoteContext,fetchTencentQuotes)}()
	go func(){defer wg.Done();m.Flows,flowErr=fetchFlows(ctx,code)}()
	go func(){defer wg.Done();m.LeadingIndustries,industryErr=fetchLeadingIndustries(ctx)}()
	wg.Wait()
	m.FetchedAt=time.Now()
	for _,v:=range []struct{name string;err error}{{"行情快照/指数",quoteErr},{"资金流向",flowErr},{"行业排名",industryErr}}{
		if v.err!=nil{m.Warnings=append(m.Warnings,v.name+"不可用："+v.err.Error())}
	}
	if m.Quote!=nil&&len(referenceDate)>0&&referenceDate[0]!=""{
		sectorCtx,stop:=context.WithTimeout(ctx,7*time.Second)
		m.Sector,industryErr=fetchStockSectorLinkage(sectorCtx,*m.Quote,referenceDate[0]);stop()
		if industryErr!=nil{m.Warnings=append(m.Warnings,"个股所属行业联动不可用："+industryErr.Error())}
	}
	if len(m.Warnings)==0{marketContextCache.put(code,m,time.Now())}
	return m
}
