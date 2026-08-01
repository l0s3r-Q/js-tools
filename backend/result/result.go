package result

import (
	"encoding/csv"
	"encoding/json"
	"fmt"
	"strings"

	"web-jstool/backend/crawler"

	"github.com/xuri/excelize/v2"
)

// ExportJSON 导出JSON格式
func ExportJSON(result *crawler.ScanResult) ([]byte, error) {
	return json.MarshalIndent(result, "", "  ")
}

// ExportCSV 导出CSV格式
func ExportCSV(result *crawler.ScanResult) ([]byte, error) {
	var buf strings.Builder
	w := csv.NewWriter(&buf)

	w.Write([]string{"=== JS Files ==="})
	w.Write([]string{"URL", "Status", "Size"})
	for _, js := range result.JSFiles {
		w.Write([]string{js.URL, fmt.Sprintf("%d", js.Status), fmt.Sprintf("%d", js.Size)})
	}

	w.Write([]string{""})
	w.Write([]string{"=== URLs ==="})
	w.Write([]string{"URL", "Status", "Source"})
	for _, u := range result.URLList {
		w.Write([]string{u.URL, fmt.Sprintf("%d", u.Status), u.Source})
	}

	w.Write([]string{""})
	w.Write([]string{"=== Subdomains ==="})
	for _, s := range result.Subdomains {
		w.Write([]string{s})
	}

	w.Write([]string{""})
	w.Write([]string{"=== Info ==="})
	w.Write([]string{"Type", "Value", "Source"})
	for _, info := range result.Infos {
		w.Write([]string{info.Type, info.Value, info.Source})
	}

	w.Flush()
	return []byte(buf.String()), w.Error()
}

