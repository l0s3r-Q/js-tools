package api

import (
	"net/http"
	"strings"

	"web-jstool/backend/config"
	"web-jstool/backend/crawler"
	"web-jstool/backend/result"

	"github.com/gin-contrib/cors"
	"github.com/gin-gonic/gin"
)

// Server API服务
type Server struct {
	cfg      *config.Config
	engine   *crawler.Engine
	store    *crawler.Store
	enhancer *crawler.RuleEnhancer
	router   *gin.Engine
}

// NewServer 创建API服务
func NewServer(cfg *config.Config, engine *crawler.Engine, store *crawler.Store) *Server {
	gin.SetMode(gin.ReleaseMode)
	r := gin.Default()

	r.Use(cors.New(cors.Config{
		AllowOrigins:     []string{"*"},
		AllowMethods:     []string{"GET", "POST", "PUT", "DELETE", "OPTIONS"},
		AllowHeaders:     []string{"Origin", "Content-Type", "Accept", "Authorization"},
		AllowCredentials: true,
	}))

	s := &Server{
		cfg:      cfg,
		engine:   engine,
		store:    store,
		enhancer: crawler.NewRuleEnhancer(cfg, store),
		router:   r,
	}

	s.registerRoutes()
	return s
}

func (s *Server) registerRoutes() {
	api := s.router.Group("/api")
	{
		api.POST("/scan", s.handleScan)
		api.GET("/task/:taskId", s.handleGetTask)
		api.GET("/tasks", s.handleListTasks)
		api.DELETE("/task/:taskId", s.handleDeleteTask)
		api.GET("/export/:taskId", s.handleExport)
		api.GET("/config", s.handleGetConfig)
		api.PUT("/config", s.handleUpdateConfig)
		api.GET("/health", s.handleHealth)
		api.POST("/enhance/:taskId", s.handleEnhance)
	}
}

func (s *Server) handleScan(c *gin.Context) {
	var req crawler.TaskRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	// 校验至少有一个URL
	if req.URL == "" && len(req.URLs) == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "URL不能为空，请提供url或urls字段"})
		return
	}

	// 应用默认值
	if req.Mode == 0 { req.Mode = s.cfg.Mode }
	if req.Timeout == 0 { req.Timeout = s.cfg.Timeout }
	if req.Ch == 0 { req.Ch = s.cfg.Ch }
	if req.Cookie == "" { req.Cookie = s.cfg.Cookie }
	if req.CrawlDepth == 0 { req.CrawlDepth = 1 }

	resp := s.engine.StartScan(&req)
	c.JSON(http.StatusOK, resp)
}

func (s *Server) handleGetTask(c *gin.Context) {
	taskID := c.Param("taskId")
	r := s.engine.GetResult(taskID)
	if r == nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "任务不存在"})
		return
	}
	c.JSON(http.StatusOK, r)
}

func (s *Server) handleListTasks(c *gin.Context) {
	tasks := s.engine.ListTasks()

	// A2: 搜索/筛选
	q := c.DefaultQuery("q", "")
	status := c.DefaultQuery("status", "")

	if q != "" || status != "" {
		var filtered []*crawler.ScanResult
		for _, t := range tasks {
			if q != "" && !strings.Contains(strings.ToLower(t.URL), strings.ToLower(q)) {
				continue
			}
			if status != "" && t.Status != status {
				continue
			}
			filtered = append(filtered, t)
		}
		tasks = filtered
	}

	c.JSON(http.StatusOK, tasks)
}

func (s *Server) handleDeleteTask(c *gin.Context) {
	taskID := c.Param("taskId")
	s.engine.DeleteTask(taskID)
	c.JSON(http.StatusOK, gin.H{"message": "已删除"})
}

