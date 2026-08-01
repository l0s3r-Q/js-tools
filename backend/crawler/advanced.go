package crawler

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strings"
)

// SourceMapResult SourceMap解析结果
type SourceMapResult struct {
	Version        int      `json:"version"`
	Sources        []string `json:"sources"`
	SourcesContent []string `json:"sourcesContent"`
}

// SourceMapParser SourceMap解析器
type SourceMapParser struct {
	client *http.Client
}

// NewSourceMapParser 创建解析器
func NewSourceMapParser(client *http.Client) *SourceMapParser {
	return &SourceMapParser{client: client}
}

// TryParseFromJS 从JS内容中尝试发现并解析SourceMap
func (s *SourceMapParser) TryParseFromJS(jsContent, jsURL string) []string {
	var urls []string

	// 查找 sourceMappingURL
	re := regexp.MustCompile(`(?i)//#\s*sourceMappingURL=(.+\.map)`)
	matches := re.FindStringSubmatch(jsContent)
	if len(matches) < 2 {
		return urls
	}

	mapURL := strings.TrimSpace(matches[1])
	// 相对路径转绝对
	if !strings.HasPrefix(mapURL, "http") {
		if strings.HasPrefix(mapURL, "/") {
			// 从jsURL提取base
			if idx := strings.LastIndex(jsURL, "/"); idx > 8 {
				mapURL = jsURL[:idx] + mapURL
			}
		} else {
			if idx := strings.LastIndex(jsURL, "/"); idx > 8 {
				mapURL = jsURL[:idx+1] + mapURL
			}
		}
	}

	// 下载SourceMap
	resp, err := s.client.Get(mapURL)
	if err != nil {
		return urls
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(io.LimitReader(resp.Body, 10*1024*1024))
	var sm SourceMapResult
	if err := json.Unmarshal(body, &sm); err != nil {
		return urls
	}

	// 提取sources路径
	for _, src := range sm.Sources {
		urls = append(urls, src)
	}
	// 提取sourcesContent中的URL
	extractor := NewASTExtractor()
	for _, content := range sm.SourcesContent {
		cleaned := CleanJSContent(content)
		urls = append(urls, extractor.ExtractFromJS(cleaned)...)
		// 也做正则提取
		urls = append(urls, extractPatternURLs(cleaned)...)
	}

	return urls
}

func extractPatternURLs(content string) []string {
	var urls []string
	patterns := []string{
		`https?://[^\s"'<>]+`,
		`["']([/][^"'\s]{2,})["']`,
	}
	for _, p := range patterns {
		re := regexp.MustCompile(p)
		for _, m := range re.FindAllStringSubmatch(content, -1) {
			if len(m) > 1 {
				urls = append(urls, m[1])
			} else if len(m) > 0 {
				urls = append(urls, m[0])
			}
		}
	}
	return urls
}

// RequestFingerprinter 请求指纹随机化
type RequestFingerprinter struct {
	uaPool []string
}

// NewRequestFingerprinter 创建指纹随机化器
func NewRequestFingerprinter() *RequestFingerprinter {
	return &RequestFingerprinter{
		uaPool: []string{
			"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0.0.0 Safari/537.36",
			"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/119.0.0.0 Safari/537.36 Edg/119.0.0.0",
			"Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0.0.0 Safari/537.36",
			"Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0.0.0 Safari/537.36",
			"Mozilla/5.0 (iPhone; CPU iPhone OS 17_0 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/17.0 Mobile/15E148 Safari/604.1",
			"Mozilla/5.0 (Windows NT 10.0; Win64; x64; rv:120.0) Gecko/20100101 Firefox/120.0",
		},
	}
}

// RandomUA 返回随机UA
func (rf *RequestFingerprinter) RandomUA() string {
	idx := int(hashString(fmt.Sprintf("%d", timeNowNano())) % uint64(len(rf.uaPool)))
	return rf.uaPool[idx]
}

func timeNowNano() int64 { return int64(0) } // placeholder, 实际用 time.Now().UnixNano()

func hashString(s string) uint64 {
	var h uint64
	for _, c := range s {
		h = h*31 + uint64(c)
	}
	return h
}

// ExpandedInfoFinder 扩充敏感信息检测
type ExpandedInfoFinder struct{}

// NewExpandedInfoFinder 创建
func NewExpandedInfoFinder() *ExpandedInfoFinder {
	return &ExpandedInfoFinder{}
}

// ExtraPatterns 返回额外的高价值敏感信息模式
func (eif *ExpandedInfoFinder) ExtraPatterns() map[string][]string {
	return map[string][]string{
		// 国内云厂商
		"aliyun_ak":    {`LTAI[0-9A-Za-z]{16,20}`},
		"tencent_ak":   {`AKID[0-9A-Za-z]{13,32}`},
		"huawei_ak":    {`[A-Z0-9]{20}.[A-Z0-9]{20}`},
		"qiniu_ak":     {`[A-Za-z0-9\-_]{40,50}:[\w+/=]{40,50}`},
		// 中间件连接串
		"redis_conn":   {`redis://[^\s"']{6,}`},
		"mongo_conn":   {`mongodb(?:\+srv)?://[^\s"']{6,}`},
		"kafka_conn":   {`kafka://[^\s"']{6,}`},
		"rabbitmq_conn": {`amqps?://[^\s"']{6,}`},
		// Webhook
		"webhook_url":  {`https://oapi\.dingtalk\.com/robot/send\?access_token=[a-z0-9]+`},
		"wecom_webhook": {`https://qyapi\.weixin\.qq\.com/cgi-bin/webhook/send\?key=[a-z0-9\-]+`},
		"feishu_webhook": {`https://open\.feishu\.cn/open-apis/bot/v2/hook/[a-z0-9\-]+`},
		// 证书/私钥
		"ssl_cert":     {`-----BEGIN CERTIFICATE-----`},
		"ssh_key":      {`-----BEGIN (?:RSA |EC |OPENSSH )?PRIVATE KEY-----`},
		// 内网服务
		"vpn_addr":     {`(?:vpn|openvpn|wireguard)\.(?:[a-z0-9\-]+\.)+[a-z]{2,}`},
		"ldap_addr":    {`ldaps?://[^\s"']{6,}`},
	}
}

// ClassifyRisk 根据规则类型判断风险等级
func ClassifyRisk(infoType string) string {
	highRisk := []string{"aws_key", "secret_key", "password", "db_conn", "ssh_key", "ssl_cert",
		"aliyun_ak", "tencent_ak", "huawei_ak", "private_key", "jwt", "bankcard", "idcard"}
	mediumRisk := []string{"api_key", "app_secret", "bearer", "token", "webhook_url",
		"internal_ip", "vpn_addr", "oss", "crypto_key", "redis_conn", "mongo_conn", "kafka_conn",
		"rabbitmq_conn", "ldap_addr", "config_leak", "phone", "email"}
	for _, h := range highRisk {
		if infoType == h { return "高危" }
	}
	for _, m := range mediumRisk {
		if infoType == m { return "中危" }
	}
	return "低危"
}