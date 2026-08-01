package config

import (
	"os"

	"gopkg.in/yaml.v3"
)

// Config 全局配置
type Config struct {
	URL        string   `yaml:"url" json:"url"`
	File       string   `yaml:"file" json:"file"`
	Mode       int      `yaml:"mode" json:"mode"`
	Status     string   `yaml:"status" json:"status"`
	Ch         int      `yaml:"ch" json:"ch"`
	Timeout    int      `yaml:"timeout" json:"timeout"`
	Proxy      string   `yaml:"proxy" json:"proxy"`
	Cookie     string   `yaml:"cookie" json:"cookie"`
	UserAgent  string   `yaml:"user_agent" json:"user_agent"`

	// JSFinder 特有
	DeepCrawl bool `yaml:"deep_crawl" json:"deep_crawl"`
	JSMode    bool `yaml:"js_mode" json:"js_mode"`

	// URLFinder 特有
	FuzzMode int `yaml:"fuzz_mode" json:"fuzz_mode"`

	// 正则规则
	JSFind   []string              `yaml:"js_find" json:"js_find"`
	URLFind  []string              `yaml:"url_find" json:"url_find"`
	URLPatterns []string           `yaml:"url_patterns" json:"url_patterns"` // URL分类匹配规则(不用于提取)
	InfoFind map[string][]string   `yaml:"info_find" json:"info_find"`

	// 危险路由
	DangerousRoutes []string `yaml:"dangerous_routes" json:"dangerous_routes"`

	// JS Fuzz 字典
	JSFuzzDict []string `yaml:"js_fuzz_dict" json:"js_fuzz_dict"`

	// 域名黑名单
	DomainBlacklist []string `yaml:"domain_blacklist" json:"domain_blacklist"`
	// #3: 域名白名单正则
	DomainWhitelist string `yaml:"domain_whitelist" json:"domain_whitelist"`

	// LLM API 配置(敏感信息:请勿提交真实密钥,优先使用环境变量 LLM_API_KEY / LLM_API_BASE 提供)
	APIKey      string `yaml:"api_key" json:"api_key"`
	LLMEndpoint string `yaml:"llm_endpoint" json:"llm_endpoint"`
}

