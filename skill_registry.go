package main

import (
	"embed"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"
)

//go:embed skills/*.yaml
var builtinSkillFiles embed.FS

const (
	maxSkillFiles        = 100
	maxSkillFileBytes    = 64 << 10
	maxSkillInstructions = 10000
)

var skillIDPattern = regexp.MustCompile("^[a-z][a-z0-9_]{1,63}$")

var allowedSkillCategories = map[string]bool{
	"trend": true, "pattern": true, "reversal": true,
	"framework": true, "quant": true, "event": true,
}

var allowedSkillEvidence = map[string]bool{
	"daily_bars": true, "technical": true, "quant_factors": true,
	"fundamentals": true, "market_context": true, "news": true,
	"announcements": true, "risk": true,
}

var allowedSkillRegimes = map[string]bool{
	"trending_up": true, "trending_down": true, "sideways": true,
	"volatile": true, "sector_hot": true, "volatility_squeeze": true,
	"oversold_rebound": true, "overbought_extension": true,
}

type SkillDefinition struct {
	Name             string   `yaml:"name" json:"name"`
	Version          string   `yaml:"version" json:"version"`
	DisplayName      string   `yaml:"display_name" json:"display_name"`
	Description      string   `yaml:"description" json:"description"`
	Category         string   `yaml:"category" json:"category"`
	Enabled          bool     `yaml:"enabled" json:"enabled"`
	UserInvocable    bool     `yaml:"user_invocable" json:"user_invocable"`
	DefaultActive    bool     `yaml:"default_active" json:"default_active"`
	DefaultRouter    bool     `yaml:"default_router" json:"default_router"`
	DefaultPriority  int      `yaml:"default_priority" json:"default_priority"`
	MarketRegimes    []string `yaml:"market_regimes" json:"market_regimes"`
	RequiredEvidence []string `yaml:"required_evidence" json:"required_evidence"`
	Aliases          []string `yaml:"aliases" json:"aliases"`
	Instructions     string   `yaml:"instructions" json:"instructions"`
	Source           string   `yaml:"-" json:"source,omitempty"`
}

type SkillDiagnostic struct {
	SkillID string `json:"skill_id,omitempty"`
	Reason  string `json:"reason"`
	Message string `json:"message,omitempty"`
}

type SkillRegistry struct {
	byID map[string]SkillDefinition
}

type SkillRouteRequest struct {
	RequestedIDs []string
	Regime       string
	MaxCount     int
}

type SkillRouter struct {
	registry *SkillRegistry
}

