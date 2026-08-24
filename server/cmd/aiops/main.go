package main

import (
	"log"
	"os"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"
	"github.com/skyzhao/aiops/internal/auth"
	"github.com/skyzhao/aiops/internal/cloud"
	"github.com/skyzhao/aiops/internal/config"
	"github.com/skyzhao/aiops/internal/handler"
	"github.com/skyzhao/aiops/internal/middleware"
	"github.com/skyzhao/aiops/internal/model"
	"github.com/skyzhao/aiops/internal/terminal"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

func main() {
	cfg := config.Load()

	db, err := gorm.Open(postgres.Open(cfg.DBDSN), &gorm.Config{})
	if err != nil {
		log.Fatal("connect db:", err)
	}
	if err := model.Migrate(db); err != nil {
		log.Fatal("migrate:", err)
	}
	seedAdmin(db)
	auth.NewDingTalkFromEnv() // 环境变量配置后启用钉钉扫码登录

	rdb := redis.NewClient(&redis.Options{Addr: cfg.RedisAddr})
	_ = rdb

	if os.Getenv("GIN_MODE") == "" {
		gin.SetMode(gin.ReleaseMode)
	}
	r := gin.Default()
	r.Use(middleware.CORS())

	api := &handler.API{DB: db, JWTSecret: cfg.JWTSecret}
	v1 := r.Group("/api/v1")
	api.Register(v1)

	// WebSocket 终端（JWT 从 ?token= 解析，便于浏览器连接）
	v1.GET("/terminal/server/:id", middleware.JWTAuthQuery(cfg.JWTSecret), terminal.ServerTermWS(db))
	v1.GET("/terminal/cluster/:cluster/ns/:ns/pod/:pod/container/:container",
		middleware.JWTAuthQuery(cfg.JWTSecret), terminal.ContainerTermWS(db))

	// 定时资产同步
	go func() {
		interval := 30 * time.Minute
		for {
			cloud.SyncAll(db)
			time.Sleep(interval)
		}
	}()

	// 作业任务 cron 调度
	handler.StartJobScheduler(db)

	log.Println("aiops listening on", cfg.Addr)
	r.Run(cfg.Addr)
}

func seedAdmin(db *gorm.DB) {
	var count int64
	db.Model(&model.User{}).Count(&count)
	if count > 0 {
		return
	}
	hash, _ := bcrypt.GenerateFromPassword([]byte("admin123"), bcrypt.DefaultCost)
	db.Create(&model.User{Username: "admin", Password: string(hash), IsAdmin: true, Email: "admin@aiops.local"})
	log.Println("seeded default admin: admin / admin123")

	// 演示用：seed 一批 Agent 主机和告警（仅当库空时）
	seedDemoMonitoring(db)
}

func seedDemoMonitoring(db *gorm.DB) {
	var n int64
	db.Model(&model.Server{}).Count(&n)
	if n > 0 {
		return
	}
	now := time.Now()
	demos := []model.Server{
		{Name: "c-monitor", Provider: "agent", Region: "港澳台地区(中国香港)", PrivateIP: "172.19.16.113", Status: "Running", AgentVersion: "v2.1.0", AgentInstalled: true, CPUUsage: 11.2, MemUsage: 12.8, DiskUsage: 12.9},
		{Name: "c-ops-jumperserver", Provider: "agent", Region: "港澳台地区(中国香港)", PrivateIP: "172.19.16.129", Status: "Running", AgentVersion: "v2.1.0", AgentInstalled: true, CPUUsage: 4.4, MemUsage: 71.7, DiskUsage: 0.0},
		{Name: "c-rocketmq-2", Provider: "agent", Region: "港澳台地区(中国香港)", PrivateIP: "172.19.16.104", Status: "Running", AgentVersion: "v2.1.0", AgentInstalled: true, CPUUsage: 3.6, MemUsage: 36.3, DiskUsage: 5.7},
		{Name: "c-rocketmq-3", Provider: "agent", Region: "港澳台地区(中国香港)", PrivateIP: "172.19.16.20", Status: "Running", AgentVersion: "v2.1.0", AgentInstalled: true, CPUUsage: 3.6, MemUsage: 35.5, DiskUsage: 0.0},
		{Name: "c-rocketmq-1", Provider: "agent", Region: "港澳台地区(中国香港)", PrivateIP: "172.19.16.64", Status: "Running", AgentVersion: "v2.1.0", AgentInstalled: true, CPUUsage: 3.4, MemUsage: 41.8, DiskUsage: 5.7},
		{Name: "c-rocketmq-4", Provider: "agent", Region: "港澳台地区(中国香港)", PrivateIP: "172.19.16.35", Status: "Running", AgentVersion: "v2.1.0", AgentInstalled: true, CPUUsage: 3.2, MemUsage: 30.4, DiskUsage: 5.7},
		{Name: "c-rocketmq-stocks-1", Provider: "agent", Region: "港澳台地区(中国香港)", PrivateIP: "172.19.16.60", Status: "Running", AgentVersion: "v2.1.0", AgentInstalled: true, CPUUsage: 3.2, MemUsage: 30.4, DiskUsage: 0.0},
		// 未安装（演示）
		{Name: "c-web-01", Provider: "self", Region: "华东1(杭州)", PrivateIP: "10.0.0.21", Status: "Stopped"},
		{Name: "c-web-02", Provider: "self", Region: "华东1(杭州)", PrivateIP: "10.0.0.22", Status: "Stopped"},
		{Name: "c-db-01", Provider: "self", Region: "华东1(杭州)", PrivateIP: "10.0.0.30", Status: "Stopped"},
		{Name: "c-cache-01", Provider: "self", Region: "华东1(杭州)", PrivateIP: "10.0.0.40", Status: "Stopped"},
	}
	for i := range demos {
		demos[i].SyncedAt = now
		hb := now.Add(-time.Duration(i*30) * time.Second)
		if demos[i].AgentInstalled {
			demos[i].LastHeartbeat = &hb
		}
	}
	db.Create(&demos)

	// 一条 firing 告警
	db.Create(&model.AlertEvent{
		Source: "agent", HostName: "c-ops-jumperserver",
		Level: "warning", Metric: "memory", Title: "Memory 使用率 71.7% 超阈值 70%",
		Value: 71.7, Threshold: 70, Status: "firing", FiredAt: now,
	})
	log.Println("seeded demo monitoring data:", len(demos), "hosts")
}
