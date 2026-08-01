package crawler

import (
	"crypto/tls"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"

	"web-jstool/backend/config"
)

// Engine 爬虫引擎
type Engine struct {
	cfg      *config.Config
	store    *Store
	client   *http.Client
	mu       sync.RWMutex
	memCache map[string]*ScanResult
}

// NewEngine 创建爬虫引擎
func NewEngine(cfg *config.Config, store *Store) *Engine {
	transport := &http.Transport{
		TLSClientConfig: &tls.Config{InsecureSkipVerify: true},
		MaxIdleConns:    100,
		IdleConnTimeout: 90 * time.Second,
	}
	if cfg.Proxy != "" {
		if proxyURL, err := url.Parse(cfg.Proxy); err == nil {
			transport.Proxy = http.ProxyURL(proxyURL)
		}
	}
	client := &http.Client{
		Transport: transport,
		Timeout:   time.Duration(cfg.Timeout) * time.Second,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 10 { return fmt.Errorf("too many redirects") }
			return nil
		},
	}
	e := &Engine{cfg: cfg, store: store, client: client, memCache: make(map[string]*ScanResult)}
	if store != nil {
		tasks, _ := store.ListTasks()
		for _, t := range tasks { e.memCache[t.TaskID] = t }
	}
	return e
}

// StartScan 启动扫描（支持批量URL、独立/合并模式、JS直解析模式）
func (e *Engine) StartScan(req *TaskRequest) *TaskResponse {
	allURLs := e.collectURLs(req)

	// #4: -j JS直解析模式
	if req.JSMode {
		return e.startJSModeScan(allURLs, req)
	}

	// #5: 批量独立处理（-f模式）
	if req.SplitTasks && len(allURLs) > 1 {
		return e.startSplitScan(allURLs, req)
	}

	if len(allURLs) == 0 {
		return &TaskResponse{Status: "error", Message: "URL不能为空"}
	}

	taskID := fmt.Sprintf("task_%d", time.Now().UnixNano())
	result := &ScanResult{TaskID: taskID, URL: allURLs[0], URLs: allURLs, Status: "running", StartTime: time.Now().Format(time.RFC3339)}
	e.mu.Lock()
	e.memCache[taskID] = result
	e.mu.Unlock()
	go e.runScan(taskID, allURLs, req, 0, len(allURLs))
	return &TaskResponse{TaskID: taskID, Status: "running", Message: fmt.Sprintf("扫描已启动，共 %d 个URL", len(allURLs))}
}

// #5: startSplitScan 批量URL独立处理（每个URL独立任务）
func (e *Engine) startSplitScan(allURLs []string, req *TaskRequest) *TaskResponse {
	var taskIDs []string
	for _, u := range allURLs {
		taskID := fmt.Sprintf("task_%d", time.Now().UnixNano()+int64(len(taskIDs)))
		result := &ScanResult{TaskID: taskID, URL: u, URLs: []string{u}, Status: "running", StartTime: time.Now().Format(time.RFC3339)}
		e.mu.Lock()
		e.memCache[taskID] = result
		e.mu.Unlock()
		taskIDs = append(taskIDs, taskID)
		go e.runScan(taskID, []string{u}, req, 0, 1)
	}
	return &TaskResponse{TaskID: taskIDs[0], Status: "running", Message: fmt.Sprintf("已创建 %d 个独立任务", len(allURLs))}
}

// #4: startJSModeScan JS直解析模式
func (e *Engine) startJSModeScan(urls []string, req *TaskRequest) *TaskResponse {
	taskID := fmt.Sprintf("task_%d", time.Now().UnixNano())
	result := &ScanResult{TaskID: taskID, URL: urls[0], URLs: urls, Status: "running", StartTime: time.Now().Format(time.RFC3339)}
	e.mu.Lock()
	e.memCache[taskID] = result
	e.mu.Unlock()
	go e.runJSModeScan(taskID, urls, req)
	return &TaskResponse{TaskID: taskID, Status: "running", Message: fmt.Sprintf("JS直解析模式已启动，共 %d 个URL", len(urls))}
}

func (e *Engine) collectURLs(req *TaskRequest) []string {
	var urls []string
	seen := make(map[string]bool)
	for _, u := range req.URLs {
		u = strings.TrimSpace(u)
		if u != "" && !seen[u] {
			// #协议自动识别: 无协议时自动加https://
			u = e.ensureProtocol(u)
			seen[u] = true
			urls = append(urls, u)
		}
	}
	if req.URL != "" && !seen[req.URL] {
		u := e.ensureProtocol(strings.TrimSpace(req.URL))
		if !seen[u] {
			urls = append(urls, u)
		}
	}
	return urls
}

// ensureProtocol 自动补全协议（先试https再http）
func (e *Engine) ensureProtocol(rawURL string) string {
	if strings.HasPrefix(rawURL, "http://") || strings.HasPrefix(rawURL, "https://") {
		return rawURL
	}
	if strings.HasPrefix(rawURL, "//") {
		return "https:" + rawURL
	}
	return "https://" + rawURL
}

