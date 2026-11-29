package main

import (
	"encoding/json"
	"testing"
)
func TestMarketQuoteMissingValues(t *testing.T){
	var row map[string]json.RawMessage
	if e:=json.Unmarshal([]byte(`{"f12":"002185","f2":14.25,"f3":"-1.2","f9":"-","f23":null,"f8":0}`),&row);e!=nil{t.Fatal(e)}
	q:=decodeQuote(row)
	if q.Code!="002185"||q.Price==nil||*q.Price!=14.25||q.Change==nil||*q.Change != -1.2||q.PE!=nil||q.PB!=nil||q.Turnover==nil||*q.Turnover!=0{t.Fatalf("unexpected quote: %+v",q)}
}
func TestParseFlows(t *testing.T){
	out:=parseFlows([]string{"2026-11-27,-100,1,2,3,4","invalid,5,1,2,3,4","2026-11-26,0,1,2,-,5","2026-11-27,999,1,2,3,4","2026-11-25,-,1,2,3,4"})
	if len(out)!=2||out[0].Date!="2026-11-26"||out[0].Main!=0||out[0].Large!=nil||out[1].Main != -100||out[1].SuperLarge==nil||*out[1].SuperLarge!=4{t.Fatalf("unexpected flows: %+v",out)}
}
func TestEastSecID(t *testing.T){
	if eastSecID("600105")!="1.600105"||eastSecID("002185")!="0.002185"{t.Fatal("incorrect market mapping")}
}
