package handler

import (
	"math"
	"sort"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/skyzhao/aiops/internal/model"
)

// ---------- AIOps 智能 ----------

// listInsights 列出智能洞察
func (a *API) listInsights(c *gin.Context) {
	q := a.DB.Model(&model.AIInsight{})
	if t := c.Query("type"); t != "" {
		q = q.Where("type = ?", t)
	}
	if sev := c.Query("severity"); sev != "" {
		q = q.Where("severity = ?", sev)
	}
	var rows []model.AIInsight
	q.Order("created_at DESC").Limit(200).Find(&rows)
	c.JSON(200, rows)
}

// createInsight 手动写入洞察（也用于内部模块 push）
func (a *API) createInsight(c *gin.Context) {
	var i model.AIInsight
	if err := c.BindJSON(&i); err != nil || i.Title == "" {
		c.JSON(400, gin.H{"error": "title required"})
		return
	}
	if i.Type == "" {
		i.Type = "anomaly"
	}
	if i.Severity == "" {
		i.Severity = "info"
	}
	if err := a.DB.Create(&i).Error; err != nil {
		c.JSON(500, gin.H{"error": err.Error()})
		return
	}
	c.JSON(201, i)
}

// deleteInsight 删除洞察
func (a *API) deleteInsight(c *gin.Context) {
	a.DB.Delete(&model.AIInsight{}, c.Param("id"))
	c.JSON(204, nil)
}

// runAnomalyDetect 触发异常检测：基于最近心跳 + 阈值偏离
func (a *API) runAnomalyDetect(c *gin.Context) {
	var hosts []model.Server
	a.DB.Where("agent_installed = ? AND last_heartbeat IS NOT NULL", true).Find(&hosts)

	now := time.Now()
	created := 0
	for _, h := range hosts {
		for _, m := range []struct {
			Metric string
			Value  float64
			Base   float64
		}{
			{"cpu", h.CPUUsage, 25},
			{"mem", h.MemUsage, 45},
			{"disk", h.DiskUsage, 60},
		} {
			if m.Value <= m.Base*2 {
				continue
			}
			delta := (m.Value - m.Base) / m.Base * 100
			kind := "spike"
			sev := "warning"
			if delta > 200 {
				sev = "error"
			}
			ev := model.AnomalyEvent{
				HostID: h.ID, HostName: h.Name, Metric: m.Metric,
				Baseline: m.Base, Value: m.Value, Delta: delta,
				Kind: kind, Severity: sev,
				Detail: "auto-detect from heartbeat snapshot",
			}
			a.DB.Create(&ev)
			a.DB.Create(&model.AIInsight{
				Type: "anomaly", Scope: "host", Target: h.Name,
				Title:       h.Name + " " + m.Metric + " 异常突增",
				Summary:     "当前 " + ftoa(m.Value) + "%, 基线 " + ftoa(m.Base) + "%, 偏离 " + ftoa(delta) + "%",
				Severity:    sev,
				Confidence:  math.Min(0.5+delta/500, 0.95),
				Source:      "agent",
				CreatedAt:   now,
			})
			created++
		}
	}
	c.JSON(200, gin.H{"created": created, "scanned": len(hosts)})
}

// listAnomalies 列出异常事件
func (a *API) listAnomalies(c *gin.Context) {
	q := a.DB.Model(&model.AnomalyEvent{})
	if metric := c.Query("metric"); metric != "" {
		q = q.Where("metric = ?", metric)
	}
	if sev := c.Query("severity"); sev != "" {
		q = q.Where("severity = ?", sev)
	}
	var rows []model.AnomalyEvent
	q.Order("created_at DESC").Limit(200).Find(&rows)
	c.JSON(200, rows)
}

