package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

// AI credentials are local administrator secrets. Do not return the key from APIs.
type AIConfig struct {
	BaseURL string `json:"base_url"`
	Model string `json:"model"`
	APIKey string `json:"api_key"`
	AgentMode string `json:"agent_mode,omitempty"`
}
var aiHTTPClient = &http.Client{Timeout:45*time.Second,CheckRedirect:func(*http.Request,[]*http.Request)error{return http.ErrUseLastResponse}}

func validAgentMode(mode string) bool {
	switch mode {
	case "single", "multi", "multi_tools":
		return true
	default:
		return false
	}
}

func effectiveAgentMode(configured string) string {
	mode := strings.ToLower(strings.TrimSpace(configured))
	if mode == "" {
		mode = strings.ToLower(strings.TrimSpace(os.Getenv("AI_AGENT_MODE")))
	}
	if validAgentMode(mode) {
		return mode
	}
	return "single"
}

func (c AIConfig) validate() error {
	if c.AgentMode != "" && !validAgentMode(c.AgentMode) {
		return errors.New("分析模式必须是 single、multi 或 multi_tools")
	}
	u,e:=url.Parse(c.BaseURL)
	if e!=nil || u.Hostname()=="" || (u.Scheme!="http" && u.Scheme!="https") || u.User!=nil || u.RawQuery!="" || u.Fragment!="" || u.Opaque!="" || strings.ContainsAny(c.BaseURL,"\r\n\t ") {
		return errors.New("请输入有效的 HTTP/HTTPS API Base URL，不含凭据、查询参数或片段")
	}
	if strings.TrimSpace(c.Model)=="" || len(c.Model)>200 || strings.ContainsAny(c.Model,"\r\n") || strings.TrimSpace(c.APIKey)=="" || len(c.APIKey)>4096 || strings.ContainsAny(c.APIKey,"\r\n") {return errors.New("请输入模型名称及有效 API Key")}
	return nil
}
func (a *App) aiConfigLocked() AIConfig {
	if a.state.AI != nil {
		c := *a.state.AI
		c.AgentMode = effectiveAgentMode(c.AgentMode)
		return c
	}
	return AIConfig{
		BaseURL: os.Getenv("AI_BASE_URL"),
		Model: os.Getenv("AI_MODEL"),
		APIKey: os.Getenv("AI_API_KEY"),
		AgentMode: effectiveAgentMode(""),
	}
}
func aiPublic(c AIConfig) map[string]any {
	return map[string]any{
		"base_url": c.BaseURL,
		"model": c.Model,
		"has_key": c.APIKey != "",
		"configured": c.validate() == nil,
		"agent_mode": effectiveAgentMode(c.AgentMode),
	}
}
func testAI(ctx context.Context,c AIConfig) error {
	if e:=c.validate();e!=nil{return e}
	var res struct{Choices []struct{Message struct{Content string `json:"content"`} `json:"message"`} `json:"choices"`}
	err:=readJSONWithClient(ctx,aiHTTPClient,"POST",strings.TrimRight(c.BaseURL,"/")+"/chat/completions",c.APIKey,map[string]any{"model":c.Model,"messages":[]map[string]string{{"role":"user","content":"Reply with OK."}}},&res)
	if err!=nil{return err}
	if len(res.Choices)==0 || strings.TrimSpace(res.Choices[0].Message.Content)=="" {return errors.New("模型没有返回有效文本")}
	return nil
}
func (a *App) aiSettings(w http.ResponseWriter,r *http.Request){
	switch {
	case r.Method=="GET" && r.URL.Path=="/api/settings/ai":
		a.mu.Lock();c:=a.aiConfigLocked();a.mu.Unlock()
		write(w,200,aiPublic(c))
	case r.Method=="PUT" && r.URL.Path=="/api/settings/ai":
		var input struct {
			BaseURL string `json:"base_url"`
			Model string `json:"model"`
			APIKey *string `json:"api_key"`
			AgentMode *string `json:"agent_mode"`
		}
		if e:=json.NewDecoder(http.MaxBytesReader(w,r.Body,8192)).Decode(&input);e!=nil {fail(w,400,"配置格式错误");return}
		a.mu.Lock();defer a.mu.Unlock()
		if a.busy || a.screeningBusy {fail(w,409,"分析或选股执行期间不能修改 AI 渠道");return}
		c:=a.aiConfigLocked()
		c.BaseURL=strings.TrimRight(strings.TrimSpace(input.BaseURL),"/")
		c.Model=strings.TrimSpace(input.Model)
		if input.APIKey != nil {
			c.APIKey = strings.TrimSpace(*input.APIKey)
		}
		if input.AgentMode != nil {
			c.AgentMode = strings.ToLower(strings.TrimSpace(*input.AgentMode))
			if !validAgentMode(c.AgentMode) {
				fail(w, 400, "分析模式必须是 single、multi 或 multi_tools")
				return
			}
		}
		if e:=c.validate();e!=nil {fail(w,400,e.Error());return}
		old:=a.state.AI
		a.state.AI=&c
		if e:=a.save();e!=nil {a.state.AI=old;fail(w,500,"配置保存失败");return}
		write(w,200,aiPublic(c))
	case r.Method=="POST" && r.URL.Path=="/api/settings/ai/test":
		a.mu.Lock();c:=a.aiConfigLocked();busy:=a.busy||a.screeningBusy;a.mu.Unlock()
		if busy {fail(w,409,"分析执行期间请勿测试 AI");return}
		ctx,cancel:=context.WithTimeout(r.Context(),20*time.Second);defer cancel()
		if e:=testAI(ctx,c);e!=nil {fail(w,502,e.Error());return}
		write(w,200,map[string]bool{"ok":true})
	default:fail(w,404,"接口不存在")
	}
}