// runScan 执行扫描
func (e *Engine) runScan(taskID string, targetURLs []string, req *TaskRequest, progressOffset, progressTotal int) {
	startTime := time.Now()
	errorCount := 0

	defer func() {
		if r := recover(); r != nil {
			e.saveResult(taskID, nil, targetURLs, "error", startTime, fmt.Errorf("panic: %v", r), 0, 0)
		}
	}()

	if req.Timeout > 0 { e.client.Timeout = time.Duration(req.Timeout) * time.Second }
	concurrency := e.cfg.Ch
	if req.Ch > 0 { concurrency = req.Ch }

	depth := req.CrawlDepth
	if depth <= 0 {
		if req.DeepCrawl { depth = 2 } else { depth = 1 }
	}
	if depth > 3 { depth = 3 }

	sameDomain := req.SameDomain || req.ExcludeExternal
	if !sameDomain && req.DeepCrawl { sameDomain = true }

	safeMode := req.Mode == 3

	ua := req.UserAgent
	if ua == "" { ua = e.cfg.UserAgent }
	origUA := e.cfg.UserAgent
	e.cfg.UserAgent = ua
	defer func() { e.cfg.UserAgent = origUA }()

	var allJSFiles []JSFile
	var allURLs []URLResult
	var allInfos []InfoItem
	var allFuzzResults []FuzzResult
	var allSubdomains []string
	var mu sync.Mutex

	totalSteps := len(targetURLs)
	completedSteps := 0

	for _, targetURL := range targetURLs {
		parsedURL, _ := url.Parse(targetURL)
		if parsedURL == nil || parsedURL.Host == "" {
			errorCount++
			completedSteps++
			// #6: 更新进度
			e.updateProgress(taskID, completedSteps, totalSteps)
			continue
		}
		mainDomain := e.getMainDomain(parsedURL.Host)

		jsFiles, urlsFromPage, infosFromPage, jsURLs := e.crawlPage(targetURL, req.Cookie, ua, mainDomain, sameDomain, concurrency, depth, safeMode)
		mu.Lock()
		allJSFiles = append(allJSFiles, jsFiles...)
		allURLs = append(allURLs, urlsFromPage...)
		allInfos = append(allInfos, infosFromPage...)
		mu.Unlock()

		visitedPages := map[string]bool{targetURL: true}
		for level := 2; level <= depth; level++ {
			var nextLevelURLs []string
			for _, ju := range jsURLs {
				if visitedPages[ju] || e.isStaticResource(ju) { continue }
				pu, _ := url.Parse(ju)
				if pu == nil { continue }
				if sameDomain && !strings.Contains(pu.Host, mainDomain) { continue }
				nextLevelURLs = append(nextLevelURLs, ju)
				visitedPages[ju] = true
			}
			if len(nextLevelURLs) == 0 { break }
			if len(nextLevelURLs) > 20 { nextLevelURLs = nextLevelURLs[:20] }
			for _, nurl := range nextLevelURLs {
				js2, urls2, infos2, _ := e.crawlPage(nurl, req.Cookie, ua, mainDomain, sameDomain, concurrency, 1, safeMode)
				mu.Lock()
				allJSFiles = append(allJSFiles, js2...)
				allURLs = append(allURLs, urls2...)
				allInfos = append(allInfos, infos2...)
				mu.Unlock()
			}
		}
		subs := e.extractSubdomains(allURLs, mainDomain)
		mu.Lock()
		allSubdomains = append(allSubdomains, subs...)
		mu.Unlock()

		completedSteps++
		e.updateProgress(taskID, completedSteps, totalSteps)
	}

	if errorCount > 0 && errorCount == len(targetURLs) {
		e.saveResult(taskID, nil, targetURLs, "error", startTime, fmt.Errorf("所有URL均无法访问"), 0, 0)
		return
	}

	finalJS := e.uniqueJSFiles(allJSFiles)
	finalURLs := e.uniqueURLs(allURLs)
	finalSubs := e.uniqueStrings(allSubdomains)
	finalInfos := e.uniqueInfos(allInfos)

	// 保存清洗前的原始URL（用于规则增强对比）
	rawURLs := e.collectRawURLs(allURLs)

	scanStatus := "done"
	if len(finalJS) == 0 && len(finalURLs) == 0 && len(finalInfos) == 0 {
		scanStatus = "error"
	}

	if req.FuzzMode > 0 && len(finalURLs) > 0 {
		allFuzzResults = e.runFuzz(finalURLs, req.FuzzMode, req.Cookie, safeMode, mainDomainFromURLs(finalURLs))
	}

	result := &ScanResult{
		TaskID: taskID, URL: targetURLs[0], URLs: targetURLs,
		Status: scanStatus, StartTime: time.Now().Format(time.RFC3339), EndTime: time.Now().Format(time.RFC3339),
		JSFiles: finalJS, URLList: finalURLs, Subdomains: finalSubs, Infos: finalInfos, FuzzResults: allFuzzResults,
		RawURLs: rawURLs,
		Stats: ScanStats{
			TotalJSFiles: len(finalJS), TotalURLs: len(finalURLs),
			TotalSubdomains: len(finalSubs), TotalInfos: len(finalInfos),
			TotalFuzz: len(allFuzzResults), Duration: time.Since(startTime).String(),
			URLCategories: e.classifyURLs(finalURLs),
		},
	}
	e.saveResult(taskID, result, targetURLs, "done", startTime, nil, completedSteps, totalSteps)
}

