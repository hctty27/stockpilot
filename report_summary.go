package main

import "time"

type ReportSummary struct {
 ID string `json:"id"`
 Stock Stock `json:"stock"`
 Created time.Time `json:"created"`
 Status string `json:"status"`
 Error string `json:"error,omitempty"`
 Warning string `json:"warning,omitempty"`
 Source string `json:"source,omitempty"`
 LastDate string `json:"last_date,omitempty"`
 Indicators Indicators `json:"indicators"`
}
func summarizeReports(reports []Report)[]ReportSummary{
 out:=make([]ReportSummary,0,len(reports))
 for _,r:=range reports{
  v:=ReportSummary{ID:r.ID,Stock:r.Stock,Created:r.Created,Status:r.Status,Error:r.Error,Warning:r.Warning,Source:r.Source,Indicators:r.Indicators}
  if len(r.Bars)>0{v.LastDate=r.Bars[len(r.Bars)-1].Date}
  out=append(out,v)
 }
 return out
}