// runCorrelation 告警收敛：按 host+metric 把 firing 告警聚合成 cluster
func (a *API) runCorrelation(c *gin.Context) {
	var alerts []model.AlertEvent
	a.DB.Where("status = ?", "firing").Order("fired_at DESC").Limit(500).Find(&alerts)

	type key struct{ Host, Metric string }
	groups := map[key][]model.AlertEvent{}
	order := []key{}
	for _, al := range alerts {
		k := key{Host: al.HostName, Metric: al.Metric}
		if _, ok := groups[k]; !ok {
			order = append(order, k)
		}
		groups[k] = append(groups[k], al)
	}

	now := time.Now()
	created := 0
	for _, k := range order {
		arr := groups[k]
		if len(arr) < 2 {
			continue // 单条不收敛
		}
		pattern := k.Host + " / " + k.Metric
		// 找现有 cluster
		var cluster model.AlertCluster
		if err := a.DB.Where("pattern = ? AND status = ?", pattern, "open").First(&cluster).Error; err == nil {
			cluster.Count = len(arr)
			cluster.LastSeen = now
			a.DB.Save(&cluster)
			continue
		}
		// 新建
		ids := []uint{}
		severity := "warning"
		first := now
		for _, al := range arr {
			ids = append(ids, al.ID)
			if al.Level == "critical" {
				severity = "critical"
			} else if severity != "critical" && al.Level == "error" {
				severity = "error"
			}
			if al.FiredAt.Before(first) {
				first = al.FiredAt
			}
		}
		idsJSON := "[" + joinUints(ids) + "]"
		cluster = model.AlertCluster{
			Title: pattern + " 收敛告警（" + itoa(len(arr)) + " 条）",
			Pattern: pattern, AlertIDs: idsJSON, Count: len(arr),
			Severity: severity, FirstSeen: first, LastSeen: now, Status: "open",
		}
		a.DB.Create(&cluster)
		a.DB.Create(&model.AIInsight{
			Type: "correlation", Scope: "global", Target: pattern,
			Title:       cluster.Title,
			Summary:     "已把 " + itoa(len(arr)) + " 条同类告警收敛为 1 个 cluster",
			Severity:    severity, Confidence: 0.9, Source: "aiops",
		})
		created++
	}
	c.JSON(200, gin.H{"clusters_created": created, "scanned_alerts": len(alerts)})
}

// listAlertClusters 列出告警 cluster
func (a *API) listAlertClusters(c *gin.Context) {
	var rows []model.AlertCluster
	q := a.DB.Order("last_seen DESC").Limit(200)
	if s := c.Query("status"); s != "" {
		q = q.Where("status = ?", s)
	}
	q.Find(&rows)
	c.JSON(200, rows)
}

// listAllClustersForAIOps 一并返回 anomalies + clusters + insights 总览
func (a *API) aiopsSummary(c *gin.Context) {
	var (
		insights  []model.AIInsight
		anomalies []model.AnomalyEvent
		clusters  []model.AlertCluster
	)
	a.DB.Order("created_at DESC").Limit(20).Find(&insights)
	a.DB.Order("created_at DESC").Limit(20).Find(&anomalies)
	a.DB.Order("last_seen DESC").Limit(20).Find(&clusters)
	c.JSON(200, gin.H{
		"insights":  insights,
		"anomalies": anomalies,
		"clusters":  clusters,
	})
}

// ---------- 工具函数 ----------

func ftoa(f float64) string {
	return itoa(int(math.Round(f)))
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	buf := make([]byte, 0, 8)
	for n > 0 {
		buf = append([]byte{byte('0' + n%10)}, buf...)
		n /= 10
	}
	if neg {
		buf = append([]byte{'-'}, buf...)
	}
	return string(buf)
}

func joinUints(ids []uint) string {
	if len(ids) == 0 {
		return ""
	}
	parts := make([]string, len(ids))
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	for i, v := range ids {
		parts[i] = itoa(int(v))
	}
	out := parts[0]
	for i := 1; i < len(parts); i++ {
		out += "," + parts[i]
	}
	return out
}