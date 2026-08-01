# 使用手册

## 1. 启动系统

### 1.1 Docker部署（推荐）

```bash
cd web-jstool
docker-compose up -d
# 访问 http://localhost
```

### 1.2 本地开发

```bash
# 终端1: 后端
cd backend
export GOPROXY=https://goproxy.cn,direct
go build -o jstool.exe .
./jstool.exe

# 终端2: 前端
cd frontend
npm install
npx vite --host 0.0.0.0 --port 3000

# 访问 http://localhost:3000
```

### 1.3 验证

```bash
curl http://localhost:8080/api/health
# {"service":"jstool-backend","status":"ok","storage":"sqlite"}
```

## 2. 界面操作

### 2.1 新建扫描

左侧菜单 → **新建扫描**

**单个URL**:
1. 在"目标URL"输入框输入 `https://example.com`
2. 配置参数（可选）
3. 点击 **开始扫描**

**批量URL**:
1. 在"批量URL"文本框中每行输入一个URL
2. 或点击 **导入URL文件** 上传 .txt/.csv 文件
3. 开启 **批量独立处理**（每个URL独立任务）

**扫描参数说明**:

| 参数 | 说明 | 推荐值 |
|------|------|--------|
| 扫描模式 | 1=正常 2=深入 3=安全 | 2 |
| 爬取深度 | 1-3层 | 1（快速）/2（全面） |
| 线程数 | 1-200 | 20-50 |
| 超时 | 5-120秒 | 30 |
| Fuzz模式 | 0=关闭 1=递减 2=2级 3=3级 | 0 |
| 同域过滤 | 只保留目标域名URL | 开启 |
| 排除外站JS | 不下载其他域名JS | 开启 |

### 2.2 扫描结果

扫描完成后自动跳转到结果页面。

**统计卡片**: JS文件数 / URL数 / 子域名数 / 敏感信息数

**Tab切换**:
- **JS文件**: 表格列出所有发现的JS文件（URL/状态码/大小）
- **URL**: 表格列出提取的所有URL（含状态码/页面标题/来源JS）
- **子域名**: 标签展示发现的子域名
- **敏感信息**: Alert + 表格展示（类型/值/来源）
- **Fuzz**: Fuzz探测结果

**导出**: JSON / CSV / Excel / HTML 四种格式

### 2.3 任务历史

左侧菜单 → **任务历史**

- 搜索框：按URL关键词搜索
- 刷新按钮：重新加载列表
- 查看：加载完整结果
- 导出：直接导出该任务
- 删除：删除任务及数据

### 2.4 规则配置

左侧菜单 → **规则配置**

可编辑的规则面板（折叠展开）：
- **JS提取规则**: 从HTML提取JS文件的正则
- **URL提取规则**: 从JS内容提取URL的正则（核心5条）
- **敏感信息-手机号**: 手机号正则
- **敏感信息-其他**: 密码/AccessKey等
- **域名黑名单**: 排除的CDN/统计域名
- **JS Fuzz字典**: Fuzz探测的JS文件名列表

> 修改后自动保存（500ms防抖），配置热更新不需要重启。

## 3. API使用

### 3.1 创建扫描

```bash
curl -X POST http://localhost:8080/api/scan \
  -H "Content-Type: application/json" \
  -d '{
    "url": "https://example.com",
    "mode": 2,
    "ch": 20,
    "timeout": 30,
    "crawl_depth": 1,
    "same_domain": true
  }'
```

返回:
```json
{"task_id":"task_123456","status":"running","message":"扫描已启动，共 1 个URL"}
```

### 3.2 查询结果

```bash
curl http://localhost:8080/api/task/task_123456
```

### 3.3 导出

```bash
# JSON
curl "http://localhost:8080/api/export/task_123456?format=json" -o report.json

# Excel
curl "http://localhost:8080/api/export/task_123456?format=xlsx" -o report.xlsx

# HTML
curl "http://localhost:8080/api/export/task_123456?format=html" -o report.html
```

### 3.4 AI规则增强

```bash
curl -X POST http://localhost:8080/api/enhance/task_123456
```

### 3.5 任务搜索

```bash
# 按URL搜索
curl "http://localhost:8080/api/tasks?q=example.com"

# 按状态筛选
curl "http://localhost:8080/api/tasks?status=done"
```

## 4. 参数速查

### 4.1 TaskRequest 完整参数

```json
{
  "url": "单个URL",
  "urls": ["批量URL列表"],
  "mode": 2,
  "crawl_depth": 1,
  "deep_crawl": false,
  "ch": 50,
  "timeout": 30,
  "fuzz_mode": 0,
  "status": "all",
  "cookie": "",
  "proxy": "",
  "user_agent": "",
  "same_domain": true,
  "exclude_external": true,
  "js_mode": false,
  "split_tasks": false
}
```

### 4.2 ScanResult 字段

```json
{
  "task_id": "任务ID",
  "url": "目标URL",
  "status": "done|running|error",
  "js_files": [{"url","status","size"}],
  "urls": [{"url","status","size","title","redirect","source"}],
  "subdomains": ["子域名"],
  "infos": [{"type","value","source","match"}],
  "fuzz_results": [{"type","url","status","size"}],
  "raw_urls": ["清洗前URL"],
  "stats": {
    "total_js_files", "total_urls", "total_subdomains",
    "total_infos", "total_fuzz", "duration", "progress"
  }
}
```

## 5. 故障排查

### 5.1 前端拒绝连接

```bash
# 检查端口
netstat -ano | grep 3000

# 重启前端
cd frontend && npx vite --host 0.0.0.0 --port 3000
```

### 5.2 URL提取为0

检查 `config.yaml` 中 `url_find` 是否为5条提取规则（不是分类规则）。

```bash
curl http://localhost:8080/api/config | python -c "import sys,json;c=json.load(sys.stdin);print(c['url_find'])"
```

应显示5条包含 `[a-zA-Z]{1,10}://` 等模式的正则。

### 5.3 编译失败

```bash
# 使用国内代理
export GOPROXY=https://goproxy.cn,direct
go build -o jstool.exe .
```

### 5.4 数据丢失

数据存储在 `backend/data/jstool.db` (SQLite)，检查该文件是否存在。

## 6. 目录结构

```
web-jstool/
├── README.md
├── docs/
│   ├── PRODUCT_MANUAL.md    # 产品手册
│   └── USER_MANUAL.md       # 本文件
├── docker-compose.yml
├── backend/
│   ├── main.go              # 入口
│   ├── config.yaml          # 配置文件(自动生成)
│   ├── data/                # SQLite数据库
│   ├── agent/               # AI Agent
│   ├── api/                 # API层
│   ├── config/              # 配置管理
│   ├── crawler/             # 爬虫引擎
│   └── result/              # 导出
└── frontend/
    ├── Dockerfile
    ├── nginx.conf
    └── src/
        ├── App.tsx
        └── api/
```