// #4: runJSModeScan JS直解析模式 — 不访问URL，直接把输入当JS内容解析
func (e *Engine) runJSModeScan(taskID string, urls []string, req *TaskRequest) {
	startTime := time.Now()

	var allURLs []URLResult
	var allInfos []InfoItem
	var mu sync.Mutex
	var wg sync.WaitGroup
	sem := make(chan struct{}, 10)

	for _, jsURL := range urls {
		wg.Add(1)
		sem <- struct{}{}
		go func(jsu string) {
			defer wg.Done()
			defer func() { <-sem }()

			// 把URL当JS文件下载
			content, _, _, err := e.fetchJS(jsu, req.Cookie)
			if err != nil { return }

			extracted := e.extractURLsFromContent(content, jsu)
			astExtracted := e.astExtractFromJS(content)
			extracted = append(extracted, astExtracted...)
			for _, eu := range extracted {
				mu.Lock()
				allURLs = append(allURLs, URLResult{URL: eu, Source: jsu})
				mu.Unlock()
			}
			infos := e.extractInfo(content, jsu)
			if len(infos) > 0 {
				mu.Lock()
				allInfos = append(allInfos, infos...)
				mu.Unlock()
			}
		}(jsURL)
	}
	wg.Wait()

	finalURLs := e.uniqueURLs(allURLs)
	finalInfos := e.uniqueInfos(allInfos)

	result := &ScanResult{
		TaskID: taskID, URL: urls[0], URLs: urls, Status: "done",
		StartTime: time.Now().Format(time.RFC3339), EndTime: time.Now().Format(time.RFC3339),
		JSFiles: []JSFile{{URL: urls[0], Status: 200}}, URLList: finalURLs, Infos: finalInfos,
		Stats: ScanStats{
			TotalJSFiles: 1, TotalURLs: len(finalURLs), TotalInfos: len(finalInfos),
			Duration: time.Since(startTime).String(),
		},
	}
	e.saveResult(taskID, result, urls, "done", startTime, nil, len(urls), len(urls))
}

func mainDomainFromURLs(urls []URLResult) string {
	if len(urls) == 0 { return "" }
	parsed, _ := url.Parse(urls[0].URL)
	if parsed == nil { return "" }
	return parsed.Host
}

// #6: updateProgress 更新扫描进度到memCache
func (e *Engine) updateProgress(taskID string, done, total int) {
	if total <= 0 { return }
	e.mu.RLock()
	r := e.memCache[taskID]
	e.mu.RUnlock()
	if r != nil {
		progress := int(math.Round(float64(done) / float64(total) * 100))
		if progress > 100 { progress = 100 }
		r.Stats.Progress = progress
	}
}

func (e *Engine) saveResult(taskID string, result *ScanResult, targetURLs []string, status string, startTime time.Time, err error, done, total int) {
	if result == nil {
		result = &ScanResult{
			TaskID: taskID, URL: targetURLs[0], URLs: targetURLs,
			Status: status, StartTime: time.Now().Format(time.RFC3339),
			EndTime: time.Now().Format(time.RFC3339),
			Stats: ScanStats{Duration: time.Since(startTime).String()},
		}
	}
	result.Status = status
	result.EndTime = time.Now().Format(time.RFC3339)
	result.Stats.Duration = time.Since(startTime).String()
	// #6: 完成后设进度为100
	if status == "done" || status == "error" {
		result.Stats.Progress = 100
	}

	e.mu.Lock()
	e.memCache[taskID] = result
	e.mu.Unlock()
	if e.store != nil { e.store.SaveTask(result) }
}

