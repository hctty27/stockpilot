package main
import("encoding/json";"testing";"time";"strings";"fmt";"errors")
func TestNoticeExcerpt(t *testing.T){
 a:=Announcement{ID:"AN202410300123456789",Date:"2024-10-30"}
 v,e:=applyNoticeDetail(a,noticeDetail{ID:a.ID,Date:a.Date,Content:strings.Repeat("文",1300)})
 if e!=nil||len([]rune(v.Excerpt))!=1200||v.ExcerptStatus!="first_page_excerpt"{t.Fatalf("unexpected %+v %v",v,e)}
 if _,e=applyNoticeDetail(a,noticeDetail{ID:"wrong",Date:a.Date,Content:"text"});e==nil{t.Fatal("mismatch accepted")}
}
func TestBreadthMissingAndDuplicates(t *testing.T){
 loc:=time.FixedZone("CST",8*3600)
 ts:=time.Date(2024,10,30,15,0,0,0,loc).Unix()
 raw:=fmt.Sprintf(`[{"f13":1,"f12":"000001","f104":100,"f105":50,"f106":0,"f124":%d},{"f13":1,"f12":"000001","f104":100,"f105":50,"f106":0,"f124":%d},{"f13":0,"f12":"399001","f104":100,"f105":50,"f106":null,"f124":%d}]`,ts,ts,ts)
 var rows []map[string]json.RawMessage
 if e:=json.Unmarshal([]byte(raw),&rows);e!=nil{t.Fatal(e)}
 out:=parseBreadth(rows,"2024-10-30",loc)
 if len(out)!=1||out[0].Flat!=0||out[0].Up!=100{t.Fatalf("%+v",out)}
 if len(parseBreadth(rows,"2024-10-31",loc))!=0{t.Fatal("stale accepted")}
}
func TestSourceClassification(t *testing.T){
 if sourceCategory("https://api.telegram.org/botSECRET/sendMessage",true)!="Telegram"||sourceCategory("https://private.example/v1/chat/completions",true)!="AI"||sourceCategory("https://unknown.example",false)!=""{t.Fatal("wrong category")}
}
func TestSourceHealthCounters(t *testing.T){
 name:="test-source";defer func(){sourceStats.Lock();delete(sourceStats.rows,name);sourceStats.Unlock()}()
 recordSource(name,time.Now(),nil);recordSource(name,time.Now(),&httpStatusError{code:429});recordSource(name,time.Now(),errors.New("secret error"))
 sourceStats.Lock();v:=sourceStats.rows[name];sourceStats.Unlock()
 if v.Calls!=3||v.Success!=1||v.Failed!=2||v.Limited!=1||v.LastStatus!="error"{t.Fatalf("%+v",v)}
}