// DefaultConfig 返回默认配置
// 由 gen_rules_main.go 自动生成，来源：正则规则库_JS资产.xlsx (139条规则)
func DefaultConfig() *Config {
	c := &Config{
		Mode:      2,
		Status:    "all",
		Ch:        50,
		Timeout:   30,
		UserAgent: "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36",
		JSFind: []string{
			`\.js(?:\?|$)`,
			`\.jsp(?:\?|$)`,
			`\.aspx?(?:\?|$)`,
			`\.php(?:\?|$)`,
		},
		URLFind: []string{
			`:809[08]/`,
			`/(?:api|rest|service|rpc)/(?:v\d+/)?`,
			`/jquery[\w.\-]*\.js`,
			`\.docx?(?:\?|$)`,
			`:8060/`,
			`/(?:uploads?|uploadfiles?|attachments?|images?|pics?|avatars?|files?)/(?:20\d{4}|20\d{2}/)`,
			`\.xlsx?(?:\?|$)`,
			`/(?:login|signin|logon|auth/login)(?:\.\w+)?(?:\?|$)`,
			`\.json(?:\?|$)`,
			`:8088/`,
			`/(?:api/search|search/api|search\.do|search\.aspx)`,
			`/(?:api/attachment|attachment/api|getAttachment)`,
			`/bootstrap[\w.\-]*\.(?:js|css)`,
			`/(?:jsonp/|callback=|\.jsonp)`,
			`\.(?:zip|rar|tar|gz|7z|bz2)(?:\?|$)`,
			`/(?:echarts|ec\.)[\w.\-]*\.js`,
			`/(?:echarts|ec\.)[\w.\-]*\.js`,
			`/moment[\w.\-]*\.js`,
			`\.pptx?(?:\?|$)`,
			`/swiper[\w.\-]*\.(?:js|css)`,
			`:9000/`,
			`/layui[\w.\-]*\.(?:js|css)`,
			`/wp-(?:content|includes|admin)/`,
			`\.(?:exe|dll|so|bin)(?:\?|$)`,
			`/lodash[\w.\-]*\.js`,
			`/(?:swagger|api-docs|openapi|swagger-ui)`,
			`/(?:sso|cas|oauth|saml|openid)(?:/|\.)`,
			`/(?:vue|vuex|vuetify|vue-router)[\w.\-]*\.js`,
			`:8999/`,
			`\.properties(?:\?|$)`,
			`/(?:element[\w.\-]*|eleme)[\w.\-]*\.(?:js|css)`,
			`/(?:register|signup|reg)(?:\.\w+)?(?:\?|$)`,
			`/(?:react|react-dom|redux)[\w.\-]*\.js`,
			`/axios[\w.\-]*\.js`,
			`/(?:ruoyi|ry-)[\w.\-]*`,
			`[?&](?:path|file|url|src|include|require)=[^&]+\.\w{2,4}`,
			`/(?:resetpwd|forgot|changepwd|resetpassword)`,
			`/spring[\w.\-]*\.js`,
			`/tinymce[\w.\-]*\.(?:js|css)`,
			`/webuploader[\w.\-]*\.js`,
			`/kindeditor[\w.\-]*\.(?:js|css|php|jsp|asp)`,
			`\.(?:bak|backup|old|orig|swp|~|save)(?:\?|$)`,
			`nginx[\w.\-]*`,
			`/druid/(?:index\.html|login\.html)`,
			`[?&](?:upload|file|attachment|avatar|image|img)=`,
			`[?&]xml=`,
			`[?&](?:template|tpl|view|theme)=`,
			`/(?:api/userlist|user/list|getUserList|api/member)`,
			`/(?:api/download|download/api|file/download|down\.php|download\.aspx)`,
			`/(?:api/config|config/api|getconfig|sysconfig)`,
			`/druid/(?:index|stat|websession|sql)`,
			`/actuator/(?:env|heapdump|mappings|beans|configprops)`,
			`/(?:webservice|wsdl|soap|asmx|service\.asmx)`,
			`/(?:graphql|graphiql|gql)`,
			`/(?:angular|ng-)[\w.\-]*\.js`,
			`/thinkphp[\w.\-]*|/ThinkPHP/`,
			`/laravel[\w.\-]*\.(?:js|css)`,
			`/jeecg[\w.\-]*`,
			`/(?:yonyou|yy-|uap|nc/)`,
			`/dede/|dedecms`,
			`/discuz[\w.\-]*|forum\.php`,
			`/phpcms/|phpsso/`,
			`/ecshop[\w.\-]*`,
			`/e/extend/|empirecms`,
			`/tomcat[\w.\-]*|/manager/html`,
			`/minio/(?:webrpc|health|login)`,
			`/jenkins[\w.\-]*`,
			`/ueditor[\w.\-]*\.(?:js|css|php|jsp|asp)`,
			`/ckeditor[\w.\-]*\.(?:js|css)`,
			`/highcharts[\w.\-]*\.js`,
			`/d3[\w.\-]*\.js`,
			`:8080/`,
			`:8888/`,
			`:8443/`,
			`:7777/`,
			`\.ya?ml(?:\?|$)`,
			`\.env(?:\?|$)`,
			`\.(?:cfg|conf|config)(?:\?|$)`,
			`\.pdf(?:\?|$)`,
			`\.(?:war|jar|ear)(?:\?|$)`,
			`/\.git/`,
			`/\.svn/`,
			`/\.DS_Store`,
			`/WEB-INF/`,
			`/META-INF/`,
			`/phpinfo\.php|/\?=phpinfo`,
			`/(?:debug|test|dev)/(?:index|login|\.php)`,
			`/(?:trace|track|logview)`,
			`/(?:temp|tmp|cache)/(?:20\d{4}|\.php)`,
		},
		InfoFind: map[string][]string{
			"api_key": {
				`(?i)(?:api[_-]?key|apikey)[\s:=]+[\x27\x22]?[0-9a-zA-Z\-]{20,}`,
			},
			"aws_key": {
				`(?i)(?:access[_-]?key[_-]?id|AKIA[0-9A-Z]{16})`,
			},
			"bankcard": {
				`\b[1-9]\d{15,18}\b`,
			},
			"bearer": {
				`(?i)bearer\s+[0-9a-zA-Z\-_\.=]{20,}`,
			},
			"config_leak": {
				`(?i)(?:webhook|callback|notify)[\s:=]+[\x27\x22]?https?://[^\s\x27\x22]+`,
				`(?i)(?:cdn[_-]?key|domain[_-]?key)[\s:=]+[\x27\x22]?[0-9a-zA-Z]{16,}`,
			},
			"crypto_key": {
				`-----BEGIN\s+(?:RSA\s+)?PRIVATE\s+KEY-----`,
				`-----BEGIN\s+OPENSSH\s+PRIVATE\s+KEY-----`,
				`(?i)(?:aes[_-]?key|encrypt[_-]?key)[\s:=]+[\x27\x22]?[0-9a-zA-Z+/=]{16,}`,
				`-----BEGIN\s+(?:RSA\s+)?PUBLIC\s+KEY-----`,
				`(?i)(?:token|auth|key|secret|sign|signature)[\s:=]+[\x27\x22]?[A-Za-z0-9+/=]{40,}`,
			},
			"db_conn": {
				`(?i)(?:jdbc|mysql|postgresql|mongodb|redis|sqlserver)://[^\s\x27\x22]+`,
			},
			"email": {
				`\b[a-zA-Z0-9._%+-]+@[a-zA-Z0-9.-]+\.[a-zA-Z]{2,}\b`,
			},
			"hash": {
				`\b[a-f0-9]{32}\b`,
				`\b[a-f0-9]{40}\b`,
			},
			"idcard": {
				`\b[1-9]\d{5}(?:19|20)\d{2}(?:0[1-9]|1[0-2])(?:0[1-9]|[12]\d|3[01])\d{3}[\dXx]\b`,
			},
			"internal_ip": {
				`\b(?:10\.\d{1,3}|172\.(?:1[6-9]|2\d|3[01])|192\.168)\.\d{1,3}\.\d{1,3}\b`,
			},
			"jwt": {
				`(?i)eyJ[a-zA-Z0-9\-_]+\.eyJ[a-zA-Z0-9\-_]+\.[a-zA-Z0-9\-_]+`,
			},
			"oss": {
				`(?i)(?:oss-|s3\.|cos\.|obs\.)[a-z0-9\-]+\.(?:aliyuncs|amazonaws|myqcloud|huaweicloud)\.com`,
				`(?i)(?:bucket|bucketname)[\s:=]+[\x27\x22]?[a-z0-9\-]{3,}`,
			},
			"other": {
				`/(?:static|assets|resources|public)/(?:js|css|img|font|libs)/`,
				`[?&]id=\d+`,
				`[?&]page=\d+`,
				`[?&](?:pid|cid|catid|typeid|articleid)=\d+`,
				`[?&](?:cmd|exec|command|shell|run|do)=`,
				`[?&](?:url|redirect|target|link|goto|return|next|referer)=https?://`,
				`[?&]callback=\w+`,
				`/(?:api/upload|upload/api|file/upload|uploadfile|upload\.php)`,
				`\.xml(?:\?|$)`,
				`\.sql(?:\?|$)`,
			},
			"password": {
				`(?i)(?:password|passwd|pwd)[\s:=]+[\x27\x22][^\x27\x22\s]{6,}`,
			},
			"phone": {
				`\b1[3-9]\d{9}\b`,
			},
			"secret_key": {
				`(?i)(?:secret[_-]?(?:access[_-]?)?key|SK[^a-z])[\s:=]+[\x27\x22]?[0-9a-zA-Z/+]{30,}`,
				`(?i)(?:app[_-]?secret|appsecret)[\s:=]+[\x27\x22]?[0-9a-zA-Z]{16,}`,
			},
			"token": {
				`/(?:gettoken|refreshtoken|accesstoken|api/token)`,
			},
		},
		DangerousRoutes: []string{
			`/(?:config|setting|setup)(?:/|\.|\?|$)`,
			`/(?:manage|manager|Management)(?:/|\.)`,
			`/(?:console|dashboard)(?:/|\.)`,
			`/(?:console|wls-wsat)`,
			`/(?:admin|Admin)(?:/|\.|\?|$)`,
			`/(?:system|sys)(?:/login|/index|\.do|\.jsp)`,
			`/wp-admin/`,
			`/dede/(?:login|index)\.php`,
			`/admin\.php`,
			`/(?:manager|host-manager)/html`,
			`/phpmyadmin/`,
		},
		JSFuzzDict: []string{
			"login.js", "app.js", "main.js", "config.js", "admin.js",
			"info.js", "open.js", "user.js", "input.js", "list.js",
			"upload.js", "api.js", "index.js", "common.js", "vendor.js",
			"dashboard.js", "setting.js", "profile.js", "register.js",
			"forgot.js", "reset.js", "search.js", "download.js", "export.js",
			"backup.js", "debug.js", "test.js", "dev.js", "staging.js",
			"router.js", "store.js", "utils.js", "helper.js", "service.js",
			"request.js", "http.js", "ajax.js", "fetch.js", "websocket.js",
			"sw.js", "workbox.js", "firebase.js", "sdk.js", "bundle.js",
		},
		DomainBlacklist: []string{
			"google.com", "facebook.com", "twitter.com",
			"googletagmanager.com", "gstatic.com",
			"cdnjs.cloudflare.com", "unpkg.com", "jsdelivr.net",
			"googlesyndication.com", "doubleclick.net",
			"baidustatic.com", "bdstatic.com", "alicdn.com",
			"cloudfront.net", "fastly.net", "cdn.jsdelivr.net",
		},
	}

	// 合并URL全量规则库 — 放到URLPatterns而不是URLFind（避免干扰提取逻辑）
	urlFull, infoFull, dangerFull := getURLFullRules()
	
	// 保留原有URLFind作为提取规则，把扩充规则放到URLPatterns
	// URLFind前5条是提取规则(从JS内容提取URL)，其余是分类规则
	if len(c.URLFind) > 5 {
		c.URLPatterns = append(c.URLPatterns, c.URLFind[5:]...)
		c.URLFind = c.URLFind[:5]
	}
	// 但确保前5条是真正的提取规则（从JS源码中提取URL）
	// 如果被覆盖了，恢复原始提取规则
	c.URLFind = []string{
		`(?:")((?:[a-zA-Z]{1,10}://|//)[^"/]{1,}\.[a-zA-Z]{2,}[^"\s]*)(?:"|')`,
		`(?:")(/[^"^']{1,})(?:"|')`,
		`(?:=)("[^"]+")`,
		`(?:href=")([^"]*)`,
		`(?:action=")([^"]*)`,
	}
	c.URLPatterns = append(c.URLPatterns, urlFull...)
	for k, v := range infoFull {
		if c.InfoFind[k] == nil { c.InfoFind[k] = v } else { c.InfoFind[k] = append(c.InfoFind[k], v...) }
	}
	c.InfoFind = mergeInfoFind(c.InfoFind, NewExpandedInfoFinder().ExtraPatterns())
	c.DangerousRoutes = append(c.DangerousRoutes, dangerFull...)

	return c
}

