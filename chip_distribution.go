package main

import (
	"context"
	"errors"
	"math"
	"net/url"
	"sort"
	"strings"
	"time"
)

const chipMethod = "uniform-range-turnover-v2"
const chipBinCount = 40

type ChipBin struct {
	Price float64 `json:"price"`
	WeightPct float64 `json:"weight_pct"`
}

type ChipDistribution struct {
	Source string `json:"source"`
	Method string `json:"method"`
	Date string `json:"date"`
	Days int `json:"days"`
	ProfitPct float64 `json:"profit_pct"`
	AverageCost float64 `json:"average_cost"`
	Low70 float64 `json:"low70"`
	High70 float64 `json:"high70"`
	Low90 float64 `json:"low90"`
	High90 float64 `json:"high90"`
	Concentration70Pct float64 `json:"concentration70_pct"`
	Concentration90Pct float64 `json:"concentration90_pct"`
	SeedResidualPct float64 `json:"seed_residual_pct"`
	Bins []ChipBin `json:"bins"`
}

type chipDay struct {
	date string
	low,high,close,turnover float64 // turnover is in percentage points
}

func parseChipDays(rows []string) ([]chipDay,error) {
	if len(rows)<35 || len(rows)>120 {return nil,errors.New("有效换手率日线数量不足或超出窗口")}
	days:=make([]chipDay,0,len(rows))
	for _,row:=range rows {
		r:=strings.Split(row,",")
		if len(r)!=11 {return nil,errors.New("换手率日线字段不完整")}
		if _,err:=time.Parse("2006-01-02",r[0]);err!=nil{return nil,errors.New("换手率日线日期无效")}
		low,high,close,turnover:=marketNumber(r[4]),marketNumber(r[3]),marketNumber(r[2]),marketNumber(r[10])
		if low==nil||high==nil||close==nil||turnover==nil||*low<=0||*high<*low||*close<*low||*close>*high||*turnover<0||*turnover>100 {return nil,errors.New("换手率或价格数据无效")}
		days=append(days,chipDay{r[0],*low,*high,*close,*turnover})
	}
	sort.Slice(days,func(i,j int)bool{return days[i].date<days[j].date})
	for i:=1;i<len(days);i++{if days[i].date==days[i-1].date{return nil,errors.New("换手率日线日期重复")}}
	return days,nil
}

func estimateChips(days []chipDay) (*ChipDistribution,error) {
	if len(days)<35||len(days)>120{return nil,errors.New("筹码估算需要35至120根日线")}
	lo,hi:=math.Inf(1),math.Inf(-1)
	for i,d:=range days{
		if !positiveFinite(d.low)||!positiveFinite(d.high)||!positiveFinite(d.close)||d.high<d.low||d.close<d.low||d.close>d.high||math.IsNaN(d.turnover)||math.IsInf(d.turnover,0)||d.turnover<0||d.turnover>100||(i>0&&d.date<=days[i-1].date){return nil,errors.New("筹码日线不合法")}
		lo=math.Min(lo,d.low);hi=math.Max(hi,d.high)
	}
	width:=(hi-lo)/chipBinCount
	last:=days[len(days)-1]
	out:=&ChipDistribution{Source:"东方财富前复权日线及换手率",Method:chipMethod,Date:last.date,Days:len(days)}
	if width==0{
		out.AverageCost=lo;out.Low70=lo;out.High70=lo;out.Low90=lo;out.High90=lo
		out.Bins=[]ChipBin{{lo,100}}
		residual:=1.0;for _,d:=range days[1:]{residual*=1-d.turnover/100};out.SeedResidualPct=100*residual
		return out,nil
	}
	var weights [chipBinCount]float64
	residual:=1.0
	mean,profit:=0.0,0.0
	for j,d:=range days{
		rate:=d.turnover/100
		if j==0{rate=1}else{residual*=1-rate}
		// Exact mixture moments under the uniform daily range assumption; bins are only for histogram/quantiles.
		share:=0.0
		if d.high==d.low{if d.low<last.close{share=1}}else{share=math.Max(0,math.Min(1,(last.close-d.low)/(d.high-d.low)))}
		mean=mean*(1-rate)+(d.low+(d.high-d.low)/2)*rate
		profit=profit*(1-rate)+share*rate
		for i:=range weights{weights[i]*=1-rate}
		if d.high==d.low{
			index:=int((d.low-lo)/width)
			if index<0{index=0};if index>=chipBinCount{index=chipBinCount-1}
			weights[index]+=rate
		}else{
			for i:=range weights{
				left:=lo+float64(i)*width;right:=left+width
				overlap:=math.Max(0,math.Min(right,d.high)-math.Max(left,d.low))
				weights[i]+=rate*overlap/(d.high-d.low)
			}
		}
	}
	total:=0.0;for _,w:=range weights{total+=w}
	if !positiveFinite(total){return nil,errors.New("筹码权重无效")}
	out.SeedResidualPct=100*residual
	for i,w:=range weights{
		weight:=w/total
		price:=lo+(float64(i)+0.5)*width
		if weight>0{out.Bins=append(out.Bins,ChipBin{price,100*weight})}
	}
	quantile:=func(target float64)float64{
		sum:=0.0
		for _,b:=range out.Bins{sum+=b.WeightPct/100;if sum>=target{return b.Price}}
		return out.Bins[len(out.Bins)-1].Price
	}
	out.Low70,out.High70=quantile(.15),quantile(.85)
	out.Low90,out.High90=quantile(.05),quantile(.95)
	out.Concentration70Pct=100*(out.High70-out.Low70)/(out.High70+out.Low70)
	out.Concentration90Pct=100*(out.High90-out.Low90)/(out.High90+out.Low90)
	out.AverageCost=mean
	out.ProfitPct=math.Max(0,math.Min(100,100*profit))
	return out,nil
}

func fetchChipDistribution(ctx context.Context,code string,reference Bar)(*ChipDistribution,error){
	q:=url.Values{"secid":{eastSecID(code)},"klt":{"101"},"fqt":{"1"},"lmt":{"120"},"end":{"20500101"},"fields1":{"f1,f2,f3,f4,f5,f6"},"fields2":{"f51,f52,f53,f54,f55,f56,f57,f58,f59,f60,f61"}}
	var response struct{Data *struct{Code string `json:"code"`;Klines []string `json:"klines"`} `json:"data"`}
	if err:=readJSON(ctx,"GET","https://push2his.eastmoney.com/api/qt/stock/kline/get?"+q.Encode(),"",nil,&response);err!=nil{return nil,errors.New("东方财富换手率请求失败")}
	if response.Data==nil||response.Data.Code!=code{return nil,errors.New("换手率行情为空或股票代码不一致")}
	days,err:=parseChipDays(response.Data.Klines);if err!=nil{return nil,err}
	last:=days[len(days)-1]
	if last.date!=reference.Date||math.Abs(last.close-reference.Close)>.02{return nil,errors.New("筹码日线与报告日期或收盘价不一致")}
	return estimateChips(days)
}
