package main

import (
 "encoding/json"
 "io"
 "strings"
 "unicode/utf8"
)

type ResearchReport struct {
 Summary string `json:"summary"`
 Trend string `json:"trend"`
 Positives []string `json:"positives"`
 Negatives []string `json:"negatives"`
 Risks []string `json:"risks"`
 Watch []string `json:"watch"`
 Limitations string `json:"limitations"`
 Forecast5D string `json:"forecast_5d,omitempty"`
}
func appendWarning(old,msg string)string{
 if strings.TrimSpace(old)==""{return msg}
 return old+"；"+msg
}
func parseResearch(raw string)*ResearchReport{
 s:=strings.TrimSpace(raw)
 if len(s)>128<<10{return nil}
 if strings.HasPrefix(s,"```json\n")&&strings.HasSuffix(s,"```"){s=strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(s,"```json\n"),"```"))}else if strings.HasPrefix(s,"```\n")&&strings.HasSuffix(s,"```"){s=strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(s,"```\n"),"```"))}
 var r ResearchReport
 d:=json.NewDecoder(strings.NewReader(s));d.DisallowUnknownFields()
 if e:=d.Decode(&r);e!=nil{return nil}
 if r.Forecast5D!=""&&r.Forecast5D!="up"&&r.Forecast5D!="down"&&r.Forecast5D!="uncertain"{return nil}
 var trailing any
 if e:=d.Decode(&trailing);e!=io.EOF{return nil}
 valid:=func(s string)bool{return strings.TrimSpace(s)!=""&&utf8.RuneCountInString(s)<=4000}
 if !valid(r.Summary)||!valid(r.Trend)||!valid(r.Limitations){return nil}
 for _,list:=range [][]string{r.Positives,r.Negatives,r.Risks,r.Watch}{
  if list==nil||len(list)>12{return nil}
  for _,v:=range list{if !valid(v){return nil}}
 }
 return &r
}
func(r ResearchReport)text()string{
 var b strings.Builder
 b.WriteString("核心结论\n"+r.Summary+"\n\n趋势与技术面\n"+r.Trend)
 for _,section:=range []struct{title string;items []string}{{"已知利好",r.Positives},{"已知利空",r.Negatives},{"关键风险",r.Risks},{"观察条件",r.Watch}}{
  b.WriteString("\n\n"+section.title+"\n")
  if len(section.items)==0{b.WriteString("暂无明确依据");continue}
  for i,v:=range section.items{if i>0{b.WriteByte('\n')};b.WriteString("• "+v)}
 }
 if r.Forecast5D!=""{label:=map[string]string{"up":"偏上行","down":"偏下行","uncertain":"不确定"}[r.Forecast5D];b.WriteString("\n\n后续五个有效日线方向假设："+label+"（非保证）")}
 b.WriteString("\n\n数据局限\n"+r.Limitations)
 return b.String()
}
