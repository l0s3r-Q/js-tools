package crawler

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"

	_ "modernc.org/sqlite"
)

// Store SQLite持久化存储
type Store struct {
	db *sql.DB
	mu sync.RWMutex
}

// NewStore 创建存储实例
func NewStore(dataDir string) (*Store, error) {
	if err := os.MkdirAll(dataDir, 0755); err != nil {
		return nil, fmt.Errorf("create data dir: %w", err)
	}

	dbPath := filepath.Join(dataDir, "jstool.db")
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		return nil, fmt.Errorf("open db: %w", err)
	}

	// 性能优化
	db.SetMaxOpenConns(1) // SQLite单写
	db.Exec("PRAGMA journal_mode=WAL")
	db.Exec("PRAGMA synchronous=NORMAL")
	db.Exec("PRAGMA cache_size=10000")

	s := &Store{db: db}
	if err := s.migrate(); err != nil {
		return nil, fmt.Errorf("migrate: %w", err)
	}
	return s, nil
}

// migrate 创建表结构
func (s *Store) migrate() error {
	queries := []string{
		`CREATE TABLE IF NOT EXISTS tasks (
			id TEXT PRIMARY KEY,
			url TEXT NOT NULL,
			status TEXT DEFAULT 'pending',
			start_time TEXT,
			end_time TEXT,
			stats TEXT,
			created_at TEXT DEFAULT (datetime('now'))
		)`,
		`CREATE TABLE IF NOT EXISTS js_files (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			task_id TEXT NOT NULL,
			url TEXT NOT NULL,
			status INTEGER DEFAULT 0,
			size INTEGER DEFAULT 0,
			content TEXT DEFAULT '',
			FOREIGN KEY(task_id) REFERENCES tasks(id) ON DELETE CASCADE
		)`,
		`CREATE TABLE IF NOT EXISTS urls (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			task_id TEXT NOT NULL,
			url TEXT NOT NULL,
			status INTEGER DEFAULT 0,
			size INTEGER DEFAULT 0,
			title TEXT DEFAULT '',
			redirect TEXT DEFAULT '',
			source TEXT DEFAULT '',
			FOREIGN KEY(task_id) REFERENCES tasks(id) ON DELETE CASCADE
		)`,
		`CREATE TABLE IF NOT EXISTS subdomains (
			task_id TEXT NOT NULL,
			domain TEXT NOT NULL,
			PRIMARY KEY(task_id, domain),
			FOREIGN KEY(task_id) REFERENCES tasks(id) ON DELETE CASCADE
		)`,
		`CREATE TABLE IF NOT EXISTS infos (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			task_id TEXT NOT NULL,
			info_type TEXT NOT NULL,
			value TEXT NOT NULL,
			source TEXT DEFAULT '',
			match_text TEXT DEFAULT '',
			FOREIGN KEY(task_id) REFERENCES tasks(id) ON DELETE CASCADE
		)`,
		`CREATE TABLE IF NOT EXISTS fuzz_results (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			task_id TEXT NOT NULL,
			fuzz_type TEXT NOT NULL,
			url TEXT NOT NULL,
			status INTEGER DEFAULT 0,
			size INTEGER DEFAULT 0,
			FOREIGN KEY(task_id) REFERENCES tasks(id) ON DELETE CASCADE
		)`,
		`CREATE INDEX IF NOT EXISTS idx_js_task ON js_files(task_id)`,
		`CREATE INDEX IF NOT EXISTS idx_urls_task ON urls(task_id)`,
		`CREATE INDEX IF NOT EXISTS idx_infos_task ON infos(task_id)`,
		`CREATE INDEX IF NOT EXISTS idx_fuzz_task ON fuzz_results(task_id)`,
		`PRAGMA foreign_keys=ON`,
		`PRAGMA journal_mode=WAL`,
	}

	for _, q := range queries {
		if _, err := s.db.Exec(q); err != nil {
			return fmt.Errorf("exec %s: %w", q[:50], err)
		}
	}
	return nil
}

// SaveTask 保存/更新任务
func (s *Store) SaveTask(r *ScanResult) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	statsJSON, _ := json.Marshal(r.Stats)

	_, err = tx.Exec(`INSERT OR REPLACE INTO tasks (id, url, status, start_time, end_time, stats)
		VALUES (?, ?, ?, ?, ?, ?)`,
		r.TaskID, r.URL, r.Status, r.StartTime, r.EndTime, string(statsJSON))
	if err != nil {
		return err
	}

	// 清理旧数据
	tx.Exec("DELETE FROM js_files WHERE task_id=?", r.TaskID)
	tx.Exec("DELETE FROM urls WHERE task_id=?", r.TaskID)
	tx.Exec("DELETE FROM subdomains WHERE task_id=?", r.TaskID)
	tx.Exec("DELETE FROM infos WHERE task_id=?", r.TaskID)
	tx.Exec("DELETE FROM fuzz_results WHERE task_id=?", r.TaskID)

	// 插入JS文件
	for _, js := range r.JSFiles {
		content := js.Content
		if len(content) > 100000 {
			content = content[:100000] // 截断
		}
		tx.Exec("INSERT INTO js_files (task_id, url, status, size, content) VALUES (?,?,?,?,?)",
			r.TaskID, js.URL, js.Status, js.Size, content)
	}

	// 插入URL
	for _, u := range r.URLList {
		tx.Exec("INSERT INTO urls (task_id, url, status, size, title, redirect, source) VALUES (?,?,?,?,?,?,?)",
			r.TaskID, u.URL, u.Status, u.Size, u.Title, u.Redirect, u.Source)
	}

	// 插入子域名
	for _, d := range r.Subdomains {
		tx.Exec("INSERT OR IGNORE INTO subdomains (task_id, domain) VALUES (?,?)", r.TaskID, d)
	}

	// 插入敏感信息
	for _, info := range r.Infos {
		tx.Exec("INSERT INTO infos (task_id, info_type, value, source, match_text) VALUES (?,?,?,?,?)",
			r.TaskID, info.Type, info.Value, info.Source, info.Match)
	}

	// 插入Fuzz结果
	for _, f := range r.FuzzResults {
		tx.Exec("INSERT INTO fuzz_results (task_id, fuzz_type, url, status, size) VALUES (?,?,?,?,?)",
			r.TaskID, f.Type, f.URL, f.Status, f.Size)
	}

	return tx.Commit()
}