// crawlPage 爬取单个页面
func (e *Engine) crawlPage(pageURL, cookie, ua, mainDomain string, sameDomain bool, concurrency, depth int, safeMode bool) ([]JSFile, []URLResult, []InfoItem, []string) {
	html, finalURL, err := e.fetchURLWithRetry(pageURL, cookie, ua)
	if err != nil { return nil, nil, nil, nil }

	parsedFinal, _ := url.Parse(finalURL)
	if parsedFinal == nil { return nil, nil, nil, nil }

	var jsFiles []JSFile
	var urlResults []URLResult
	var infoItems []InfoItem
	var jsURLs []string
	var mu sync.Mutex
	var wg sync.WaitGroup
	sem := make(chan struct{}, concurrency)

	allJSUrls := e.extractJSFromHTML(html, finalURL)

	if sameDomain {
		var filtered []string
		for _, jsu := range allJSUrls {
			pu, _ := url.Parse(jsu)
			if pu != nil && (pu.Host == parsedFinal.Host || strings.HasSuffix(pu.Host, "."+mainDomain) || pu.Host == mainDomain) {
				filtered = append(filtered, jsu)
			}
		}
		allJSUrls = filtered
	}

	if safeMode {
		var safe []string
		for _, jsu := range allJSUrls {
			if !e.isDangerous(jsu) { safe = append(safe, jsu) }
		}
		allJSUrls = safe
	}

	for _, jsu := range allJSUrls {
		wg.Add(1)
		sem <- struct{}{}
		go func(jsURL string) {
			defer wg.Done()
			defer func() { <-sem }()

			content, status, size, _ := e.fetchJSWithRetry(jsURL, cookie)
			mu.Lock()
			jsFiles = append(jsFiles, JSFile{URL: jsURL, Status: status, Size: size})
			jsURLs = append(jsURLs, jsURL)
			mu.Unlock()

			// 1.3: SourceMap解析
			if strings.Contains(content, "sourceMappingURL") {
				parser := NewSourceMapParser(e.client)
				smURLs := parser.TryParseFromJS(content, jsURL)
				for _, smu := range smURLs {
					if e.shouldFilter(smu, mainDomain) { continue }
					mu.Lock()
					urlResults = append(urlResults, URLResult{URL: smu, Source: jsURL + " (sourcemap)"})
					mu.Unlock()
				}
			}

			if content != "" {
				// 1.1: 正则提取
				extracted := e.extractURLsFromContent(content, jsURL)
				// 1.1: AST增强提取（拼接URL/混淆解码/webpack chunk等）
				astExtracted := e.astExtractFromJS(content)
				extracted = append(extracted, astExtracted...)
				for _, eu := range extracted {
					if e.shouldFilter(eu, mainDomain) { continue }
					if sameDomain {
						pu, _ := url.Parse(eu)
						if pu != nil && pu.Host != "" && pu.Host != parsedFinal.Host && !strings.HasSuffix(pu.Host, "."+mainDomain) {
							continue
						}
					}
					if safeMode && e.isDangerous(eu) { continue }
					ur := URLResult{URL: eu, Source: jsURL}
					ur = e.validateURLResult(ur, cookie)
					mu.Lock()
					urlResults = append(urlResults, ur)
					mu.Unlock()
				}
				infos := e.extractInfo(content, jsURL)
				if len(infos) > 0 {
					mu.Lock()
					infoItems = append(infoItems, infos...)
					mu.Unlock()
				}
			}
		}(jsu)
	}

	htmlURLs := e.extractURLsFromContent(html, finalURL)
	for _, hu := range htmlURLs {
		if e.shouldFilter(hu, mainDomain) { continue }
		if sameDomain {
			pu, _ := url.Parse(hu)
			if pu != nil && pu.Host != "" && pu.Host != parsedFinal.Host && !strings.HasSuffix(pu.Host, "."+mainDomain) {
				continue
			}
		}
		if safeMode && e.isDangerous(hu) { continue }
		ur := e.validateURLResult(URLResult{URL: hu, Source: finalURL}, cookie)
		mu.Lock()
		urlResults = append(urlResults, ur)
		mu.Unlock()
	}

	// 1.2: 内联事件URL提取
	inlineURLs := e.extractInlineEventURLs(html, finalURL)
	for _, iu := range inlineURLs {
		if e.shouldFilter(iu, mainDomain) { continue }
		if sameDomain {
			pu, _ := url.Parse(iu)
			if pu != nil && pu.Host != "" && pu.Host != parsedFinal.Host && !strings.HasSuffix(pu.Host, "."+mainDomain) { continue }
		}
		if safeMode && e.isDangerous(iu) { continue }
		ur := e.validateURLResult(URLResult{URL: iu, Source: finalURL + " (inline event)"}, cookie)
		mu.Lock()
		urlResults = append(urlResults, ur)
		mu.Unlock()
	}

	if depth >= 2 {
		links := e.extractLinks(html, finalURL, mainDomain)
		for _, link := range links {
			wg.Add(1)
			sem <- struct{}{}
			go func(l string) {
				defer wg.Done()
				defer func() { <-sem }()
				subJSs, subURLs, subInfos, _ := e.crawlPage(l, cookie, ua, mainDomain, sameDomain, concurrency, 1, safeMode)
				mu.Lock()
				jsFiles = append(jsFiles, subJSs...)
				urlResults = append(urlResults, subURLs...)
				infoItems = append(infoItems, subInfos...)
				mu.Unlock()
			}(link)
		}
	}

	wg.Wait()
	urlResults = e.filter404Pages(urlResults)
	return jsFiles, urlResults, infoItems, jsURLs
}

// ============ #2: 错误重试 ============

func (e *Engine) fetchURLWithRetry(targetURL, cookie, ua string) (string, string, error) {
	body, finalURL, _, err := e.retryHTTP(func() (string, string, int64, error) {
		req, _ := http.NewRequest("GET", targetURL, nil)
		req.Header.Set("User-Agent", ua)
		req.Header.Set("Accept-Language", "zh-CN,zh;q=0.9,en;q=0.8")
		req.Header.Set("Accept", "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8")
		if cookie != "" { req.Header.Set("Cookie", cookie) }
		resp, err := e.client.Do(req)
		if err != nil { return "", "", 0, err }
		defer resp.Body.Close()
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 10*1024*1024))
		return string(body), resp.Request.URL.String(), resp.ContentLength, nil
	})
	return body, finalURL, err
}

func (e *Engine) fetchJSWithRetry(jsURL, cookie string) (string, int, int64, error) {
	body, _, code, err := e.retryHTTP(func() (string, string, int64, error) {
		req, _ := http.NewRequest("GET", jsURL, nil)
		req.Header.Set("User-Agent", e.cfg.UserAgent)
		req.Header.Set("Accept-Language", "zh-CN,zh;q=0.9,en;q=0.8")
		req.Header.Set("Accept", "*/*")
		if cookie != "" { req.Header.Set("Cookie", cookie) }
		resp, err := e.client.Do(req)
		if err != nil { return "", "", 0, err }
		defer resp.Body.Close()
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 10*1024*1024))
		return string(body), "", int64(resp.StatusCode), nil
	})
	return body, int(code), int64(len(body)), err
}

