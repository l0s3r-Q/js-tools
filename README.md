# JS Toolkit — URLFinder + JSFinder 融合平台

> 融合 [URLFinder](https://github.com/pingc0y/URLFinder) 和 [JSFinder](https://github.com/Threezh1/JSFinder) 全部功能的企业级 Web JS 资产扫描平台。支持 AI 规则自我进化、417条规则库、URL 自动分类。

## 快速开始

```bash
# Docker 一键部署
docker-compose up -d
# 访问 http://localhost

# 本地开发
cd backend && export GOPROXY=https://goproxy.cn,direct && go run . &
cd frontend && npm install && npx vite --host 0.0.0.0 --port 3000
```

## 核心能力

### JSFinder (100%)

| 功能 | 说明 |
|------|------|
| HTML解析 | BeautifulSoup 等价实现，提取 `<script>` 和 `<a>` 标签 |
| JS下载 | 并发下载所有 JS 文件（含内联脚本） |
| URL提取 | LinkFinder 正则：完整URL/相对路径/文件名模式 |
| 子域名提取 | 从 URL 中解析并去重子域名 |
| 深度爬取 | 1-3层递归：当前页 → 链接页 → 链接页的JS |
| process_url | 相对URL自动转绝对URL（5种情况） |
| 主域名判断 | 正确处理 com.cn/co.uk 等双后缀TLD |
| Cookie支持 | 携带 Cookie 访问需认证的页面 |

### URLFinder (100%)

| 功能 | 说明 |
|------|------|
| jsFind | 3条正则从HTML/JS提取 `.js` 文件 |
| urlFind | 5条正则提取URL（完整URL/相对路径/引号包裹/href/action） |
| infoFind | 18组44条敏感信息规则（手机/邮箱/身份证/银行卡/AWS/GitHub/数据库/密码等） |
| 扫描模式 | 正常(1)/深入(2)/安全(3) 三种模式 |
| 状态码验证 | 对每个提取的URL发起HTTP请求，获取状态码/响应大小/重定向/页面标题 |
| 302追踪 | 跟随重定向，记录最终URL |
| 目录Fuzz | 递减模式/2级组合/3级组合 |
| JS Fuzz | 44条JS文件名字典爆破 |
| 多格式导出 | JSON / CSV / HTML / XLSX (6个Sheet) |
| 域名过滤 | 黑名单16条 + 白名单正则 |
| 安全模式 | 31条危险路由自动跳过（delete/remove/admin/console等） |
| 404过滤 | 多数投票算法排除统一404页面 |

### 融合增强

| 功能 | 说明 |
|------|------|
| Web管理界面 | React + Ant Design：扫描表单/结果展示/任务历史/规则配置 |
| SQLite持久化 | 任务/JS/URL/子域名/敏感信息/Fuzz 全部入库，重启不丢失 |
| 批量URL | TextArea多行输入 + 文件导入(txt/csv) + 独立任务模式 |
| 线程控制 | 1-200可调，默认50并发 |
| 爬取深度 | 1/2/3层可调 |
| 同域过滤 | 只保留目标域名URL + 排除外站JS |
| 协议识别 | 自动补全 https:// |
| 错误重试 | HTTP请求3次重试，500ms/1s/1.5s 指数退避 |
| JS直解析 | -j 模式：直接把URL当JS内容解析 |
| 进度条 | 实时扫描进度 0-100% |
| 任务搜索 | 按URL关键词搜索 + 状态筛选 |
| 规则配置 | 前端面板编辑6类规则 + 500ms防抖 + 热更新 |
| config.yaml | 首次运行自动生成，支持热更新持久化 |
| User-Agent | 前端输入自定义UA + Accept-Language头 |
| URL分类 | 333条URLPatterns规则自动分类（端口/路径/扩展名/参数/域名） |

### AI 自我进化

| 功能 | 说明 |
|------|------|
| 多模型 | glm-5.2 → glm-5.1 → deepseek-v4-pro → deepseek-v4-flash 4级fallback |
| 差异分析 | 扫描后对比清洗前后URL差异 |
| 规则提炼 | AI 分析被过滤URL，自动生成正则规则 |
| 自动入库 | url_find/info_find/dangerous_routes 分类入库 |
| 配置持久化 | 新规则自动写入 config.yaml，下次扫描生效 |

## 架构

```
web-jstool/
├── README.md
├── docs/
│   ├── PRODUCT_MANUAL.md       # 产品手册
│   └── USER_MANUAL.md          # 使用手册
├── docker-compose.yml           # backend + frontend
├── backend/                    # Go + Gin + SQLite + excelize
│   ├── main.go                 # 入口: Store → Engine → Server
│   ├── config.yaml             # 自动生成, 417条规则, 热更新
│   ├── data/jstool.db          # SQLite持久化
│   ├── agent/agent.go          # AI Agent: 4模型fallback
│   ├── api/server.go           # RESTful API (10端点)
│   ├── config/config.go        # DefaultConfig + URLPatterns分离
│   ├── config/url_full_rules_gen.go  # URL全量规则库
│   ├── crawler/engine.go       # 核心引擎(~1000行)
│   ├── crawler/enhancer.go     # 规则增强引擎
│   ├── crawler/store.go        # SQLite持久化层
│   ├── crawler/types.go        # 数据结构
│   └── result/result.go        # JSON/CSV/HTML/XLSX导出
└── frontend/                   # React + TypeScript + Vite + Ant Design
    ├── Dockerfile + nginx.conf
    └── src/
        ├── App.tsx             # 主界面
        └── api/index.ts        # axios封装
```

## 技术栈

| 层 | 技术 |
|----|------|
| 后端 | Go 1.22+, Gin, SQLite(modernc), excelize, yaml.v3 |
| 前端 | React 19, TypeScript, Vite, Ant Design 5, Axios |
| AI | glm-5.2/5.1, deepseek-v4-pro/flash (4模型fallback) |
| 部署 | Docker + Nginx 反向代理 |

## 规则库 (417条)

| 层级 | 字段 | 数量 | 用途 |
|------|------|------|------|
| 提取层 | URLFind | 5 | 从JS源码提取URL（LinkFinder正则） |
| 分类层 | URLPatterns | 333 | 对已提取URL分类匹配（端口/路径/扩展名/参数/域名） |
| 敏感层 | InfoFind | 44(18组) | 敏感信息检测（手机/邮箱/身份证/银行卡/AWS/GitHub/数据库/密码等） |
| 路由层 | DangerousRoutes | 31 | 危险路由识别（后台入口/中间件管理页） |
| JS层 | JSFind | 4 | JS文件发现（.js/.php/.jsp/.asp） |
| Fuzz | JSFuzzDict | 44 | JS文件名字典 |
| 黑名单 | DomainBlacklist | 16 | CDN/统计域名过滤 |

## API

| 方法 | 路径 | 说明 |
|------|------|------|
| POST | /api/scan | 创建扫描任务 |
| GET | /api/task/:id | 获取任务结果（含url_categories分类统计） |
| GET | /api/tasks | 任务列表（?q=&status=） |
| DELETE | /api/task/:id | 删除任务 |
| GET | /api/export/:id | 导出（?format=json/csv/html/xlsx） |
| GET | /api/config | 获取配置 |
| PUT | /api/config | 更新配置（热更新） |
| POST | /api/enhance/:id | AI规则增强 |
| GET | /api/health | 健康检查 |

## 版本历史

| 版本 | 内容 |
|------|------|
| v3.3 | URLPatterns分类统计展示 + 完整README/Docs |
| v3.2 | JS资产规则库(139条) + URL全量规则库(278条) + AI引擎 + 进度条 + 搜索 + Docker |
| v3.1 | 目录Fuzz + 错误重试 + 域名白名单 + JS直解析 + 批量独立 |
| v3.0 | Stats去重 + cleanURL增强 + 错误处理 + 配置持久化 + 防抖 + URL验证 + 安全模式 + UA |
| v2.0 | 同域过滤 + 规则配置面板 + 爬取深度 + 批量URL + 线程控制 |
| v1.0 | SQLite持久化 + xlsx导出 + 基础Web界面 |

## License

MIT