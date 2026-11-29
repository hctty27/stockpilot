package main
import("encoding/json";"testing")
func TestParseCodeTable(t *testing.T){
 var rows []codeTableRow
 raw:=`[{"code":"600105","shortName":"永鼎股份","market":1,"securityTypeName":"沪A"},{"code":"002185","shortName":"华天科技","market":"0","securityTypeName":"深A"},{"code":"000001","shortName":"上证指数","market":1,"securityTypeName":"指数"},{"code":"600105","shortName":"重复","market":1,"securityTypeName":"沪A"},{"code":"000001","shortName":"指数","market":0,"securityTypeName":"指数"}]`
 if e:=json.Unmarshal([]byte(raw),&rows);e!=nil{t.Fatal(e)}
 out:=parseCodeTable(rows)
 if len(out)!=2||out[0].Code!="600105"||out[1].Code!="002185"{t.Fatalf("unexpected: %+v",out)}
}
func TestParseSuggestions(t *testing.T){
 out:=parseSuggestions([]suggestRow{{"600105","永鼎股份","AStock","1.600105"},{"000001","上证指数","Index","1.000001"},{"600105","重复","AStock","1.600105"},{"002185","华天科技","AStock","1.002185"}})
 if len(out)!=1||out[0].Code!="600105"{t.Fatalf("unexpected: %+v",out)}
}
func TestNormalizeSearch(t *testing.T){
 if q,ok:=normalizeSearch(" YDGF ");!ok||q!="ydgf"{t.Fatal("pinyin rejected")}
 if _,ok:=normalizeSearch("华天科技");!ok{t.Fatal("Chinese rejected")}
 if _,ok:=normalizeSearch("https://example.com");ok{t.Fatal("URL accepted")}
}
