package handler

import (
	"github.com/gin-gonic/gin"
)

// assetSummary 资产汇总：服务器 / 数据库 / 集群计数 + 按 provider/region 分布 + 状态分布
func (a *API) assetSummary(c *gin.Context) {
	type countRow struct{ Total int64 }
	type groupRow struct {
		Key   string
		Count int64
	}

	// 基础计数
	var serverTotal, dbTotal, clusterTotal int64
	a.DB.Model(struct{}{}).Table("servers").Count(&serverTotal)
	a.DB.Model(struct{}{}).Table("db_instances").Count(&dbTotal)
	a.DB.Model(struct{}{}).Table("k8s_clusters").Count(&clusterTotal)

	// 按 provider 分布
	readGroup := func(table string) []groupRow {
		var rows []groupRow
		a.DB.Raw("SELECT provider AS key, COUNT(*) AS count FROM "+table+" GROUP BY provider").Scan(&rows)
		return rows
	}
	readStatus := func(table, statusCol string) []groupRow {
		var rows []groupRow
		a.DB.Raw("SELECT " + statusCol + " AS key, COUNT(*) AS count FROM " + table + " GROUP BY " + statusCol).Scan(&rows)
		return rows
	}
	readRegion := func(table string) []groupRow {
		var rows []groupRow
		a.DB.Raw("SELECT region AS key, COUNT(*) AS count FROM " + table + " WHERE region <> '' GROUP BY region ORDER BY count DESC LIMIT 20").Scan(&rows)
		return rows
	}

	// Agent 安装率
	var installed int64
	a.DB.Model(struct{}{}).Table("servers").Where("agent_installed = ?", true).Count(&installed)
	var agentRate float64
	if serverTotal > 0 {
		agentRate = float64(installed) / float64(serverTotal) * 100
	}

	// 监控数据源 / 日志数据源 计数
	var monSrc, logSrc int64
	a.DB.Model(struct{}{}).Table("monitor_sources").Where("enabled = ?", true).Count(&monSrc)
	a.DB.Model(struct{}{}).Table("log_sources").Where("enabled = ?", true).Count(&logSrc)

	// 待审批工单
	var pendingTicket int64
	a.DB.Model(struct{}{}).Table("tickets").Where("status = ?", "pending").Count(&pendingTicket)

	// firing 告警
	var firing int64
	a.DB.Model(struct{}{}).Table("alert_events").Where("status = ?", "firing").Count(&firing)

	c.JSON(200, gin.H{
		"server_total":   serverTotal,
		"db_total":       dbTotal,
		"cluster_total":  clusterTotal,
		"agent_installed": installed,
		"agent_rate":     agentRate,
		"monitor_sources": monSrc,
		"log_sources":    logSrc,
		"pending_tickets": pendingTicket,
		"firing_alerts":  firing,
		"server_by_provider": readGroup("servers"),
		"db_by_provider":     readGroup("db_instances"),
		"cluster_by_provider": readGroup("k8s_clusters"),
		"server_by_status":   readStatus("servers", "status"),
		"server_by_region":   readRegion("servers"),
	})
}

// dashboardSummary 顶层仪表盘汇总
func (a *API) dashboardSummary(c *gin.Context) {
	var (
		serverTotal, dbTotal, clusterTotal int64
		installed                          int64
		firing                             int64
		pendingTicket                      int64
		monSrc, logSrc                     int64
	)
	a.DB.Model(struct{}{}).Table("servers").Count(&serverTotal)
	a.DB.Model(struct{}{}).Table("db_instances").Count(&dbTotal)
	a.DB.Model(struct{}{}).Table("k8s_clusters").Count(&clusterTotal)
	a.DB.Model(struct{}{}).Table("servers").Where("agent_installed = ?", true).Count(&installed)
	a.DB.Model(struct{}{}).Table("alert_events").Where("status = ?", "firing").Count(&firing)
	a.DB.Model(struct{}{}).Table("tickets").Where("status = ?", "pending").Count(&pendingTicket)
	a.DB.Model(struct{}{}).Table("monitor_sources").Where("enabled = ?", true).Count(&monSrc)
	a.DB.Model(struct{}{}).Table("log_sources").Where("enabled = ?", true).Count(&logSrc)

	// 监控大屏同口径的平均 CPU/内存
	var avg struct{ CPU, Mem float64 }
	row := a.DB.Raw(`
		SELECT COALESCE(AVG(cpu_usage), 0) AS cpu,
		       COALESCE(AVG(mem_usage), 0) AS mem
		FROM servers
		WHERE agent_installed = true
		  AND last_heartbeat IS NOT NULL
		  AND last_heartbeat > now() - interval '5 minutes'
	`).Row()
	_ = row.Scan(&avg.CPU, &avg.Mem)

	// 最近 5 条告警
	type alertLite struct {
		ID       uint   `json:"id"`
		Title    string `json:"title"`
		Level    string `json:"level"`
		HostName string `json:"host_name"`
		FiredAt  string `json:"fired_at"`
	}
	var alerts []alertLite
	a.DB.Raw(`SELECT id, title, level, host_name, fired_at::text FROM alert_events ORDER BY fired_at DESC LIMIT 5`).Scan(&alerts)

	// 最近 5 条工单
	type ticketLite struct {
		ID        uint   `json:"id"`
		Title     string `json:"title"`
		Status    string `json:"status"`
		Applicant string `json:"applicant"`
		CreatedAt string `json:"created_at"`
	}
	var tickets []ticketLite
	a.DB.Raw(`SELECT id, title, status, applicant, created_at::text FROM tickets ORDER BY created_at DESC LIMIT 5`).Scan(&tickets)

	c.JSON(200, gin.H{
		"server_total":    serverTotal,
		"db_total":        dbTotal,
		"cluster_total":   clusterTotal,
		"agent_installed": installed,
		"firing_alerts":   firing,
		"pending_tickets": pendingTicket,
		"monitor_sources": monSrc,
		"log_sources":     logSrc,
		"avg_cpu":         round1(avg.CPU),
		"avg_memory":      round1(avg.Mem),
		"recent_alerts":   alerts,
		"recent_tickets":  tickets,
	})
}