// ExportXLSX 导出Excel格式
func ExportXLSX(result *crawler.ScanResult) ([]byte, error) {
	f := excelize.NewFile()

	// Sheet 1: 概览
	f.SetSheetName("Sheet1", "概览")
	overviewHeaders := []string{"任务ID", "目标URL", "状态", "耗时", "JS文件数", "URL数", "子域名数", "敏感信息数"}
	overviewValues := []string{
		result.TaskID, result.URL, result.Status, result.Stats.Duration,
		fmt.Sprintf("%d", result.Stats.TotalJSFiles), fmt.Sprintf("%d", result.Stats.TotalURLs),
		fmt.Sprintf("%d", result.Stats.TotalSubdomains), fmt.Sprintf("%d", result.Stats.TotalInfos),
	}
	for i, h := range overviewHeaders {
		cell, _ := excelize.CoordinatesToCellName(i+1, 1)
		f.SetCellValue("概览", cell, h)
	}
	for i, v := range overviewValues {
		cell, _ := excelize.CoordinatesToCellName(i+1, 2)
		f.SetCellValue("概览", cell, v)
	}

	// Sheet 2: JS文件
	if len(result.JSFiles) > 0 {
		f.NewSheet("JS文件")
		f.SetCellValue("JS文件", "A1", "URL")
		f.SetCellValue("JS文件", "B1", "状态码")
		f.SetCellValue("JS文件", "C1", "大小(B)")
		for i, js := range result.JSFiles {
			f.SetCellValue("JS文件", fmt.Sprintf("A%d", i+2), js.URL)
			f.SetCellValue("JS文件", fmt.Sprintf("B%d", i+2), js.Status)
			f.SetCellValue("JS文件", fmt.Sprintf("C%d", i+2), js.Size)
		}
	}

	// Sheet 3: URL
	if len(result.URLList) > 0 {
		f.NewSheet("URL")
		f.SetCellValue("URL", "A1", "URL")
		f.SetCellValue("URL", "B1", "状态码")
		f.SetCellValue("URL", "C1", "来源")
		for i, u := range result.URLList {
			f.SetCellValue("URL", fmt.Sprintf("A%d", i+2), u.URL)
			f.SetCellValue("URL", fmt.Sprintf("B%d", i+2), u.Status)
			f.SetCellValue("URL", fmt.Sprintf("C%d", i+2), u.Source)
		}
	}

	// Sheet 4: 子域名
	if len(result.Subdomains) > 0 {
		f.NewSheet("子域名")
		f.SetCellValue("子域名", "A1", "子域名")
		for i, s := range result.Subdomains {
			f.SetCellValue("子域名", fmt.Sprintf("A%d", i+2), s)
		}
	}

	// Sheet 5: 敏感信息
	if len(result.Infos) > 0 {
		f.NewSheet("敏感信息")
		f.SetCellValue("敏感信息", "A1", "类型")
		f.SetCellValue("敏感信息", "B1", "值")
		f.SetCellValue("敏感信息", "C1", "来源")
		for i, info := range result.Infos {
			f.SetCellValue("敏感信息", fmt.Sprintf("A%d", i+2), info.Type)
			f.SetCellValue("敏感信息", fmt.Sprintf("B%d", i+2), info.Value)
			f.SetCellValue("敏感信息", fmt.Sprintf("C%d", i+2), info.Source)
		}
	}

	// Sheet 6: Fuzz结果
	if len(result.FuzzResults) > 0 {
		f.NewSheet("Fuzz结果")
		f.SetCellValue("Fuzz结果", "A1", "类型")
		f.SetCellValue("Fuzz结果", "B1", "URL")
		f.SetCellValue("Fuzz结果", "C1", "状态码")
		for i, fz := range result.FuzzResults {
			f.SetCellValue("Fuzz结果", fmt.Sprintf("A%d", i+2), fz.Type)
			f.SetCellValue("Fuzz结果", fmt.Sprintf("B%d", i+2), fz.URL)
			f.SetCellValue("Fuzz结果", fmt.Sprintf("C%d", i+2), fz.Status)
		}
	}

	f.SetActiveSheet(0)

	buf, err := f.WriteToBuffer()
	if err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// ExportHTML 导出HTML格式
func ExportHTML(result *crawler.ScanResult) []byte {
	html := `<!DOCTYPE html>
<html lang="zh-CN">
<head>
<meta charset="UTF-8">
<meta name="viewport" content="width=device-width, initial-scale=1.0">
<title>扫描报告 - ` + result.URL + `</title>
<style>
*{margin:0;padding:0;box-sizing:border-box}
body{font-family:system-ui,-apple-system,sans-serif;background:#f5f5f5;color:#333}
.header{background:#1890ff;color:#fff;padding:20px 30px}
.header h1{font-size:20px;margin-bottom:5px}
.header p{font-size:13px;opacity:.8}
.container{max-width:1200px;margin:20px auto;padding:0 20px}
.card{background:#fff;border-radius:8px;box-shadow:0 1px 3px rgba(0,0,0,.1);margin-bottom:20px;overflow:hidden}
.card-header{background:#fafafa;padding:12px 20px;border-bottom:1px solid #e8e8e8;font-weight:600;font-size:15px}
.card-body{padding:20px}
table{width:100%;border-collapse:collapse}
th,td{padding:8px 12px;text-align:left;border-bottom:1px solid #e8e8e8;font-size:13px}
th{background:#fafafa;font-weight:600}
tr:hover{background:#f0f7ff}
.status-200{color:#52c41a}.status-3xx{color:#faad14}.status-4xx,.status-5xx{color:#f5222d}
.badge{display:inline-block;padding:2px 8px;border-radius:10px;font-size:12px;margin-right:5px}
.badge-info{background:#e6f7ff;color:#1890ff}.badge-warn{background:#fff7e6;color:#fa8c16}.badge-danger{background:#fff1f0;color:#f5222d}
.stats{display:flex;gap:20px;flex-wrap:wrap}
.stat-item{flex:1;min-width:150px;text-align:center;padding:20px;background:#f0f7ff;border-radius:8px}
.stat-item .num{font-size:28px;font-weight:700;color:#1890ff}
.stat-item .label{font-size:13px;color:#666;margin-top:5px}
</style>
</head>
<body>
<div class="header"><h1>扫描报告</h1><p>目标: ` + result.URL + ` | 耗时: ` + result.Stats.Duration + `</p></div>
<div class="container">
<div class="card"><div class="card-header">统计概览</div><div class="card-body"><div class="stats">
<div class="stat-item"><div class="num">` + fmt.Sprintf("%d", result.Stats.TotalJSFiles) + `</div><div class="label">JS文件</div></div>
<div class="stat-item"><div class="num">` + fmt.Sprintf("%d", result.Stats.TotalURLs) + `</div><div class="label">URL</div></div>
<div class="stat-item"><div class="num">` + fmt.Sprintf("%d", result.Stats.TotalSubdomains) + `</div><div class="label">子域名</div></div>
<div class="stat-item"><div class="num">` + fmt.Sprintf("%d", result.Stats.TotalInfos) + `</div><div class="label">敏感信息</div></div>
</div></div></div>`

	if len(result.JSFiles) > 0 {
		html += `<div class="card"><div class="card-header">JS文件 (` + fmt.Sprintf("%d", len(result.JSFiles)) + `)</div><div class="card-body"><table><thead><tr><th>URL</th><th>状态码</th><th>大小</th></tr></thead><tbody>`
		for _, js := range result.JSFiles {
			cls := "status-200"
			if js.Status >= 300 && js.Status < 400 { cls = "status-3xx" } else if js.Status >= 400 { cls = "status-4xx" }
			html += fmt.Sprintf(`<tr><td style="word-break:break-all">%s</td><td class="%s">%d</td><td>%d</td></tr>`, js.URL, cls, js.Status, js.Size)
		}
		html += `</tbody></table></div></div>`
	}

	if len(result.URLList) > 0 {
		html += `<div class="card"><div class="card-header">URL (` + fmt.Sprintf("%d", len(result.URLList)) + `)</div><div class="card-body"><table><thead><tr><th>URL</th><th>状态码</th><th>来源</th></tr></thead><tbody>`
		for _, u := range result.URLList {
			cls := "status-200"
			if u.Status >= 300 && u.Status < 400 { cls = "status-3xx" } else if u.Status >= 400 { cls = "status-4xx" }
			statusText := fmt.Sprintf("%d", u.Status)
			if u.Redirect != "" && u.Redirect != u.URL {
				statusText += fmt.Sprintf(" → %s", u.Redirect)
			}
			html += fmt.Sprintf(`<tr><td style="word-break:break-all">%s</td><td class="%s">%s</td><td style="word-break:break-all;font-size:11px;color:#999">%s</td></tr>`, u.URL, cls, statusText, u.Source)
		}
		html += `</tbody></table></div></div>`
	}

	if len(result.Subdomains) > 0 {
		html += `<div class="card"><div class="card-header">子域名 (` + fmt.Sprintf("%d", len(result.Subdomains)) + `)</div><div class="card-body"><table><thead><tr><th>子域名</th></tr></thead><tbody>`
		for _, s := range result.Subdomains {
			html += fmt.Sprintf(`<tr><td>%s</td></tr>`, s)
		}
		html += `</tbody></table></div></div>`
	}

	if len(result.Infos) > 0 {
		html += `<div class="card"><div class="card-header">敏感信息 (` + fmt.Sprintf("%d", len(result.Infos)) + `)</div><div class="card-body"><table><thead><tr><th>类型</th><th>值</th><th>来源</th></tr></thead><tbody>`
		for _, info := range result.Infos {
			cls := "badge-info"
			if info.Type == "other" || info.Type == "jwt" { cls = "badge-danger" } else if info.Type == "idcard" { cls = "badge-warn" }
			html += fmt.Sprintf(`<tr><td><span class="badge %s">%s</span></td><td style="word-break:break-all">%s</td><td style="word-break:break-all">%s</td></tr>`, cls, info.Type, info.Value, info.Source)
		}
		html += `</tbody></table></div></div>`
	}

	html += `</div></body></html>`
	return []byte(html)
}