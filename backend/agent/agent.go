package agent

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"regexp"
	"strings"
	"time"

	"web-jstool/backend/config"
)

// Config AI Agent 配置
type Config struct {
	Endpoint string `json:"endpoint"`
	APIKey   string `json:"api_key"`
	Model    string `json:"model"`
}

// RuleSuggestion AI 提炼的规则建议
type RuleSuggestion struct {
	Category    string `json:"category"`    // url_find / info_find / clean_url / dangerous_routes
	Pattern     string `json:"pattern"`     // 正则表达式
	Description string `json:"description"` // 规则说明
	Confidence  int    `json:"confidence"`  // 置信度 0-100
	Example     string `json:"example"`     // 触发样例
}

// AnalysisInput 清洗差异分析输入
type AnalysisInput struct {
	TargetURL   string   `json:"target_url"`
	RawURLs     []string `json:"raw_urls"`     // 清洗前所有URL
	CleanedURLs []string `json:"cleaned_urls"` // 清洗后保留的URL
	FilteredURLs []string `json:"filtered_urls"` // 被过滤的URL
	CurrentRules struct {
		URLFind  []string `json:"url_find"`
		InfoFind map[string][]string `json:"info_find"`
	} `json:"current_rules"`
}

// AnalysisResult AI 分析结果
type AnalysisResult struct {
	Suggestions []RuleSuggestion `json:"suggestions"`
	Summary     string           `json:"summary"`
	NewInfoTypes map[string][]string `json:"new_info_types,omitempty"`
}

// Agent AI分析引擎
type Agent struct {
	configs []Config
	client  *http.Client
}

// New 创建Agent
// API Key 与网关地址不硬编码:优先从环境变量读取(LLM_API_KEY / LLM_API_BASE),
// 兜底读取 config.yaml 的 api_key / llm_endpoint 字段,避免密钥随源码泄露。
func New() *Agent {
	apiKey := os.Getenv("LLM_API_KEY")
	endpoint := os.Getenv("LLM_API_BASE")
	if apiKey == "" || endpoint == "" {
		if cfg, err := config.LoadConfig("config.yaml"); err == nil {
			if apiKey == "" {
				apiKey = cfg.APIKey
			}
			if endpoint == "" {
				endpoint = cfg.LLMEndpoint
			}
		}
	}

	return &Agent{
		configs: []Config{
			{Endpoint: endpoint, APIKey: apiKey, Model: "glm-5.2"},
			{Endpoint: endpoint, APIKey: apiKey, Model: "glm-5.1"},
			{Endpoint: endpoint, APIKey: apiKey, Model: "deepseek-v4-pro"},
			{Endpoint: endpoint, APIKey: apiKey, Model: "deepseek-v4-flash"},
		},
		client: &http.Client{Timeout: 60 * time.Second},
	}
}

// AnalyzeCleanDiff 分析清洗差异，提炼规则
func (a *Agent) AnalyzeCleanDiff(input *AnalysisInput) (*AnalysisResult, error) {
	prompt := a.buildPrompt(input)

	// 尝试多个模型
	var lastErr error
	for _, cfg := range a.configs {
		result, err := a.callLLM(cfg, prompt)
		if err == nil && result != nil {
			return result, nil
		}
		lastErr = err
	}
	return nil, fmt.Errorf("all models failed: %w", lastErr)
}

func (a *Agent) buildPrompt(input *AnalysisInput) string {
	var sb strings.Builder
	sb.WriteString("你是一个Web安全专家，专门分析JS扫描结果中的数据清洗差异。\n\n")
	sb.WriteString("## 任务\n")
	sb.WriteString("分析以下扫描结果中「被过滤掉的URL」，判断它们属于以下哪种情况：\n")
	sb.WriteString("1. 真正的伪URL（CSS属性值、HTML标签属性、JS语法片段等），需要加强过滤规则\n")
	sb.WriteString("2. 被误杀的有效URL（API路径、资源文件等），需要放行\n\n")

	sb.WriteString("## 目标URL\n")
	sb.WriteString(input.TargetURL + "\n\n")

	sb.WriteString("## 清洗后保留的URL（共" + fmt.Sprintf("%d", len(input.CleanedURLs)) + "条）\n")
	for _, u := range input.CleanedURLs {
		sb.WriteString("- " + u + "\n")
	}

	sb.WriteString("\n## 被过滤掉的URL（共" + fmt.Sprintf("%d", len(input.FilteredURLs)) + "条）\n")
	for _, u := range input.FilteredURLs {
		sb.WriteString("- " + u + "\n")
	}

	sb.WriteString("\n## 当前已有规则\n")
	sb.WriteString("URL提取规则:\n")
	for _, r := range input.CurrentRules.URLFind {
		sb.WriteString("- " + r + "\n")
	}
	sb.WriteString("\n敏感信息规则:\n")
	for k, v := range input.CurrentRules.InfoFind {
		for _, r := range v {
			sb.WriteString("- [" + k + "] " + r + "\n")
		}
	}

	sb.WriteString("\n## 输出格式\n")
	sb.WriteString("请以JSON格式输出，不要包含markdown代码块标记：\n")
	sb.WriteString(`{
  "suggestions": [
    {
      "category": "url_find|info_find|clean_url|dangerous_routes",
      "pattern": "正则表达式",
      "description": "中文说明",
      "confidence": 0-100,
      "example": "触发该规则的URL样例"
    }
  ],
  "summary": "一句话总结分析结果"
}`)

	return sb.String()
}

func (a *Agent) callLLM(cfg Config, prompt string) (*AnalysisResult, error) {
	reqBody := map[string]interface{}{
		"model": cfg.Model,
		"messages": []map[string]string{
			{"role": "user", "content": prompt},
		},
		"temperature": 0.3,
		"max_tokens":  2000,
	}

	data, _ := json.Marshal(reqBody)
	req, _ := http.NewRequest("POST", cfg.Endpoint+"/v1/chat/completions", bytes.NewReader(data))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+cfg.APIKey)

	resp, err := a.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("http error: %w", err)
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(io.LimitReader(resp.Body, 100*1024))
	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("status %d: %s", resp.StatusCode, string(body[:200]))
	}

	var llmResp struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := json.Unmarshal(body, &llmResp); err != nil {
		return nil, fmt.Errorf("parse error: %w", err)
	}

	if len(llmResp.Choices) == 0 {
		return nil, fmt.Errorf("empty response")
	}

	content := llmResp.Choices[0].Message.Content
	// 清理可能的markdown代码块
	content = strings.TrimPrefix(content, "```json")
	content = strings.TrimPrefix(content, "```")
	content = strings.TrimSuffix(content, "```")
	content = strings.TrimSpace(content)

	var result AnalysisResult
	if err := json.Unmarshal([]byte(content), &result); err != nil {
		return nil, fmt.Errorf("parse result: %w, raw: %s", err, content[:200])
	}

	return &result, nil
}

// ValidateSuggestion 验证规则建议是否有效
func (a *Agent) ValidateSuggestion(s *RuleSuggestion) bool {
	if s.Confidence < 50 {
		return false
	}
	if s.Pattern == "" {
		return false
	}
	// 测试正则是否可编译
	_, err := regexp.Compile(s.Pattern)
	return err == nil
}

// FilterValidSuggestions 过滤出有效的规则建议
func (a *Agent) FilterValidSuggestions(suggestions []RuleSuggestion) []RuleSuggestion {
	var valid []RuleSuggestion
	for _, s := range suggestions {
		if a.ValidateSuggestion(&s) {
			valid = append(valid, s)
		}
	}
	return valid
}