func (s *Server) handleExport(c *gin.Context) {
	taskID := c.Param("taskId")
	format := c.DefaultQuery("format", "json")

	r := s.engine.GetResult(taskID)
	if r == nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "任务不存在"})
		return
	}

	switch format {
	case "csv":
		data, err := result.ExportCSV(r)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		c.Header("Content-Type", "text/csv; charset=utf-8")
		c.Header("Content-Disposition", "attachment; filename=report.csv")
		c.Data(http.StatusOK, "text/csv; charset=utf-8", data)
	case "xlsx":
		data, err := result.ExportXLSX(r)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		c.Header("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
		c.Header("Content-Disposition", "attachment; filename=report.xlsx")
		c.Data(http.StatusOK, "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet", data)
	case "html":
		data := result.ExportHTML(r)
		c.Header("Content-Type", "text/html; charset=utf-8")
		c.Data(http.StatusOK, "text/html; charset=utf-8", data)
	default:
		data, err := result.ExportJSON(r)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		c.Header("Content-Type", "application/json; charset=utf-8")
		c.Header("Content-Disposition", "attachment; filename=report.json")
		c.Data(http.StatusOK, "application/json; charset=utf-8", data)
	}
}

func (s *Server) handleGetConfig(c *gin.Context) {
	c.JSON(http.StatusOK, s.cfg)
}

func (s *Server) handleUpdateConfig(c *gin.Context) {
	var cfg config.Config
	if err := c.ShouldBindJSON(&cfg); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	// 合并配置
	if cfg.Ch > 0 { s.cfg.Ch = cfg.Ch }
	if cfg.Timeout > 0 { s.cfg.Timeout = cfg.Timeout }
	if cfg.Mode > 0 { s.cfg.Mode = cfg.Mode }
	applyStr(&s.cfg.Proxy, cfg.Proxy)
	applyStr(&s.cfg.Cookie, cfg.Cookie)
	applyStr(&s.cfg.UserAgent, cfg.UserAgent)
	applyStr(&s.cfg.DomainWhitelist, cfg.DomainWhitelist)

	// 正则规则热更新
	if len(cfg.JSFind) > 0 { s.cfg.JSFind = cfg.JSFind }
	if len(cfg.URLFind) > 0 { s.cfg.URLFind = cfg.URLFind }
	if cfg.InfoFind != nil { s.cfg.InfoFind = cfg.InfoFind }
	if len(cfg.DangerousRoutes) > 0 { s.cfg.DangerousRoutes = cfg.DangerousRoutes }
	if len(cfg.JSFuzzDict) > 0 { s.cfg.JSFuzzDict = cfg.JSFuzzDict }
	if len(cfg.DomainBlacklist) > 0 { s.cfg.DomainBlacklist = cfg.DomainBlacklist }
	if cfg.DomainWhitelist != "" { s.cfg.DomainWhitelist = cfg.DomainWhitelist }

	c.JSON(http.StatusOK, gin.H{"message": "配置已更新", "config": s.cfg})

	// H4: 异步持久化到config.yaml
	go func() {
		config.SaveConfig("config.yaml", s.cfg)
	}()
}

// applyStr 安全应用字符串配置（空字符串=不修改，"__EMPTY__"=清空）
func applyStr(target *string, value string) {
	if value == "__EMPTY__" { *target = "" } else if value != "" { *target = value }
}

// handleEnhance AI规则增强
func (s *Server) handleEnhance(c *gin.Context) {
	taskID := c.Param("taskId")
	result := s.engine.GetResult(taskID)
	if result == nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "任务不存在"})
		return
	}

	// 构建原始数据（从RawURLs字段）
	rawData := &crawler.RawScanData{RawURLs: result.RawURLs}
	for _, u := range result.URLList {
		// RawURLs 已在引擎中保存
		_ = u
	}

	analysisResult, err := s.enhancer.EnhanceFromScan(result, rawData)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	if analysisResult == nil {
		c.JSON(http.StatusOK, gin.H{"message": "无清洗差异，跳过增强"})
		return
	}
	c.JSON(http.StatusOK, analysisResult)
}

func (s *Server) handleHealth(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{
		"status":  "ok",
		"service": "jstool-backend",
		"storage": "sqlite",
	})
}

func (s *Server) Run(addr string) error {
	return s.router.Run(addr)
}