func loadSkillRegistry(customDir string) (*SkillRegistry, []SkillDiagnostic, error) {
	registry := &SkillRegistry{byID: make(map[string]SkillDefinition)}
	diagnostics := make([]SkillDiagnostic, 0)

	entries, err := fs.Glob(builtinSkillFiles, "skills/*.yaml")
	if err != nil {
		return nil, nil, fmt.Errorf("读取内置 Skill 列表失败：%w", err)
	}
	sort.Strings(entries)
	for _, name := range entries {
		data, readErr := builtinSkillFiles.ReadFile(name)
		if readErr != nil {
			return nil, nil, fmt.Errorf("读取内置 Skill %s 失败：%w", name, readErr)
		}
		skill, parseErr := parseSkillDefinition(data, name)
		if parseErr != nil {
			return nil, nil, fmt.Errorf("内置 Skill %s 无效：%w", name, parseErr)
		}
		registry.byID[skill.Name] = skill
	}

	customDir = strings.TrimSpace(customDir)
	if customDir == "" {
		return registry, diagnostics, nil
	}
	info, statErr := os.Stat(customDir)
	if statErr != nil {
		diagnostics = append(diagnostics, SkillDiagnostic{
			Reason: "custom_directory_unavailable",
			Message: "自定义 Skill 目录不可用，继续使用内置策略",
		})
		return registry, diagnostics, nil
	}
	if !info.IsDir() {
		diagnostics = append(diagnostics, SkillDiagnostic{
			Reason: "custom_directory_invalid",
			Message: "自定义 Skill 路径不是目录，继续使用内置策略",
		})
		return registry, diagnostics, nil
	}

	customIDs := make(map[string]bool)
	fileCount := 0
	walkErr := filepath.WalkDir(customDir, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			diagnostics = append(diagnostics, SkillDiagnostic{
				Reason: "custom_file_unavailable",
				Message: "自定义 Skill 文件读取失败",
			})
			return nil
		}
		if entry.IsDir() || entry.Type()&os.ModeSymlink != 0 {
			return nil
		}
		ext := strings.ToLower(filepath.Ext(entry.Name()))
		if ext != ".yaml" && ext != ".yml" {
			return nil
		}
		fileCount++
		if fileCount > maxSkillFiles {
			return errors.New("自定义 Skill 文件数量超过上限")
		}
		info, infoErr := entry.Info()
		if infoErr != nil || !info.Mode().IsRegular() || info.Size() <= 0 || info.Size() > maxSkillFileBytes {
			diagnostics = append(diagnostics, SkillDiagnostic{
				Reason: "custom_file_invalid",
				Message: "自定义 Skill 文件类型或大小无效",
			})
			return nil
		}
		data, readErr := os.ReadFile(path)
		if readErr != nil {
			diagnostics = append(diagnostics, SkillDiagnostic{
				Reason: "custom_file_unavailable",
				Message: "自定义 Skill 文件读取失败",
			})
			return nil
		}
		skill, parseErr := parseSkillDefinition(data, path)
		if parseErr != nil {
			diagnostics = append(diagnostics, SkillDiagnostic{
				Reason: "custom_skill_invalid",
				Message: "自定义 Skill 定义无效，已跳过",
			})
			return nil
		}
		if customIDs[skill.Name] {
			diagnostics = append(diagnostics, SkillDiagnostic{
				SkillID: skill.Name,
				Reason: "duplicate_custom_skill",
				Message: "自定义 Skill 标识重复，后续文件已跳过",
			})
			return nil
		}
		customIDs[skill.Name] = true
		registry.byID[skill.Name] = skill
		return nil
	})
	if walkErr != nil {
		diagnostics = append(diagnostics, SkillDiagnostic{
			Reason: "custom_directory_limit",
			Message: "自定义 Skill 目录超过文件数量上限，已停止继续加载",
		})
	}
	return registry, diagnostics, nil
}

func parseSkillDefinition(data []byte, source string) (SkillDefinition, error) {
	var skill SkillDefinition
	if len(data) == 0 || len(data) > maxSkillFileBytes {
		return skill, errors.New("Skill 文件大小无效")
	}
	decoder := yaml.NewDecoder(strings.NewReader(string(data)))
	decoder.KnownFields(true)
	if err := decoder.Decode(&skill); err != nil {
		return skill, err
	}
	var trailing any
	if err := decoder.Decode(&trailing); err != io.EOF {
		if err == nil {
			return skill, errors.New("Skill 文件只允许一个 YAML 文档")
		}
		return skill, err
	}
	if err := validateSkillDefinition(skill); err != nil {
		return skill, err
	}
	if skill.Version == "" {
		skill.Version = "1.0.0"
	}
	skill.Source = source
	return skill, nil
}

func validateSkillDefinition(skill SkillDefinition) error {
	if !skillIDPattern.MatchString(skill.Name) {
		return errors.New("name 必须是小写字母开头的标识符")
	}
	if strings.TrimSpace(skill.DisplayName) == "" || len([]rune(skill.DisplayName)) > 80 {
		return errors.New("display_name 不能为空且最多 80 个字符")
	}
	if strings.TrimSpace(skill.Description) == "" || len([]rune(skill.Description)) > 280 {
		return errors.New("description 不能为空且最多 280 个字符")
	}
	if !allowedSkillCategories[skill.Category] {
		return errors.New("category 不受支持")
	}
	if strings.TrimSpace(skill.Instructions) == "" || len([]rune(skill.Instructions)) > maxSkillInstructions {
		return errors.New("instructions 不能为空且不能超过 10000 个字符")
	}
	if skill.Version != "" && (len(skill.Version) > 40 || strings.ContainsAny(skill.Version, "\r\n")) {
		return errors.New("version 格式无效")
	}
	if skill.DefaultPriority < 0 || skill.DefaultPriority > 1000 {
		return errors.New("default_priority 必须在 0 至 1000 之间")
	}
	if len(skill.Aliases) > 20 || len(skill.MarketRegimes) > 12 || len(skill.RequiredEvidence) == 0 || len(skill.RequiredEvidence) > len(allowedSkillEvidence) {
		return errors.New("Skill 列表字段超过数量上限")
	}
	seen := make(map[string]bool)
	for _, value := range skill.MarketRegimes {
		if !allowedSkillRegimes[value] || seen[value] {
			return errors.New("market_regimes 包含未知或重复值")
		}
		seen[value] = true
	}
	clear(seen)
	for _, value := range skill.RequiredEvidence {
		if !allowedSkillEvidence[value] || seen[value] {
			return errors.New("required_evidence 包含未知或重复值")
		}
		seen[value] = true
	}
	clear(seen)
	for _, value := range skill.Aliases {
		value = strings.TrimSpace(value)
		if value == "" || len([]rune(value)) > 40 || seen[value] {
			return errors.New("aliases 包含空值、过长或重复值")
		}
		seen[value] = true
	}
	return nil
}