func mergeInfoFind(base, extra map[string][]string) map[string][]string {
	for k, v := range extra {
		if base[k] == nil { base[k] = v } else { base[k] = append(base[k], v...) }
	}
	return base
}

func NewExpandedInfoFinder() *ExpandedInfoFinder { return &ExpandedInfoFinder{} }
type ExpandedInfoFinder struct{}

func (e *ExpandedInfoFinder) ExtraPatterns() map[string][]string {
	return map[string][]string{
		"aliyun_ak":    {`LTAI[0-9A-Za-z]{16,20}`},
		"tencent_ak":   {`AKID[0-9A-Za-z]{13,32}`},
		"huawei_ak":    {`[A-Z0-9]{20}\.[A-Z0-9]{20}`},
		"qiniu_ak":     {`[A-Za-z0-9\-_]{40,50}:[\w+/=]{40,50}`},
		"redis_conn":   {`redis://[^\s"']{6,}`},
		"mongo_conn":   {`mongodb(?:\+srv)?://[^\s"']{6,}`},
		"kafka_conn":   {`kafka://[^\s"']{6,}`},
		"rabbitmq_conn": {`amqps?://[^\s"']{6,}`},
		"webhook_url":  {`https://oapi\.dingtalk\.com/robot/send\?access_token=[a-z0-9]+`},
		"wecom_webhook": {`https://qyapi\.weixin\.qq\.com/cgi-bin/webhook/send\?key=[a-z0-9\-]+`},
		"feishu_webhook": {`https://open\.feishu\.cn/open-apis/bot/v2/hook/[a-z0-9\-]+`},
		"ssl_cert":     {`-----BEGIN CERTIFICATE-----`},
		"ssh_key":      {`-----BEGIN (?:RSA |EC |OPENSSH )?PRIVATE KEY-----`},
		"vpn_addr":     {`(?:vpn|openvpn|wireguard)\.(?:[a-z0-9\-]+\.)+[a-z]{2,}`},
		"ldap_addr":    {`ldaps?://[^\s"']{6,}`},
	}
}

// LoadConfig 从文件加载配置
func LoadConfig(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}

	cfg := DefaultConfig()
	if err := yaml.Unmarshal(data, cfg); err != nil {
		return nil, err
	}

	// 清理占位值
	if cfg.DomainWhitelist == "__EMPTY__" { cfg.DomainWhitelist = "" }
	if cfg.Proxy == "__EMPTY__" { cfg.Proxy = "" }
	if cfg.Cookie == "__EMPTY__" { cfg.Cookie = "" }

	return cfg, nil
}

// SaveConfig 持久化配置到文件（H4）
func SaveConfig(path string, cfg *Config) error {
	data, err := yaml.Marshal(cfg)
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0644)
}