// LoadTask 加载单个任务
func (s *Store) LoadTask(taskID string) (*ScanResult, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	row := s.db.QueryRow("SELECT id, url, status, start_time, end_time, stats FROM tasks WHERE id=?", taskID)
	r := &ScanResult{}
	var statsJSON string
	if err := row.Scan(&r.TaskID, &r.URL, &r.Status, &r.StartTime, &r.EndTime, &statsJSON); err != nil {
		if err == sql.ErrNoRows {
			return nil, nil
		}
		return nil, err
	}
	json.Unmarshal([]byte(statsJSON), &r.Stats)

	// 加载子结果
	r.JSFiles = s.loadJSFiles(taskID)
	r.URLList = s.loadURLs(taskID)
	r.Subdomains = s.loadSubdomains(taskID)
	r.Infos = s.loadInfos(taskID)
	r.FuzzResults = s.loadFuzzResults(taskID)

	return r, nil
}

// ListTasks 列出所有任务(摘要)
func (s *Store) ListTasks() ([]*ScanResult, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	rows, err := s.db.Query("SELECT id, url, status, start_time, end_time, stats FROM tasks ORDER BY created_at DESC")
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var tasks []*ScanResult
	for rows.Next() {
		r := &ScanResult{}
		var statsJSON string
		if err := rows.Scan(&r.TaskID, &r.URL, &r.Status, &r.StartTime, &r.EndTime, &statsJSON); err != nil {
			continue
		}
		json.Unmarshal([]byte(statsJSON), &r.Stats)
		tasks = append(tasks, r)
	}
	return tasks, nil
}

// DeleteTask 删除任务
func (s *Store) DeleteTask(taskID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, err := s.db.Exec("DELETE FROM tasks WHERE id=?", taskID)
	return err
}

// Close 关闭数据库
func (s *Store) Close() error {
	return s.db.Close()
}

// 辅助加载函数
func (s *Store) loadJSFiles(taskID string) []JSFile {
	rows, _ := s.db.Query("SELECT url, status, size, content FROM js_files WHERE task_id=?", taskID)
	if rows == nil { return nil }
	defer rows.Close()
	var result []JSFile
	for rows.Next() {
		var j JSFile
		rows.Scan(&j.URL, &j.Status, &j.Size, &j.Content)
		result = append(result, j)
	}
	return result
}

func (s *Store) loadURLs(taskID string) []URLResult {
	rows, _ := s.db.Query("SELECT url, status, size, title, redirect, source FROM urls WHERE task_id=?", taskID)
	if rows == nil { return nil }
	defer rows.Close()
	var result []URLResult
	for rows.Next() {
		var u URLResult
		rows.Scan(&u.URL, &u.Status, &u.Size, &u.Title, &u.Redirect, &u.Source)
		result = append(result, u)
	}
	return result
}

func (s *Store) loadSubdomains(taskID string) []string {
	rows, _ := s.db.Query("SELECT domain FROM subdomains WHERE task_id=?", taskID)
	if rows == nil { return nil }
	defer rows.Close()
	var result []string
	for rows.Next() {
		var d string
		rows.Scan(&d)
		result = append(result, d)
	}
	return result
}

func (s *Store) loadInfos(taskID string) []InfoItem {
	rows, _ := s.db.Query("SELECT info_type, value, source, match_text FROM infos WHERE task_id=?", taskID)
	if rows == nil { return nil }
	defer rows.Close()
	var result []InfoItem
	for rows.Next() {
		var i InfoItem
		rows.Scan(&i.Type, &i.Value, &i.Source, &i.Match)
		result = append(result, i)
	}
	return result
}

func (s *Store) loadFuzzResults(taskID string) []FuzzResult {
	rows, _ := s.db.Query("SELECT fuzz_type, url, status, size FROM fuzz_results WHERE task_id=?", taskID)
	if rows == nil { return nil }
	defer rows.Close()
	var result []FuzzResult
	for rows.Next() {
		var f FuzzResult
		rows.Scan(&f.Type, &f.URL, &f.Status, &f.Size)
		result = append(result, f)
	}
	return result
}