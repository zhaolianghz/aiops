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
}
