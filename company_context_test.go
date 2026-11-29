package main

import (
	"encoding/json"
	"testing"
)

func TestParseFinancials(t *testing.T){
	var rows []map[string]json.RawMessage
	raw:=`[{"SECURITY_CODE":"002185","REPORTDATE":"2024-09-30 00:00:00","NOTICE_DATE":"2024-10-30","TOTAL_OPERATE_INCOME":123456,"PARENT_NETPROFIT":"-120","WEIGHTAVG_ROE":0,"BASIC_EPS":"-","XSMLL":null},{"SECURITY_CODE":"002185","REPORTDATE":"2024-09-30","NOTICE_DATE":"2024-10-29","TOTAL_OPERATE_INCOME":9},{"SECURITY_CODE":"600105","REPORTDATE":"2024-12-31","NOTICE_DATE":"2025-03-31","TOTAL_OPERATE_INCOME":9},{"SECURITY_CODE":"002185","REPORTDATE":"2024-06-30","NOTICE_DATE":"2024-08-20","BASIC_EPS":0.12},{"SECURITY_CODE":"002185","REPORTDATE":"2099-06-30","NOTICE_DATE":"2099-08-20","BASIC_EPS":1},{"SECURITY_CODE":"002185","REPORTDATE":"2024-03-31","BASIC_EPS":1}]`
	if err:=json.Unmarshal([]byte(raw),&rows);err!=nil{t.Fatal(err)}
	out:=parseFinancials(rows,"002185")
	if len(out)!=2{t.Fatalf("unexpected rows: %+v",out)}
	v:=out[0]
	if v.Period!="2024-09-30"||v.Revenue==nil||*v.Revenue!=123456||v.NetProfit==nil||*v.NetProfit != -120||v.ROE==nil||*v.ROE!=0||v.EPS!=nil||v.GrossMargin!=nil{t.Fatalf("unexpected financial row: %+v",v)}
}

func TestParseAnnouncements(t *testing.T){
	var rows []announcementRow
	raw:=`[{"art_code":"AN202410300123456789","title":"季报","notice_date":"2024-10-30 00:00:00","codes":[{"stock_code":"002185"}]},{"art_code":"AN202410300123456789","title":"重复","notice_date":"2024-10-30"},{"art_code":"AN202410310123456789","title":"其他公司","notice_date":"2024-10-31","codes":[{"stock_code":"600105"}]},{"art_code":"../../invalid","title":"无效","notice_date":"2024-10-30"},{"art_code":"AN202410290123456789","title":"回购","notice_date":"2024-10-29"}]`
	if err:=json.Unmarshal([]byte(raw),&rows);err!=nil{t.Fatal(err)}
	out:=parseAnnouncements(rows,"002185")
	if len(out)!=2||out[0].Title!="季报"||out[0].Date!="2024-10-30"||out[0].URL!="https://data.eastmoney.com/notices/detail/002185/AN202410300123456789.html"||out[1].Title!="回购"{t.Fatalf("unexpected notices: %+v",out)}
}
