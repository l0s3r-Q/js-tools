package main

import (
	"log"
	"os"

	"web-jstool/backend/api"
	"web-jstool/backend/config"
	"web-jstool/backend/crawler"
)

func main() {
	// 加载配置，不存在则自动生成
	cfg, err := config.LoadConfig("config.yaml")
	if err != nil {
		log.Printf("config.yaml not found, generating default config...")
		cfg = config.DefaultConfig()
		if saveErr := config.SaveConfig("config.yaml", cfg); saveErr != nil {
			log.Printf("Warning: failed to save config.yaml: %v", saveErr)
		} else {
			log.Println("Default config.yaml generated")
		}
	}

	// 确保数据目录存在
	if err := os.MkdirAll("data", 0755); err != nil {
		log.Fatalf("Failed to create data directory: %v", err)
	}

	// 初始化SQLite持久化存储
	store, err := crawler.NewStore("data")
	if err != nil {
		log.Fatalf("Failed to init store: %v", err)
	}
	defer store.Close()
	log.Println("SQLite storage initialized")

	// 创建爬虫引擎
	engine := crawler.NewEngine(cfg, store)

	// 启动API服务
	server := api.NewServer(cfg, engine, store)
	log.Println("Server starting on :8080")
	if err := server.Run(":8080"); err != nil {
		log.Fatalf("Server failed: %v", err)
	}
}