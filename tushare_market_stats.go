package main

import (
 "context"
 "errors"
 "fmt"
 "os"
 "strings"
 "time"
)

func tushareAShareCode(tsCode,exchange string)(string,bool){
 parts:=strings.Split(strings.ToUpper(strings.TrimSpace(tsCode)),".")
 if len(parts)!=2||len(parts[0])!=6{return "",false}
 code:=parts[0]
 for _,r:=range code{if r<'0'||r>'9'{return "",false}}
 suffix:=map[string]string{"SSE":"SH","SZSE":"SZ","BSE":"BJ"}[strings.ToUpper(strings.TrimSpace(exchange))]
 if suffix==""||parts[1]!=suffix{return "",false}
 switch strings.ToUpper(strings.TrimSpace(exchange)){
 case "SSE":
  return code,strings.HasPrefix(code,"600")||strings.HasPrefix(code,"601")||strings.HasPrefix(code,"603")||strings.HasPrefix(code,"605")||strings.HasPrefix(code,"688")||strings.HasPrefix(code,"689")
 case "SZSE":
  return code,strings.HasPrefix(code,"000")||strings.HasPrefix(code,"001")||strings.HasPrefix(code,"002")||strings.HasPrefix(code,"003")||strings.HasPrefix(code,"300")||strings.HasPrefix(code,"301")
 case "BSE":
  return code,strings.HasPrefix(code,"4")||strings.HasPrefix(code,"8")||strings.HasPrefix(code,"92")
 }
 return "",false
}

func buildTushareMarketStats(basic,daily tushareTable,day string)(*AllMarketStats,error){
 date,err:=time.Parse("2006-01-02",day);if err!=nil{return nil,errors.New("Tushare 市场统计日期无效")}
 tradeDate:=date.Format("20060102")
 basicRows,err:=tushareRowsLimit(basic,[]string{"ts_code","name","exchange","list_date"},6000);if err!=nil{return nil,err}
 universe:=map[string]string{}
 for _,row:=range basicRows{
  code,ok:=tushareAShareCode(quoteString(row["ts_code"]),quoteString(row["exchange"]));if !ok{continue}
  listDate:=quoteString(row["list_date"])
  listed,parseErr:=time.Parse("20060102",listDate);if parseErr!=nil{return nil,errors.New("Tushare A股上市日期无效")}
  if listed.After(date){continue}
  name:=strings.TrimSpace(quoteString(row["name"]));if name==""{return nil,errors.New("Tushare A股名称缺失")}
  if _,exists:=universe[code];exists{return nil,errors.New("Tushare A股基础列表存在重复代码")}
  universe[code]=name
 }
 if len(universe)==0{return nil,errors.New("Tushare A股基础列表为空")}
 dailyRows,err:=tushareRowsLimit(daily,[]string{"ts_code","trade_date","close","pre_close","amount"},6000);if err!=nil{return nil,err}
 if len(dailyRows)==0{return nil,errors.New("Tushare 当日日线为空")}
 stats:=&AllMarketStats{Universe:"沪深京A股",Total:len(universe),AsOf:day,TimestampVerified:false,Source:"Tushare daily + stock_basic（收盘日线备用）"}
 seen:=map[string]bool{}
 for _,row:=range dailyRows{
  code,ok:=tushareAShareCode(quoteString(row["ts_code"]),map[string]string{".SH":"SSE",".SZ":"SZSE",".BJ":"BSE"}[strings.ToUpper(strings.TrimPrefix(quoteString(row["ts_code"]),strings.TrimSuffix(quoteString(row["ts_code"]),".SH")))])
  // Resolve exchange suffix directly; non-A-share rows returned by a market-wide query are ignored.
  if !ok{
   ts:=strings.ToUpper(strings.TrimSpace(quoteString(row["ts_code"])))
   suffix:="";if strings.HasSuffix(ts,".SH"){suffix="SSE"}else if strings.HasSuffix(ts,".SZ"){suffix="SZSE"}else if strings.HasSuffix(ts,".BJ"){suffix="BSE"}
   code,ok=tushareAShareCode(ts,suffix)
  }
  if !ok{continue}
  if _,listed:=universe[code];!listed{continue}
  if seen[code]{return nil,errors.New("Tushare 当日日线存在重复股票")}
  seen[code]=true
  if quoteString(row["trade_date"])!=tradeDate{return nil,errors.New("Tushare 当日日线日期不匹配")}
  amount:=quoteNumber(row["amount"]);if !validSignal(amount)||*amount<0{return nil,errors.New("Tushare 当日成交额缺失或无效")}
  if *amount==0{continue}
  closePrice,preClose:=quoteNumber(row["close"]),quoteNumber(row["pre_close"])
  if !validSignal(closePrice)||*closePrice<=0||!validSignal(preClose)||*preClose<=0{return nil,errors.New("Tushare 有成交股票缺少有效收盘价或昨收价")}
  stats.Active++
  stats.TotalAmountCNY+=*amount*1000 // Tushare daily.amount is in thousand CNY.
  if *closePrice>*preClose{stats.Up++}else if *closePrice<*preClose{stats.Down++}else{stats.Flat++}
  ratio:=marketLimitRatio(code,universe[code])
  if nearLimitPrice(*closePrice,*preClose,ratio,true){stats.LimitUp++}
  if nearLimitPrice(*closePrice,*preClose,ratio,false){stats.LimitDown++}
 }
 if stats.Active==0||stats.Active>stats.Total||stats.Up+stats.Down+stats.Flat!=stats.Active||!positiveFinite(stats.TotalAmountCNY){return nil,errors.New("Tushare 全市场统计未通过完整性校验")}
 stats.NoTrade=stats.Total-stats.Active
 return stats,nil
}

func fetchTushareMarketStats(ctx context.Context,token,day string)(*AllMarketStats,error){
 token=strings.TrimSpace(token);if token==""{return nil,errors.New("Tushare 未配置")}
 date,err:=time.Parse("2006-01-02",day);if err!=nil{return nil,errors.New("Tushare 市场统计日期无效")}
 params:=map[string]string{"list_status":"L"}
 basic,err:=callTushare(ctx,token,"stock_basic",params,"ts_code,name,exchange,list_date");if err!=nil{return nil,fmt.Errorf("Tushare stock_basic：%w",err)}
 daily,err:=callTushare(ctx,token,"daily",map[string]string{"trade_date":date.Format("20060102")},"ts_code,trade_date,close,pre_close,amount");if err!=nil{return nil,fmt.Errorf("Tushare daily：%w",err)}
 return buildTushareMarketStats(basic,daily,day)
}

func fetchAllMarketStats(parent context.Context,day string,now time.Time)(*AllMarketStats,error){
 eastCtx,cancel:=context.WithTimeout(parent,38*time.Second)
 east, eastErr:=fetchEastmoneyMarketStats(eastCtx,day,now);cancel()
 if eastErr==nil{return east,nil}
 token:=strings.TrimSpace(os.Getenv("TUSHARE_TOKEN"));if token==""{return nil,eastErr}
 tushareCtx,stop:=context.WithTimeout(parent,12*time.Second);defer stop()
 fallback,err:=fetchTushareMarketStats(tushareCtx,token,day)
 if err!=nil{return nil,fmt.Errorf("东方财富全市场快照失败：%v；Tushare 备用源失败：%w",eastErr,err)}
 return fallback,nil
}