// 旧版兼容
func (e *Engine) fetchURL(targetURL, cookie, ua string) (string, string, error) {
	return e.fetchURLWithRetry(targetURL, cookie, ua)
}
func (e *Engine) fetchJS(jsURL, cookie string) (string, int, int64, error) {
	return e.fetchJSWithRetry(jsURL, cookie)
}

// retryHTTP 通用重试（最多3次，指数退避）
func (e *Engine) retryHTTP(fn func() (string, string, int64, error)) (string, string, int64, error) {
	maxRetries := 3
	var lastErr error
	for i := 0; i < maxRetries; i++ {
		body, urlStr, code, err := fn()
		if err == nil {
			return body, urlStr, code, nil
		}
		lastErr = err
		if i < maxRetries-1 {
			time.Sleep(time.Duration(500*(i+1)) * time.Millisecond)
		}
	}
	return "", "", 0, lastErr
}

// ============ #1: 目录Fuzz 递减/组合 ============

func (e *Engine) runFuzz(urlResults []URLResult, mode int, cookie string, safeMode bool, baseHost string) []FuzzResult {
	var results []FuzzResult
	if mode < 1 || mode > 3 { return results }
	var mu sync.Mutex
	var wg sync.WaitGroup
	sem := make(chan struct{}, 20)

	// 收集路径片段用于组合Fuzz
	pathSegments := e.collectPathSegments(urlResults)

	baseURLSet := make(map[string]bool)
	for _, ur := range urlResults {
		parsed, _ := url.Parse(ur.URL)
		if parsed != nil { baseURLSet[parsed.Scheme+"://"+parsed.Host] = true }
	}

	for baseURL := range baseURLSet {
		// JS字典Fuzz（所有模式都做）
		for _, jsFile := range e.cfg.JSFuzzDict {
			if safeMode && e.isDangerous(jsFile) { continue }
			fuzzURL := baseURL + "/" + jsFile
			wg.Add(1)
			sem <- struct{}{}
			go func(fu string) {
				defer wg.Done()
				defer func() { <-sem }()
				_, status, size, err := e.fetchJSWithRetry(fu, cookie)
				if err == nil && status >= 200 && status < 500 {
					mu.Lock()
					results = append(results, FuzzResult{Type: "js", URL: fu, Status: status, Size: size})
					mu.Unlock()
				}
			}(fuzzURL)
		}

		// #1: 目录Fuzz模式
		switch mode {
		case 1: // 递减模式: /a/b/c → /a/b → /a
			e.fuzzDecrement(baseURL, urlResults, cookie, &results, &mu, &wg, sem)
		case 2: // 2级组合
			e.fuzzCombine2(baseURL, pathSegments, cookie, &results, &mu, &wg, sem)
		case 3: // 3级组合
			e.fuzzCombine3(baseURL, pathSegments, cookie, &results, &mu, &wg, sem)
		}
	}
	wg.Wait()
	return results
}

func (e *Engine) collectPathSegments(urlResults []URLResult) []string {
	seen := make(map[string]bool)
	var segments []string
	for _, ur := range urlResults {
		parsed, _ := url.Parse(ur.URL)
		if parsed == nil || parsed.Path == "" || parsed.Path == "/" { continue }
		for _, seg := range strings.Split(strings.Trim(parsed.Path, "/"), "/") {
			seg = strings.TrimSpace(seg)
			if seg != "" && !seen[seg] && len(seg) < 50 {
				seen[seg] = true
				segments = append(segments, seg)
			}
		}
	}
	return segments
}

// 递减模式: /api/v1/users → /api/v1 → /api
func (e *Engine) fuzzDecrement(baseURL string, urlResults []URLResult, cookie string, results *[]FuzzResult, mu *sync.Mutex, wg *sync.WaitGroup, sem chan struct{}) {
	seenPath := make(map[string]bool)
	for _, ur := range urlResults {
		parsed, _ := url.Parse(ur.URL)
		if parsed == nil || parsed.Path == "" || parsed.Path == "/" { continue }
		parts := strings.Split(strings.Trim(parsed.Path, "/"), "/")
		for i := len(parts) - 1; i >= 1; i-- {
			fuzzPath := "/" + strings.Join(parts[:i], "/")
			if seenPath[fuzzPath] { continue }
			seenPath[fuzzPath] = true

			fuzzURL := baseURL + fuzzPath
			wg.Add(1)
			sem <- struct{}{}
			go func(fu string) {
				defer wg.Done()
				defer func() { <-sem }()
				_, status, size, err := e.fetchJSWithRetry(fu, cookie)
				if err == nil && status >= 200 && status < 500 {
					mu.Lock()
					*results = append(*results, FuzzResult{Type: "url", URL: fu, Status: status, Size: size})
					mu.Unlock()
				}
			}(fuzzURL)
		}
	}
}

// 2级组合: 片段A + 片段B
func (e *Engine) fuzzCombine2(baseURL string, segments []string, cookie string, results *[]FuzzResult, mu *sync.Mutex, wg *sync.WaitGroup, sem chan struct{}) {
	seen := make(map[string]bool)
	for i := 0; i < len(segments); i++ {
		for j := 0; j < len(segments); j++ {
			path := "/" + segments[i] + "/" + segments[j]
			if seen[path] { continue }
			seen[path] = true
			fuzzURL := baseURL + path
			wg.Add(1)
			sem <- struct{}{}
			go func(fu string) {
				defer wg.Done()
				defer func() { <-sem }()
				_, status, size, err := e.fetchJSWithRetry(fu, cookie)
				if err == nil && status >= 200 && status < 500 {
					mu.Lock()
					*results = append(*results, FuzzResult{Type: "url", URL: fu, Status: status, Size: size})
					mu.Unlock()
				}
			}(fuzzURL)
		}
	}
}

