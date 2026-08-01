package crawler

import (
	"log"
	"strings"
	"sync"

	"web-jstool/backend/agent"
	"web-jstool/backend/config"
)

// RuleEnhancer 规则增强器 — 自我进化引擎
type RuleEnhancer struct {
	agent  *agent.Agent
	cfg    *config.Config
	mu     sync.Mutex
	store  *Store
}

// NewRuleEnhancer 创建规则增强器
func NewRuleEnhancer(cfg *config.Config, store *Store) *RuleEnhancer {
	return &RuleEnhancer{
		agent: agent.New(),
		cfg:   cfg,
		store: store,
	}
}

// EnhanceFromScan 从扫描结果中增强规则
func (re *RuleEnhancer) EnhanceFromScan(result *ScanResult, rawData *RawScanData) (*agent.AnalysisResult, error) {
	if rawData == nil || len(rawData.RawURLs) == 0 {
		return nil, nil
	}

	// 采集清洗差异
	cleanedSet := make(map[string]bool)
	for _, u := range result.URLList {
		cleanedSet[u.URL] = true
	}

	var filteredURLs []string
	for _, rawURL := range rawData.RawURLs {
		if !cleanedSet[rawURL] {
			filteredURLs = append(filteredURLs, rawURL)
		}
	}

	if len(filteredURLs) == 0 {
		log.Printf("[Enhancer] 无清洗差异，跳过增强")
		return nil, nil
	}

	log.Printf("[Enhancer] 发现 %d 条被过滤URL，开始AI分析...", len(filteredURLs))

	// 构建输入
	input := &agent.AnalysisInput{
		TargetURL:    result.URL,
		RawURLs:      rawData.RawURLs,
		CleanedURLs:  re.urlResultsToStrings(result.URLList),
		FilteredURLs: filteredURLs,
		CurrentRules: struct {
			URLFind  []string            `json:"url_find"`
			InfoFind map[string][]string `json:"info_find"`
		}{
			URLFind:  re.cfg.URLFind,
			InfoFind: re.cfg.InfoFind,
		},
	}

	// 调用AI分析
	analysisResult, err := re.agent.AnalyzeCleanDiff(input)
	if err != nil {
		log.Printf("[Enhancer] AI分析失败: %v", err)
		return nil, err
	}

	// 过滤有效建议
	validSuggestions := re.agent.FilterValidSuggestions(analysisResult.Suggestions)
	log.Printf("[Enhancer] AI返回 %d 条建议，有效 %d 条", len(analysisResult.Suggestions), len(validSuggestions))

	// 自动入库
	re.applySuggestions(validSuggestions)

	return analysisResult, nil
}

// applySuggestions 应用规则建议到配置
func (re *RuleEnhancer) applySuggestions(suggestions []agent.RuleSuggestion) {
	re.mu.Lock()
	defer re.mu.Unlock()

	for _, s := range suggestions {
		switch s.Category {
		case "url_find":
			if !re.ruleExists(re.cfg.URLFind, s.Pattern) {
				re.cfg.URLFind = append(re.cfg.URLFind, s.Pattern)
				log.Printf("[Enhancer] +url_find: %s", s.Description)
			}
		case "info_find":
			// 自动分配到合适的info_find类别
			infoType := re.classifyInfoType(s)
			if re.cfg.InfoFind == nil {
				re.cfg.InfoFind = make(map[string][]string)
			}
			if !re.ruleExists(re.cfg.InfoFind[infoType], s.Pattern) {
				re.cfg.InfoFind[infoType] = append(re.cfg.InfoFind[infoType], s.Pattern)
				log.Printf("[Enhancer] +info_find[%s]: %s", infoType, s.Description)
			}
		case "clean_url":
			// clean_url 类型直接记录到日志，提示人工review
			log.Printf("[Enhancer] clean_url建议(需人工review): %s → %s", s.Description, s.Pattern)
		case "dangerous_routes":
			route := strings.TrimSpace(s.Pattern)
			if route != "" && !re.ruleExistsStr(re.cfg.DangerousRoutes, route) {
				re.cfg.DangerousRoutes = append(re.cfg.DangerousRoutes, route)
				log.Printf("[Enhancer] +dangerous_route: %s", route)
			}
		}
	}

	// 持久化到文件
	if err := config.SaveConfig("config.yaml", re.cfg); err != nil {
		log.Printf("[Enhancer] 配置持久化失败: %v", err)
	} else {
		log.Printf("[Enhancer] 配置已持久化 (%d条新规则)", len(suggestions))
	}
}

func (re *RuleEnhancer) ruleExists(existing []string, pattern string) bool {
	for _, e := range existing {
		if strings.TrimSpace(e) == strings.TrimSpace(pattern) {
			return true
		}
	}
	return false
}

func (re *RuleEnhancer) ruleExistsStr(existing []string, s string) bool {
	for _, e := range existing {
		if strings.EqualFold(strings.TrimSpace(e), strings.TrimSpace(s)) {
			return true
		}
	}
	return false
}

func (re *RuleEnhancer) classifyInfoType(s agent.RuleSuggestion) string {
	desc := strings.ToLower(s.Description)
	switch {
	case strings.Contains(desc, "密码") || strings.Contains(desc, "password"):
		return "password"
	case strings.Contains(desc, "key") || strings.Contains(desc, "token") || strings.Contains(desc, "凭证"):
		return "api_key"
	case strings.Contains(desc, "数据库") || strings.Contains(desc, "mysql") || strings.Contains(desc, "redis"):
		return "db_conn"
	case strings.Contains(desc, "内网") || strings.Contains(desc, "ip"):
		return "internal_ip"
	case strings.Contains(desc, "aws") || strings.Contains(desc, "ak"):
		return "aws_key"
	case strings.Contains(desc, "github") || strings.Contains(desc, "git"):
		return "github_token"
	default:
		return "other"
	}
}

func (re *RuleEnhancer) urlResultsToStrings(urls []URLResult) []string {
	var s []string
	for _, u := range urls {
		s = append(s, u.URL)
	}
	return s
}

// RawScanData 原始扫描数据（清洗前）
type RawScanData struct {
	RawURLs  []string `json:"raw_urls"`
	RawInfos []string `json:"raw_infos"`
}

// CollectRawData 从引擎收集原始数据
func (e *Engine) CollectRawData(taskID string) *RawScanData {
	e.mu.RLock()
	r := e.memCache[taskID]
	e.mu.RUnlock()
	if r == nil {
		return nil
	}
	// 注意：当前引擎在清洗前就做了去重和过滤，所以这里的RawURLs需要在crawlPage层面采集
	// 暂时用URLList作为近似（后续在crawlPage加raw_urls采集）
	return &RawScanData{
		RawURLs: e.urlResultsToStrings(r.URLList),
	}
}

func (e *Engine) urlResultsToStrings(urls []URLResult) []string {
	var s []string
	for _, u := range urls {
		s = append(s, u.URL)
	}
	return s
}