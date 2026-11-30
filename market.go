package main

import (
	"context"
	"errors"
	"math"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"
)

func marketCode(s string) string {
	if strings.HasPrefix(s, "6") {
		return "sh" + s
	}
	return "sz" + s
}
func parseBars(rows [][]string) ([]Bar, error) {
	bars := make([]Bar, 0, len(rows))
	for _, r := range rows {
		if len(r) < 6 {
			continue
		}
		v := make([]float64, 5)
		valid := true
		for i := range v {
			n, e := strconv.ParseFloat(r[i+1], 64)
			if e != nil || math.IsNaN(n) || math.IsInf(n, 0) {
				valid = false
				break
			}
			v[i] = n
		}
		if _, e := time.Parse("2006-01-02", r[0]); e != nil { continue }
		if valid && v[0] > 0 && v[1] > 0 && v[2] >= math.Max(v[0], v[1]) && v[3] > 0 && v[3] <= math.Min(v[0], v[1]) && v[4] >= 0 {
			bars = append(bars, Bar{r[0], v[0], v[1], v[2], v[3], v[4]})
		}
	}
	sort.Slice(bars, func(i, j int) bool { return bars[i].Date < bars[j].Date })
	unique := bars[:0]
	for _, b := range bars { if len(unique) == 0 || unique[len(unique)-1].Date != b.Date { unique = append(unique,b) } }
	bars = unique
	if len(bars) < 35 {
		return nil, errors.New("有效日线不足 35 条")
	}
	return bars, nil
}
func fetchTencent(ctx context.Context, code string) ([]Bar, error) {return fetchTencentSeries(ctx,code,false)}
func fetchTencentAdjusted(ctx context.Context,code string)([]Bar,error){return fetchTencentSeries(ctx,code,true)}
func fetchTencentSeries(ctx context.Context, code string, strict bool) ([]Bar, error) {
	symbol := marketCode(code)
	endpoint := "https://web.ifzq.gtimg.cn/appstock/app/fqkline/get?param=" + url.QueryEscape(symbol+",day,,,120,qfq")
	var response struct {
		Code int `json:"code"`
		Data map[string]struct {
			QFQ [][]string `json:"qfqday"`
			Day [][]string `json:"day"`
		} `json:"data"`
	}
	if e := readJSON(ctx, "GET", endpoint, "", nil, &response); e != nil {
		return nil, e
	}
	if response.Code != 0 {
		return nil, errors.New("腾讯行情返回错误")
	}
	d := response.Data[symbol]
	if len(d.QFQ) > 0 {
		return parseBars(d.QFQ)
	}
	if strict{return nil,errors.New("腾讯前复权日线不可用")}
	return parseBars(d.Day)
}
func fetchEastmoney(ctx context.Context, code string) ([]Bar, error) {
	market := "0"
	if strings.HasPrefix(code, "6") { market = "1" }
	q := url.Values{"secid": {market+"."+code}, "klt":{"101"}, "fqt":{"1"}, "lmt":{"120"}, "end":{"20500101"}, "fields1":{"f1,f2,f3,f4,f5,f6"}, "fields2":{"f51,f52,f53,f54,f55,f56"}}
	var response struct { Data *struct { Code string `json:"code"`; Klines []string `json:"klines"` } `json:"data"` }
	if e := readJSON(ctx,"GET","https://push2his.eastmoney.com/api/qt/stock/kline/get?"+q.Encode(),"",nil,&response); e != nil { return nil,e }
	if response.Data == nil || response.Data.Code!=code { return nil,errors.New("东方财富行情为空或股票代码不匹配") }
	rows := make([][]string,0,len(response.Data.Klines))
	for _, row := range response.Data.Klines { rows = append(rows,strings.Split(row,",")) }
	return parseBars(rows)
}
type marketProvider struct {
	name string
	fetch func(context.Context,string)([]Bar,error)
}
func fetchWithFallback(ctx context.Context,code string,providers []marketProvider)([]Bar,string,error){
	var failures []string
	for _, p := range providers {
		if ctx.Err()!=nil { return nil,"",ctx.Err() }
		attempt,cancel := context.WithTimeout(ctx,25*time.Second)
		bars,e := p.fetch(attempt,code)
		cancel()
		if e==nil { return bars,p.name,nil }
		failures=append(failures,p.name+": "+e.Error())
	}
	return nil,"",errors.New("所有行情源失败："+strings.Join(failures,"；"))
}
func fetchBars(ctx context.Context, code string)([]Bar,string,error){
	return resilientDaily(ctx,code,dailyProviders(false),dailyBreaker,time.Now)
}

