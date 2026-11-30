package main

type AgentDegradation struct {
 Role string `json:"role"`
 Status string `json:"status"`
}
type AgentDecisionAudit struct {
 Version string `json:"version"`
 Status string `json:"status"`
 UpRoles []string `json:"up_roles"`
 DownRoles []string `json:"down_roles"`
 UncertainRoles []string `json:"uncertain_roles"`
 Degraded []AgentDegradation `json:"degraded"`
 RuleStatus string `json:"rule_status,omitempty"`
 RuleSignal string `json:"rule_signal,omitempty"`
 RiskLevel string `json:"risk_level,omitempty"`
 ModelForecast string `json:"model_forecast,omitempty"`
 FinalForecast string `json:"final_forecast,omitempty"`
 Overridden bool `json:"overridden"`
}
func buildAgentDecisionAudit(t *AgentTrace,d *DecisionDashboard)*AgentDecisionAudit{
 a:=&AgentDecisionAudit{Version:"agent-direction-audit-v1",Status:"pending",UpRoles:[]string{},DownRoles:[]string{},UncertainRoles:[]string{},Degraded:[]AgentDegradation{}}
 if d!=nil&&d.Strategies!=nil{a.RuleStatus=d.Strategies.Status;a.RuleSignal=d.Strategies.FinalSignal}
 for _,s:=range t.Stages{
  if s.Status!="ok"{a.Degraded=append(a.Degraded,AgentDegradation{Role:s.ID,Status:s.Status});continue}
  if s.ID=="risk"{a.RiskLevel=s.RiskLevel;continue}
  switch s.Direction{case "up":a.UpRoles=append(a.UpRoles,s.ID);case "down":a.DownRoles=append(a.DownRoles,s.ID);case "uncertain":a.UncertainRoles=append(a.UncertainRoles,s.ID)}
 }
 return a
}
// Called once after the final report response is parsed, including failure.
func finishAgentDecision(r *ResearchReport,t *AgentTrace,stale bool){
 if t==nil{return}
 if t.Audit==nil{t.Audit=buildAgentDecisionAudit(t,nil)}
 a:=t.Audit
 if r==nil{a.Status="failed";a.ModelForecast="";a.FinalForecast="";a.Overridden=false;return}
 a.ModelForecast=r.Forecast5D
 if r.Forecast5D==""{r.Forecast5D="uncertain"}
 if stale{t.ForcedUncertain=true;t.GuardReasons=append(t.GuardReasons,"综合报告完成时最新日线与预期已完成交易日不一致")}
 applyAgentGuard(r,t)
 a.FinalForecast=r.Forecast5D
 a.Overridden=a.ModelForecast!=a.FinalForecast
 a.Status="done"
}