// 3级组合
func (e *Engine) fuzzCombine3(baseURL string, segments []string, cookie string, results *[]FuzzResult, mu *sync.Mutex, wg *sync.WaitGroup, sem chan struct{}) {
	seen := make(map[string]bool)
	limit := len(segments)
	if limit > 15 { limit = 15 } // 限制组合数
	for i := 0; i < limit; i++ {
		for j := 0; j < limit; j++ {
			for k := 0; k < limit; k++ {
				path := "/" + segments[i] + "/" + segments[j] + "/" + segments[k]
				if seen[path] { continue }
				seen[path] = true
				fuzzURL := baseURL + path
				wg.Add(1)
				sem <- struct{}{}
				go func(fu string) {
					defer wg.Done()
					defer func() { <-sem }()
					_, status, size, err := e.fetchJSWithRetry(fu, cookie)
					if err == nil && status >= 200 && status < 500 {
						mu.Lock()
						*results = append(*results, FuzzResult{Type: "url", URL: fu, Status: status, Size: size})
						mu.Unlock()
					}
				}(fuzzURL)
			}
		}
	}
}

// ============ #3: 域名正则白名单 ============

func (e *Engine) shouldFilter(u, mainDomain string) bool {
	// 黑名单
	for _, bl := range e.cfg.DomainBlacklist {
		if strings.Contains(u, bl) { return true }
	}
	// #3: 域名白名单正则
	if e.cfg.DomainWhitelist != "" {
		parsed, _ := url.Parse(u)
		if parsed != nil {
			re, err := regexp.Compile(e.cfg.DomainWhitelist)
			if err == nil && !re.MatchString(parsed.Host) {
				return true
			}
		}
	}
	return false
}

// ============ 其他函数 ============

func (e *Engine) filter404Pages(urls []URLResult) []URLResult {
	if len(urls) < 3 { return urls }
	sizeCount := make(map[int64]int)
	for _, u := range urls {
		if u.Size > 0 && u.Status >= 400 { sizeCount[u.Size]++ }
	}
	var maxCount int
	var badSize int64
	for sz, cnt := range sizeCount {
		if cnt > maxCount { maxCount = cnt; badSize = sz }
	}
	if maxCount >= 3 {
		total4xx := 0
		for _, u := range urls {
			if u.Status >= 400 { total4xx++ }
		}
		if float64(maxCount) >= float64(total4xx)*0.5 {
			var filtered []URLResult
			for _, u := range urls {
				if u.Size != badSize || u.Status < 400 { filtered = append(filtered, u) }
			}
			return filtered
		}
	}
	return urls
}

func (e *Engine) validateURLResult(ur URLResult, cookie string) URLResult {
	req, err := http.NewRequest("GET", ur.URL, nil)
	if err != nil { return ur }
	req.Header.Set("User-Agent", e.cfg.UserAgent)
	if cookie != "" { req.Header.Set("Cookie", cookie) }
	resp, err := e.client.Do(req)
	if err != nil { return ur }
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 512*1024))
	ur.Status = resp.StatusCode
	ur.Size = int64(len(body))
	ur.Redirect = resp.Request.URL.String()
	titleRe := regexp.MustCompile(`(?i)<title[^>]*>([^<]+)</title>`)
	if m := titleRe.FindSubmatch(body); len(m) > 1 { ur.Title = string(m[1]) }
	return ur
}

func (e *Engine) isDangerous(u string) bool {
	lower := strings.ToLower(u)
	for _, route := range e.cfg.DangerousRoutes {
		if strings.Contains(lower, route) { return true }
	}
	return false
}

func (e *Engine) isStaticResource(u string) bool {
	lower := strings.ToLower(u)
	for _, ext := range []string{".js", ".css", ".png", ".jpg", ".jpeg", ".gif", ".svg", ".ico", ".woff", ".woff2", ".ttf", ".eot", ".pdf", ".zip", ".mp4", ".mp3", ".webp", ".json"} {
		if strings.HasSuffix(lower, ext) || strings.Contains(lower, ext+"?") { return true }
	}
	return false
}

func (e *Engine) extractJSFromHTML(html, baseURL string) []string {
	var jsURLs []string
	seen := make(map[string]bool)
	re := regexp.MustCompile(`(?i)<script[^>]+src=["']([^"']+)["'][^>]*>`)
	parsedBase, _ := url.Parse(baseURL)
	for _, m := range re.FindAllStringSubmatch(html, -1) {
		if len(m) < 2 { continue }
		if u := e.resolveURL(m[1], parsedBase); u != "" && !seen[u] { seen[u] = true; jsURLs = append(jsURLs, u) }
	}
	return jsURLs
}