func (r *SkillRegistry) Get(id string) (SkillDefinition, bool) {
	if r == nil {
		return SkillDefinition{}, false
	}
	skill, ok := r.byID[id]
	return skill, ok
}

func (r *SkillRegistry) List() []SkillDefinition {
	if r == nil {
		return []SkillDefinition{}
	}
	out := make([]SkillDefinition, 0, len(r.byID))
	for _, skill := range r.byID {
		out = append(out, skill)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].DefaultPriority != out[j].DefaultPriority {
			return out[i].DefaultPriority < out[j].DefaultPriority
		}
		return out[i].Name < out[j].Name
	})
	return out
}

func (r *SkillRegistry) Router() *SkillRouter {
	return &SkillRouter{registry: r}
}

func (r *SkillRouter) Select(request SkillRouteRequest) ([]SkillDefinition, []SkillDiagnostic) {
	if r == nil || r.registry == nil {
		return []SkillDefinition{}, []SkillDiagnostic{{Reason: "registry_unavailable", Message: "Skill 注册中心不可用"}}
	}
	maxCount := request.MaxCount
	if maxCount < 1 || maxCount > 4 {
		maxCount = 4
	}
	all := r.registry.List()
	selected := make([]SkillDefinition, 0, maxCount)
	diagnostics := make([]SkillDiagnostic, 0)
	seen := make(map[string]bool)
	byAlias := make(map[string]SkillDefinition, len(all)*2)
	for _, skill := range all {
		byAlias[skill.Name] = skill
	}
	for _, skill := range all {
		for _, alias := range skill.Aliases {
			if _, exists := byAlias[alias]; !exists {
				byAlias[alias] = skill
			}
		}
	}
	appendSkill := func(skill SkillDefinition, explicit bool) {
		if len(selected) >= maxCount || seen[skill.Name] {
			return
		}
		if !skill.Enabled {
			if explicit {
				diagnostics = append(diagnostics, SkillDiagnostic{SkillID: skill.Name, Reason: "skill_disabled"})
			}
			return
		}
		if explicit && !skill.UserInvocable {
			diagnostics = append(diagnostics, SkillDiagnostic{SkillID: skill.Name, Reason: "not_user_invocable"})
			return
		}
		selected = append(selected, skill)
		seen[skill.Name] = true
	}

	if len(request.RequestedIDs) > 0 {
		for _, requested := range request.RequestedIDs {
			requested = strings.TrimSpace(requested)
			skill, ok := byAlias[requested]
			if !ok {
				diagnostics = append(diagnostics, SkillDiagnostic{SkillID: requested, Reason: "unknown_requested_skill"})
				continue
			}
			appendSkill(skill, true)
		}
		return selected, diagnostics
	}

	for _, skill := range all {
		if !skill.DefaultRouter || !skill.DefaultActive {
			continue
		}
		if len(skill.MarketRegimes) > 0 && !containsString(skill.MarketRegimes, request.Regime) {
			continue
		}
		appendSkill(skill, false)
	}
	for _, skill := range all {
		if len(selected) >= maxCount {
			break
		}
		if skill.DefaultRouter {
			appendSkill(skill, false)
		}
	}
	return selected, diagnostics
}

func containsString(values []string, target string) bool {
	for _, value := range values {
		if value == target {
			return true
		}
	}
	return false
}
