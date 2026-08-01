package crawler

// TaskRequest 任务请求（全面增强版）
type TaskRequest struct {
	// 目标URL（支持单个或多个）
	URL   string   `json:"url"`
	URLs  []string `json:"urls"` // 批量URL列表

	// 扫描模式
	Mode       int  `json:"mode"`        // 1=正常 2=深入 3=安全
	CrawlDepth int  `json:"crawl_depth"` // 爬取深度: 1/2/3 层（替代deep_crawl bool）
	DeepCrawl  bool `json:"deep_crawl"`  // 兼容旧版

	// 过滤
	Status    string `json:"status"`     // 状态码过滤
	SameDomain bool  `json:"same_domain"` // 是否只保留同域结果（默认true）
	ExcludeExternal bool `json:"exclude_external"` // 排除外站JS

	// 性能
	Ch      int `json:"ch"`      // 线程数
	Timeout int `json:"timeout"` // 超时(秒)

	// Fuzz
	FuzzMode int `json:"fuzz_mode"` // 0=关闭 1=递减 2=2级 3=3级

	// 认证
	Cookie string `json:"cookie"`
	Proxy  string `json:"proxy"`
	UserAgent string `json:"user_agent"`

	JSMode bool `json:"js_mode"`
	SplitTasks bool `json:"split_tasks"` // #5: 批量URL独立处理（每个URL独立任务）
}

// TaskResponse 任务响应
type TaskResponse struct {
	TaskID  string `json:"task_id"`
	Status  string `json:"status"`
	Message string `json:"message"`
}

// ScanResult 扫描结果
type ScanResult struct {
	TaskID    string       `json:"task_id"`
	URL       string       `json:"url"`
	URLs      []string     `json:"batch_urls,omitempty"` // 批量时展示
	Status    string       `json:"status"`
	StartTime string       `json:"start_time"`
	EndTime   string       `json:"end_time"`
	JSFiles   []JSFile     `json:"js_files"`
	URLList    []URLResult  `json:"urls"`
	Subdomains []string    `json:"subdomains"`
	Infos     []InfoItem   `json:"infos"`
	FuzzResults []FuzzResult `json:"fuzz_results"`
	Stats     ScanStats    `json:"stats"`
	// 增强: 清洗前原始数据（用于规则增强）
	RawURLs   []string     `json:"raw_urls,omitempty"`
}

// JSFile JS文件
type JSFile struct {
	URL     string `json:"url"`
	Status  int    `json:"status"`
	Size    int64  `json:"size"`
	Content string `json:"content,omitempty"`
}

// URLResult URL结果
type URLResult struct {
	URL      string `json:"url"`
	Status   int    `json:"status"`
	Size     int64  `json:"size"`
	Title    string `json:"title"`
	Redirect string `json:"redirect"`
	Source   string `json:"source"`
}

// InfoItem 敏感信息
type InfoItem struct {
	Type   string `json:"type"`
	Value  string `json:"value"`
	Source string `json:"source"`
	Match  string `json:"match"`
}

// FuzzResult Fuzz结果
type FuzzResult struct {
	Type   string `json:"type"`
	URL    string `json:"url"`
	Status int    `json:"status"`
	Size   int64  `json:"size"`
}

// ScanStats 扫描统计
type ScanStats struct {
	TotalJSFiles    int    `json:"total_js_files"`
	TotalURLs       int    `json:"total_urls"`
	TotalSubdomains int    `json:"total_subdomains"`
	TotalInfos      int    `json:"total_infos"`
	TotalFuzz       int    `json:"total_fuzz"`
	Duration        string `json:"duration"`
	Progress        int    `json:"progress"`
	// URLPatterns分类统计
	URLCategories   map[string]int `json:"url_categories,omitempty"` // 端口/路径/扩展名/参数/域名 → 命中数
}

// ExportRequest 导出请求
type ExportRequest struct {
	TaskID string `json:"task_id"`
	Format string `json:"format"` // json/csv/html/xlsx
}