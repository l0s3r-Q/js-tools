package crawler

import (
	"encoding/base64"
	"encoding/hex"
	"regexp"
	"strings"
	"unicode"
)

// ASTEnhancedExtractor AST增强URL提取器
type ASTEnhancedExtractor struct{}

// NewASTExtractor 创建AST提取器
func NewASTExtractor() *ASTEnhancedExtractor {
	return &ASTEnhancedExtractor{}
}

// ExtractFromJS 从JS内容中增强提取URL
// 处理正则无法捕获的：变量拼接、模板字符串、混淆编码、webpack chunk
func (a *ASTEnhancedExtractor) ExtractFromJS(jsContent string) []string {
	var urls []string
	seen := make(map[string]bool)

	// 1. 模板字符串拼接: `https://${host}/api/${path}`
	urls = append(urls, a.extractTemplateLiterals(jsContent)...)

	// 2. 变量赋值拼接: const api = host + "/user/info"
	urls = append(urls, a.extractConcatStrings(jsContent)...)

	// 3. Base64编码URL: atob("aHR0cHM6Ly8=")
	urls = append(urls, a.extractBase64URLs(jsContent)...)

	// 4. Hex编码URL: \x68\x74\x74\x70
	urls = append(urls, a.extractHexEncodedURLs(jsContent)...)

	// 5. Unicode转义: \u0068\u0074\u0074\u0070
	urls = append(urls, a.extractUnicodeEscapes(jsContent)...)

	// 6. Webpack chunk: __webpack_require__.p + "chunk-xxx.js"
	urls = append(urls, a.extractWebpackChunks(jsContent)...)

	// 7. fetch/axios/get/post 调用中的URL
	urls = append(urls, a.extractHTTPCalls(jsContent)...)

	// 8. 对象属性URL: {url:"/api", base:"https://x.com"}
	urls = append(urls, a.extractObjectURLs(jsContent)...)

	// 去重
	var result []string
	for _, u := range urls {
		u = strings.TrimSpace(u)
		if u != "" && !seen[u] {
			seen[u] = true
			result = append(result, u)
		}
	}
	return result
}

// extractTemplateLiterals 提取模板字符串中的URL
func (a *ASTEnhancedExtractor) extractTemplateLiterals(js string) []string {
	var urls []string
	// `https://${host}/api/${path}`
	re := regexp.MustCompile("`(https?://[^`]*)\\$\\{[^}]+\\}[^`]*`")
	for _, m := range re.FindAllStringSubmatch(js, -1) {
		if len(m) > 1 {
			urls = append(urls, m[1])
		}
	}
	// 简单模板字符串: `/${path}/info`
	re2 := regexp.MustCompile("`(/[^`]{2,})`")
	for _, m := range re2.FindAllStringSubmatch(js, -1) {
		if len(m) > 1 && strings.Contains(m[1], "/") {
			urls = append(urls, m[1])
		}
	}
	return urls
}

// extractConcatStrings 提取字符串拼接
func (a *ASTEnhancedExtractor) extractConcatStrings(js string) []string {
	var urls []string
	// const api = host + "/user/info" → 提取 "/user/info"
	re := regexp.MustCompile(`\+\s*["']([^"']{2,})["']`)
	for _, m := range re.FindAllStringSubmatch(js, -1) {
		if len(m) > 1 && strings.Contains(m[1], "/") {
			urls = append(urls, m[1])
		}
	}
	// baseUrl + "/api" 模式
	re2 := regexp.MustCompile(`(?:baseURL|baseUrl|BASE_URL|apiHost)\s*\+\s*["']([^"']+)["']`)
	for _, m := range re2.FindAllStringSubmatch(js, -1) {
		if len(m) > 1 {
			urls = append(urls, m[1])
		}
	}
	return urls
}