func calc(b []Bar) Indicators {
	n := len(b)
	avg := func(k int) float64 {
		var s float64
		for _, v := range b[n-k:] {
			s += v.Close
		}
		return s / float64(k)
	}
	var gain, loss float64
	for i := 1; i <= 14; i++ {
		d := b[i].Close - b[i-1].Close
		if d > 0 {
			gain += d
		} else {
			loss -= d
		}
	}
	gain /= 14
	loss /= 14
	for i := 15; i < n; i++ {
		d := b[i].Close - b[i-1].Close
		gain = (gain*13 + math.Max(d, 0)) / 14
		loss = (loss*13 + math.Max(-d, 0)) / 14
	}
	rsi := 50.
	if loss > 0 {
		rsi = 100 - 100/(1+gain/loss)
	} else if gain > 0 {
		rsi = 100
	}
	fast, slow, dea := b[0].Close, b[0].Close, 0.
	for _, v := range b[1:] {
		fast += (v.Close - fast) * 2 / 13
		slow += (v.Close - slow) * 2 / 27
		dea += (fast - slow - dea) * 2 / 10
	}
	dif := fast - slow
	return Indicators{b[n-1].Close, (b[n-1].Close/b[n-2].Close - 1) * 100, avg(5), avg(10), avg(20), rsi, dif, dea, 2 * (dif - dea)}
}

func fetchTencentBacktest(ctx context.Context,code string)([]Bar,[]Bar,error){
 symbol:=marketCode(code)
 endpoint:="https://web.ifzq.gtimg.cn/appstock/app/fqkline/get?param="+url.QueryEscape(symbol+",day,,,500,qfq")
 var response struct{Code int `json:"code"`;Data map[string]struct{QFQ [][]string `json:"qfqday"`;Day [][]string `json:"day"`} `json:"data"`}
 if e:=readJSON(ctx,"GET",endpoint,"",nil,&response);e!=nil{return nil,nil,e}
 if response.Code!=0{return nil,nil,errors.New("腾讯回测行情返回错误")}
 v:=response.Data[symbol];if len(v.QFQ)==0||len(v.Day)==0{return nil,nil,errors.New("腾讯未同时提供前复权及原始日线")}
 adj,e:=parseBars(v.QFQ);if e!=nil{return nil,nil,e};raw,e:=parseBars(v.Day);return adj,raw,e
}
func fetchEastmoneyBacktest(ctx context.Context,code string)([]Bar,[]Bar,error){
 market:="0";if strings.HasPrefix(code,"6"){market="1"}
 fetch:=func(fqt string)([]Bar,error){
  q:=url.Values{"secid":{market+"."+code},"klt":{"101"},"fqt":{fqt},"lmt":{"500"},"end":{"20500101"},"fields1":{"f1,f2,f3,f4,f5,f6"},"fields2":{"f51,f52,f53,f54,f55,f56"}}
  var response struct{Data *struct{Code string `json:"code"`;Klines []string `json:"klines"`} `json:"data"`}
  if e:=readJSON(ctx,"GET","https://push2his.eastmoney.com/api/qt/stock/kline/get?"+q.Encode(),"",nil,&response);e!=nil{return nil,e}
  if response.Data==nil||response.Data.Code!=code{return nil,errors.New("东方财富回测行情股票身份不匹配")}
  rows:=make([][]string,0,len(response.Data.Klines));for _,line:=range response.Data.Klines{rows=append(rows,strings.Split(line,","))}
  return parseBars(rows)
 }
 adj,e:=fetch("1");if e!=nil{return nil,nil,e};raw,e:=fetch("0");return adj,raw,e
}
