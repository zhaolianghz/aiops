package handler

import (
	"time"

	"github.com/gin-gonic/gin"
	"github.com/skyzhao/aiops/internal/model"
)

// metricSeries 单台主机的时序数据
func (a *API) metricSeries(c *gin.Context) {
	id := c.Param("id")
	// 默认最近 1 小时，最大 24 小时
	dur := time.Hour
	if h := c.Query("hours"); h != "" {
		if d, err := time.ParseDuration(h + "h"); err == nil && d > 0 && d <= 168*time.Hour {
			dur = d
		}
	}
	cutoff := time.Now().Add(-dur)

	var host model.Server
	if err := a.DB.First(&host, id).Error; err != nil {
		c.JSON(404, gin.H{"error": "not found"})
		return
	}

	type point struct {
		TS     time.Time `json:"ts"`
		CPU    float64   `json:"cpu"`
		Memory float64   `json:"memory"`
		Disk   float64   `json:"disk"`
	}
	var rows []point
	a.DB.Raw(`
		SELECT created_at AS ts, cpu, memory, disk
		FROM metric_points
		WHERE host_id = ? AND created_at > ?
		ORDER BY created_at ASC
	`, id, cutoff).Scan(&rows)

	c.JSON(200, gin.H{
		"host":   host,
		"series": rows,
		"from":   cutoff,
		"to":     time.Now(),
	})
}