// extractBase64URLs 解码Base64编码的URL
func (a *ASTEnhancedExtractor) extractBase64URLs(js string) []string {
	var urls []string
	// atob("...")
	re := regexp.MustCompile(`atob\s*\(\s*["']([A-Za-z0-9+/=]{20,})["']\s*\)`)
	for _, m := range re.FindAllStringSubmatch(js, -1) {
		if len(m) > 1 {
			decoded, err := base64.StdEncoding.DecodeString(m[1])
			if err == nil {
				s := string(decoded)
				if strings.HasPrefix(s, "http") || strings.Contains(s, "/") {
					urls = append(urls, s)
				}
			}
		}
	}
	// Buffer.from("...","base64")
	re2 := regexp.MustCompile(`Buffer\.from\s*\(\s*["']([A-Za-z0-9+/=]{20,})["']\s*,\s*["']base64["']\s*\)`)
	for _, m := range re2.FindAllStringSubmatch(js, -1) {
		if len(m) > 1 {
			decoded, err := base64.StdEncoding.DecodeString(m[1])
			if err == nil {
				s := string(decoded)
				if strings.HasPrefix(s, "http") || strings.Contains(s, "/") {
					urls = append(urls, s)
				}
			}
		}
	}
	return urls
}

// extractHexEncodedURLs 解码Hex编码
func (a *ASTEnhancedExtractor) extractHexEncodedURLs(js string) []string {
	var urls []string
	// \x68\x74\x74\x70\x73 (https)
	re := regexp.MustCompile(`(?:\\x[0-9a-fA-F]{2}){5,}`)
	for _, m := range re.FindAllString(js, -1) {
		hexStr := strings.ReplaceAll(m, `\x`, "")
		decoded, err := hex.DecodeString(hexStr)
		if err == nil {
			s := string(decoded)
			if strings.HasPrefix(s, "http") || strings.Contains(s, "/") {
				urls = append(urls, s)
			}
		}
	}
	return urls
}

// extractUnicodeEscapes 解码Unicode转义
func (a *ASTEnhancedExtractor) extractUnicodeEscapes(js string) []string {
	var urls []string
	// \u0068\u0074\u0074\u0070 (http)
	re := regexp.MustCompile(`(?:\\u[0-9a-fA-F]{4}){5,}`)
	for _, m := range re.FindAllString(js, -1) {
		decoded := unescapeUnicode(m)
		if strings.HasPrefix(decoded, "http") || strings.Contains(decoded, "/") {
			urls = append(urls, decoded)
		}
	}
	return urls
}

func unescapeUnicode(s string) string {
	re := regexp.MustCompile(`\\u([0-9a-fA-F]{4})`)
	return re.ReplaceAllStringFunc(s, func(match string) string {
		hexStr := match[2:]
		code, _ := hex.DecodeString(hexStr)
		if len(code) == 2 {
			return string(rune(uint16(code[0])<<8 | uint16(code[1])))
		}
		return match
	})
}

// extractWebpackChunks 提取webpack chunk路径
func (a *ASTEnhancedExtractor) extractWebpackChunks(js string) []string {
	var urls []string
	// __webpack_require__.p + "chunk-xxx.js"
	re := regexp.MustCompile(`__webpack_require__\.p\s*\+\s*["']([^"']+\.(?:js|css))["']`)
	for _, m := range re.FindAllStringSubmatch(js, -1) {
		if len(m) > 1 {
			urls = append(urls, m[1])
		}
	}
	// webpack chunk map: {"chunk1":"/js/chunk1.abc.js"}
	re2 := regexp.MustCompile(`["']([^"']+\.(?:js|css))["']\s*:`)
	for _, m := range re2.FindAllStringSubmatch(js, -1) {
		if len(m) > 1 && strings.Contains(m[1], "/") {
			urls = append(urls, m[1])
		}
	}
	// webpack publicPath: __webpack_public_path__ = "https://cdn.com/"
	re3 := regexp.MustCompile(`__webpack_public_path__\s*=\s*["']([^"']+)["']`)
	for _, m := range re3.FindAllStringSubmatch(js, -1) {
		if len(m) > 1 {
			urls = append(urls, m[1])
		}
	}
	return urls
}

