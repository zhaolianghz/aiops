package config

import (
	"os"
	"time"
)

type Config struct {
	Addr        string
	DBDSN       string
	RedisAddr   string
	JWTSecret   string
	JWTExpire   time.Duration
	SyncCron    string // 资产同步周期，如 "*/30 * * * *"
}

func Load() *Config {
	return &Config{
		Addr:      getenv("AIOPS_ADDR", ":8080"),
		DBDSN:     getenv("AIOPS_DB_DSN", "host=localhost user=aiops password=aiops dbname=aiops port=5432 sslmode=disable TimeZone=Asia/Shanghai"),
		RedisAddr: getenv("AIOPS_REDIS_ADDR", "localhost:6379"),
		JWTSecret: getenv("AIOPS_JWT_SECRET", "change-me-in-production"),
		JWTExpire: 24 * time.Hour,
		SyncCron:  getenv("AIOPS_SYNC_CRON", "@every 30m"),
	}
}

func getenv(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}
