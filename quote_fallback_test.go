package main
import("context";"errors";"strings";"testing")
func TestTencentQuoteParse(t *testing.T){
 f:=make([]string,54);f[2]="600105";f[3]="12.5";f[30]="20261127150000";f[32]="-1.2";f[37]="100";f[45]="50";f[46]="2";f[52]="20"
 body:="v_sh600105=\""+strings.Join(f,"~")+"\";"
 q,_,e:=parseTencentQuotes(body,"600105")
 if e==nil||q==nil||*q.Price!=12.5||*q.Amount!=1e6||*q.MarketCap!=5e9||*q.PE!=20||q.Source!="腾讯财经"{t.Fatalf("unexpected: %+v %v",q,e)}
}
func TestQuoteFallback(t *testing.T){
 p:=func(v float64)*float64{return &v}
 primary:=func(context.Context,string)(*MarketQuote,[]MarketQuote,error){return &MarketQuote{Price:p(10),Change:p(1),Source:"primary"},[]MarketQuote{{Code:"000001",Price:p(100),Change:p(1)}},errors.New("partial")}
 backup:=func(context.Context,string)(*MarketQuote,[]MarketQuote,error){return &MarketQuote{Price:p(12),Change:p(2)},[]MarketQuote{{Code:"000001",Price:p(110),Change:p(1)},{Code:"399001",Price:p(200),Change:p(1)},{Code:"399006",Price:p(300),Change:p(1)}},nil}
 q,i,e:=quoteFallback(context.Background(),"600105",primary,backup)
 if e!=nil||*q.Price!=10||len(i)!=3||*i[0].Price!=100{t.Fatalf("unexpected: %+v %+v %v",q,i,e)}
}