// 1.2: extractInlineEventURLs 提取HTML内联事件中的URL
func (e *Engine) extractInlineEventURLs(html, baseURL string) []string {
	var urls []string
	parsedBase, _ := url.Parse(baseURL)

	// onclick/onload/onsubmit 等事件中的URL
	eventRe := regexp.MustCompile(`(?i)(?:on(?:click|load|submit|change|keyup|focus|blur)|href)\s*=\s*["']([^"']{2,})["']`)
	for _, m := range eventRe.FindAllStringSubmatch(html, -1) {
		if len(m) > 1 {
			u := strings.TrimSpace(m[1])
			if strings.Contains(u, "http") || strings.Contains(u, "/") {
				if resolved := e.resolveURL(u, parsedBase); resolved != "" {
					urls = append(urls, resolved)
				}
			}
		}
	}

	// fetch/axios/XMLHttpRequest 调用中的URL（内联script中）
	inlineRe := regexp.MustCompile(`(?i)<script[^>]*>([\s\S]*?)</script>`)
	for _, im := range inlineRe.FindAllStringSubmatch(html, -1) {
		if len(im) < 2 { continue }
		extractor := NewASTExtractor()
		urls = append(urls, extractor.extractHTTPCalls(im[1])...)
		urls = append(urls, extractor.extractObjectURLs(im[1])...)
	}

	return urls
}

func (e *Engine) extractLinks(html, baseURL, mainDomain string) []string {
	var links []string
	seen := make(map[string]bool)
	re := regexp.MustCompile(`(?i)<a[^>]+href=["']([^"']+)["'][^>]*>`)
	parsedBase, _ := url.Parse(baseURL)
	for _, m := range re.FindAllStringSubmatch(html, -1) {
		if len(m) < 2 { continue }
		l := m[1]
		if strings.HasPrefix(l, "#") || strings.HasPrefix(l, "javascript:") || strings.HasPrefix(l, "mailto:") || strings.HasPrefix(l, "tel:") { continue }
		if u := e.resolveURL(l, parsedBase); u != "" && !seen[u] {
			seen[u] = true
			if parsedBase != nil && strings.Contains(u, parsedBase.Host) { links = append(links, u) }
		}
	}
	return links
}

func (e *Engine) extractURLsFromContent(content, sourceURL string) []string {
	var urls []string
	seen := make(map[string]bool)
	parsedBase, _ := url.Parse(sourceURL)
	for _, pattern := range e.cfg.URLFind {
		re, err := regexp.Compile(pattern)
		if err != nil { continue }
		for _, m := range re.FindAllStringSubmatch(content, -1) {
			if len(m) < 2 { continue }
			u := strings.Trim(m[1], `"'`)
			u = e.cleanURL(u)
			if u == "" { continue }
			if u = e.resolveURL(u, parsedBase); u != "" && !seen[u] { seen[u] = true; urls = append(urls, u) }
		}
	}
	return urls
}

func (e *Engine) extractInfo(content, sourceURL string) []InfoItem {
	var items []InfoItem
	for infoType, patterns := range e.cfg.InfoFind {
		for _, pattern := range patterns {
			re, _ := regexp.Compile(pattern)
			if re == nil { continue }
			for _, m := range re.FindAllString(content, -1) {
				items = append(items, InfoItem{Type: infoType, Value: m, Source: sourceURL, Match: m})
			}
		}
	}
	return items
}

func (e *Engine) extractSubdomains(urlResults []URLResult, mainDomain string) []string {
	set := make(map[string]bool)
	for _, ur := range urlResults {
		parsed, _ := url.Parse(ur.URL)
		if parsed != nil && strings.Contains(parsed.Host, mainDomain) && parsed.Host != mainDomain { set[parsed.Host] = true }
	}
	var subs []string
	for s := range set { subs = append(subs, s) }
	return subs
}

func (e *Engine) resolveURL(rawURL string, base *url.URL) string {
	if base == nil { return rawURL }
	rawURL = strings.TrimSpace(rawURL)
	if strings.HasPrefix(rawURL, "http://") || strings.HasPrefix(rawURL, "https://") { return rawURL }
	if strings.HasPrefix(rawURL, "//") { return base.Scheme + ":" + rawURL }
	parsed, err := url.Parse(rawURL)
	if err != nil { return "" }
	return base.ResolveReference(parsed).String()
}

func (e *Engine) cleanURL(u string) string {
	u = strings.TrimSpace(u)
	u = strings.Trim(u, `"'`)
	u = strings.ReplaceAll(u, `\/`, `/`)
	if len(u) < 3 { return "" }

	// 过滤 data: URI
	if strings.HasPrefix(strings.ToLower(u), "data:") { return "" }

	cssPrefixes := []string{"width:", "height:", "position:", "color:", "padding:", "margin:",
		"font-", "background", "display:", "border:", "top:", "left:", "right:", "bottom:",
		"flex-", "align-", "justify-", "overflow", "z-index", "opacity", "transform",
		"device-width", "initial-scale", "viewport", "charset", "utf-8", "text/css",
		"application/", "max-age", "no-cache", "no-store", "private", "public"}
	for _, p := range cssPrefixes {
		if strings.HasPrefix(strings.ToLower(u), p) { return "" }
	}
	if !strings.Contains(u, "/") && !strings.Contains(u, ".") && !strings.Contains(u, "?") && !strings.Contains(u, "&") && !strings.Contains(u, "=") && !strings.Contains(u, ":") {
		if len(u) <= 30 { return "" }
	}
	if strings.Contains(u, " ") { return "" }
	// 过滤以逗号或分号结尾的（JS语法片段）
	if strings.HasSuffix(u, ",") || strings.HasSuffix(u, ";") { return "" }
	// 过滤 device-width/initial-scale 等viewport属性值
	lower := strings.ToLower(u)
	if strings.Contains(lower, "device-width") || strings.Contains(lower, "initial-scale") ||
		strings.HasPrefix(lower, "width=") || strings.HasPrefix(lower, "height=") { return "" }
	if len(u) > 2000 { return "" }
	return u
}