// extractHTTPCalls 提取fetch/axios/$.ajax中的URL
func (a *ASTEnhancedExtractor) extractHTTPCalls(js string) []string {
	var urls []string
	patterns := []string{
		`fetch\s*\(\s*["']([^"']+)["']`,              // fetch("/api")
		`axios\.(?:get|post|put|delete|patch)\s*\(\s*["']([^"']+)["']`, // axios.get("/api")
		`\.ajax\s*\(\s*\{[^}]*url\s*:\s*["']([^"']+)["']`, // $.ajax({url:"/api"})
		`XMLHttpRequest[^}]*\.open\s*\(\s*["'](?:GET|POST|PUT|DELETE)["']\s*,\s*["']([^"']+)["']`, // xhr.open("GET","/api")
	}
	for _, p := range patterns {
		re := regexp.MustCompile(p)
		for _, m := range re.FindAllStringSubmatch(js, -1) {
			if len(m) > 1 {
				urls = append(urls, m[1])
			}
		}
	}
	return urls
}

// extractObjectURLs 提取对象属性中的URL
func (a *ASTEnhancedExtractor) extractObjectURLs(js string) []string {
	var urls []string
	// {url:"/api", method:"POST"}
	re := regexp.MustCompile(`(?:url|path|href|src)\s*:\s*["']([^"']{2,})["']`)
	for _, m := range re.FindAllStringSubmatch(js, -1) {
		if len(m) > 1 {
			urls = append(urls, m[1])
		}
	}
	// baseURL: "https://api.example.com"
	re2 := regexp.MustCompile(`(?:baseURL|baseUrl|BASE_URL|apiUrl|apiHost|host)\s*:\s*["'](https?://[^"']+)["']`)
	for _, m := range re2.FindAllStringSubmatch(js, -1) {
		if len(m) > 1 {
			urls = append(urls, m[1])
		}
	}
	return urls
}

// DecodeUnicode 公开的Unicode解码函数
func DecodeUnicode(s string) string {
	var result strings.Builder
	i := 0
	for i < len(s) {
		if s[i] == '\\' && i+5 < len(s) && s[i+1] == 'u' {
			code, err := hex.DecodeString(s[i+2 : i+6])
			if err == nil && len(code) == 2 {
				result.WriteRune(rune(uint16(code[0])<<8 | uint16(code[1])))
				i += 6
				continue
			}
		}
		result.WriteByte(s[i])
		i++
	}
	return result.String()
}

// DecodeStringEncodings 对JS字符串内容做各种解码
func DecodeStringEncodings(content string) string {
	// 1. Unicode转义
	content = DecodeUnicode(content)
	// 2. Hex转义 \xHH
	re := regexp.MustCompile(`\\x([0-9a-fA-F]{2})`)
	content = re.ReplaceAllStringFunc(content, func(m string) string {
		decoded, err := hex.DecodeString(m[2:])
		if err == nil && len(decoded) == 1 {
			// 只解码可打印字符
			if decoded[0] >= 32 && decoded[0] < 127 {
				return string(decoded)
			}
		}
		return m
	})
	return content
}

// CleanJSContent 对JS内容做预处理：解码混淆+标准化
func CleanJSContent(js string) string {
	js = DecodeStringEncodings(js)
	// 去掉极端的长行（minified代码）
	lines := strings.Split(js, "\n")
	var cleaned []string
	for _, line := range lines {
		if len(line) > 5000 {
			line = line[:5000]
		}
		cleaned = append(cleaned, line)
	}
	// 移除不可打印字符（保留换行和tab）
	var result strings.Builder
	for _, r := range strings.Join(cleaned, "\n") {
		if r == '\n' || r == '\t' || r == '\r' || (r >= 32 && r < 127) || unicode.IsPrint(r) {
			result.WriteRune(r)
		}
	}
	return result.String()
}