func (e *Engine) getMainDomain(host string) string {
	if idx := strings.Index(host, ":"); idx != -1 { host = host[:idx] }
	parts := strings.Split(host, ".")
	if len(parts) <= 2 { return host }
	specialTLDs := map[string]bool{
		"com.cn": true, "net.cn": true, "org.cn": true, "gov.cn": true,
		"co.uk": true, "org.uk": true, "ac.uk": true, "co.jp": true, "or.jp": true, "ne.jp": true,
	}
	if len(parts) >= 3 {
		lastTwo := parts[len(parts)-2] + "." + parts[len(parts)-1]
		if specialTLDs[lastTwo] && len(parts) >= 4 { return parts[len(parts)-3] + "." + lastTwo }
	}
	return parts[len(parts)-2] + "." + parts[len(parts)-1]
}

// ============ 数据访问 ============

func (e *Engine) GetResult(taskID string) *ScanResult {
	e.mu.RLock()
	r := e.memCache[taskID]
	e.mu.RUnlock()
	if r != nil && r.Status == "done" && len(r.URLList) > 0 { return r }
	if r != nil && r.Status == "running" { return r }
	if e.store != nil {
		full, err := e.store.LoadTask(taskID)
		if err == nil && full != nil {
			e.mu.Lock()
			e.memCache[taskID] = full
			e.mu.Unlock()
			return full
		}
	}
	return r
}

func (e *Engine) ListTasks() []*ScanResult {
	if e.store != nil {
		tasks, err := e.store.ListTasks()
		if err == nil {
			e.mu.Lock()
			for _, t := range tasks {
				if _, ok := e.memCache[t.TaskID]; !ok { e.memCache[t.TaskID] = t }
			}
			e.mu.Unlock()
			return tasks
		}
	}
	e.mu.RLock()
	defer e.mu.RUnlock()
	var tasks []*ScanResult
	for _, v := range e.memCache { tasks = append(tasks, v) }
	return tasks
}

func (e *Engine) DeleteTask(taskID string) {
	e.mu.Lock()
	delete(e.memCache, taskID)
	e.mu.Unlock()
	if e.store != nil { e.store.DeleteTask(taskID) }
}

func (e *Engine) uniqueJSFiles(files []JSFile) []JSFile {
	seen := make(map[string]bool)
	var result []JSFile
	for _, f := range files {
		if !seen[f.URL] { seen[f.URL] = true; result = append(result, f) }
	}
	return result
}

func (e *Engine) uniqueURLs(urls []URLResult) []URLResult {
	seen := make(map[string]bool)
	var result []URLResult
	for _, u := range urls {
		if !seen[u.URL] { seen[u.URL] = true; result = append(result, u) }
	}
	return result
}

func (e *Engine) uniqueStrings(strs []string) []string {
	seen := make(map[string]bool)
	var result []string
	for _, s := range strs {
		if !seen[s] { seen[s] = true; result = append(result, s) }
	}
	return result
}

func (e *Engine) uniqueInfos(infos []InfoItem) []InfoItem {
	seen := make(map[string]bool)
	var result []InfoItem
	for _, i := range infos {
		key := i.Type + ":" + i.Value
		if !seen[key] { seen[key] = true; result = append(result, i) }
	}
	return result
}

// collectRawURLs 收集清洗前的原始URL列表（用于规则增强对比）
func (e *Engine) collectRawURLs(urls []URLResult) []string {
	var raw []string
	seen := make(map[string]bool)
	for _, u := range urls {
		if !seen[u.URL] {
			seen[u.URL] = true
			raw = append(raw, u.URL)
		}
	}
	return raw
}

// classifyURLs 用URLPatterns对URL列表做分类统计
func (e *Engine) classifyURLs(urls []URLResult) map[string]int {
	categories := make(map[string]int)
	if len(e.cfg.URLPatterns) == 0 {
		return categories
	}

	for _, ur := range urls {
		for _, pattern := range e.cfg.URLPatterns {
			re, err := regexp.Compile(pattern)
			if err != nil { continue }
			if re.MatchString(ur.URL) {
				cat := classifyPattern(pattern)
				categories[cat]++
				break // 每个URL只归入第一个匹配的分类
			}
		}
	}
	return categories
}

func classifyPattern(p string) string {
	switch {
	case strings.HasPrefix(p, ":"):
		return "端口"
	case strings.HasPrefix(p, "/"):
		return "路径"
	case strings.HasPrefix(p, "."):
		return "扩展名"
	case strings.Contains(p, "[?&]") || strings.Contains(p, "\\?") || strings.Contains(p, "?["):
		return "参数"
	case strings.Contains(p, "https?://"):
		return "域名"
	default:
		return "其他"
	}
}

// astExtractFromJS AST增强URL提取
func (e *Engine) astExtractFromJS(jsContent string) []string {
	extractor := NewASTExtractor()
	cleaned := CleanJSContent(jsContent)
	return extractor.ExtractFromJS(cleaned)
}