package handler

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/skyzhao/aiops/internal/cryptox"
	"github.com/skyzhao/aiops/internal/model"
)

// ---------- 数据模型辅助已在 model 包：MonitorSource ----------

// AgentMetric Agent 单次上报
type AgentMetric struct {
	Hostname  string  `json:"hostname" binding:"required"`
	IP        string  `json:"ip"`
	Version   string  `json:"version"`
	CPU       float64 `json:"cpu"`
	Memory    float64 `json:"memory"`
	Disk      float64 `json:"disk"`
	UptimeSec int64   `json:"uptime"`
}

// ---------- 监控大屏统计 ----------

func (a *API) monitorSummary(c *gin.Context) {
	var total, installed, online int64
	a.DB.Model(&model.Server{}).Count(&total)
	a.DB.Model(&model.Server{}).Where("agent_installed = ?", true).Count(&installed)

	// 在线 = 最近 90 秒有心跳
	cutoff := time.Now().Add(-90 * time.Second)
	a.DB.Model(&model.Server{}).Where("last_heartbeat IS NOT NULL AND last_heartbeat > ?", cutoff).Count(&online)

	// 平均 CPU / 内存（取最近 5 分钟内上报过的）
	var avg struct{ CPU, Mem float64 }
	row := a.DB.Raw(`
		SELECT
			COALESCE(AVG(cpu_usage), 0) AS cpu,
			COALESCE(AVG(mem_usage), 0) AS mem
		FROM servers
		WHERE agent_installed = true
		  AND last_heartbeat IS NOT NULL
		  AND last_heartbeat > ?
	`, time.Now().Add(-5*time.Minute)).Row()
	_ = row.Scan(&avg.CPU, &avg.Mem)

	// 告警统计
	var firingAlerts int64
	a.DB.Model(&model.AlertEvent{}).Where("status = ?", "firing").Count(&firingAlerts)

	// 数据源
	var sources int64
	a.DB.Model(model.MonitorSource{}).Where("enabled = ?", true).Count(&sources)

	c.JSON(200, gin.H{
		"total_hosts":     total,
		"online_hosts":    online,
		"offline_hosts":   installed - online,
		"uninstalled":     total - installed,
		"avg_cpu":         round1(avg.CPU),
		"avg_memory":      round1(avg.Mem),
		"firing_alerts":   firingAlerts,
		"enabled_sources": sources,
		"server_time":     time.Now().Unix(),
	})
}

// ---------- Agent 主机 ----------

// agentRegister Agent 首次注册（按 hostname upsert）
func (a *API) agentRegister(c *gin.Context) {
	var m AgentMetric
	if err := c.BindJSON(&m); err != nil {
		c.JSON(400, gin.H{"error": err.Error()})
		return
	}
	now := time.Now()
	srv := model.Server{
		Name:           m.Hostname,
		PrivateIP:      m.IP,
		Provider:       "agent",
		AgentVersion:   m.Version,
		AgentInstalled: true,
		LastHeartbeat:  &now,
		CPUUsage:       m.CPU,
		MemUsage:       m.Memory,
		DiskUsage:      m.Disk,
		Status:         "Running",
		SyncedAt:       now,
	}
	// 按 hostname 唯一
	var exist model.Server
	if err := a.DB.Where("name = ? AND provider = 'agent'", m.Hostname).First(&exist).Error; err == nil {
		exist.AgentVersion = m.Version
		exist.AgentInstalled = true
		exist.LastHeartbeat = &now
		exist.CPUUsage = m.CPU
		exist.MemUsage = m.Memory
		exist.DiskUsage = m.Disk
		exist.PrivateIP = m.IP
		exist.Status = "Running"
		a.DB.Save(&exist)
		c.JSON(200, gin.H{"server_id": exist.ID, "action": "updated"})
		return
	}
	// 默认未安装的实例也需要被标记为已安装：模糊匹配
	if err := a.DB.Where("name = ? AND provider <> 'agent'", m.Hostname).First(&exist).Error; err == nil {
		exist.AgentVersion = m.Version
		exist.AgentInstalled = true
		exist.LastHeartbeat = &now
		exist.CPUUsage = m.CPU
		exist.MemUsage = m.Memory
		exist.DiskUsage = m.Disk
		exist.PrivateIP = m.IP
		exist.Status = "Running"
		a.DB.Save(&exist)
		c.JSON(200, gin.H{"server_id": exist.ID, "action": "attached"})
		return
	}
	if err := a.DB.Create(&srv).Error; err != nil {
		c.JSON(500, gin.H{"error": err.Error()})
		return
	}
	c.JSON(201, gin.H{"server_id": srv.ID, "action": "created"})
}

// agentHeartbeat Agent 周期心跳（轻量，只更新指标）
func (a *API) agentHeartbeat(c *gin.Context) {
	var m AgentMetric
	if err := c.BindJSON(&m); err != nil {
		c.JSON(400, gin.H{"error": err.Error()})
		return
	}
	now := time.Now()
	res := a.DB.Model(&model.Server{}).
		Where("name = ? AND agent_installed = true", m.Hostname).
		Updates(map[string]interface{}{
			"agent_version":  m.Version,
			"last_heartbeat": now,
			"cpu_usage":      m.CPU,
			"mem_usage":      m.Memory,
			"disk_usage":     m.Disk,
			"private_ip":     m.IP,
			"status":         "Running",
		})
	if res.RowsAffected == 0 {
		// 心跳时未注册过 → 退化为注册
		a.agentRegister(c)
		return
	}
	// 落时序点（最近一台）
	var srv model.Server
	if err := a.DB.Where("name = ? AND agent_installed = true", m.Hostname).First(&srv).Error; err == nil {
		a.DB.Create(&model.MetricPoint{
			HostID: srv.ID, HostName: srv.Name,
			CPU: m.CPU, Memory: m.Memory, Disk: m.Disk,
			CreatedAt: now,
		})
	}
	c.JSON(200, gin.H{"ok": true})
}

// listAgents 列出 Agent 主机（监控大屏主表）
func (a *API) listAgents(c *gin.Context) {
	cutoff := time.Now().Add(-90 * time.Second)
	q := a.DB.Model(&model.Server{})
	if src := c.Query("source"); src == "agent" {
		q = q.Where("agent_installed = ?", true)
	}
	if status := c.Query("status"); status == "online" {
		q = q.Where("last_heartbeat IS NOT NULL AND last_heartbeat > ?", cutoff)
	} else if status == "offline" {
		q = q.Where("agent_installed = ? AND (last_heartbeat IS NULL OR last_heartbeat <= ?)", true, cutoff)
	} else if status == "uninstalled" {
		q = q.Where("agent_installed = ?", false)
	}
	if kw := c.Query("keyword"); kw != "" {
		q = q.Where("name ILIKE ? OR private_ip ILIKE ?", "%"+kw+"%", "%"+kw+"%")
	}
	var hosts []model.Server
	q.Order("agent_installed DESC, last_heartbeat DESC NULLS LAST, updated_at DESC").Limit(1000).Find(&hosts)
	// 标记离线（无心跳或超 90s）
	for i := range hosts {
		if !hosts[i].AgentInstalled {
			continue
		}
		if hosts[i].LastHeartbeat == nil || hosts[i].LastHeartbeat.Before(cutoff) {
			// JSON 输出里加 agent_online 字段（保持 status 不变避免影响业务）
			// 直接在结构体上加字段会污染 model；用 wrapper
		}
	}
	c.JSON(200, gin.H{"hosts": hosts, "online_threshold": cutoff.Unix()})
}

// agentMetrics 单台主机最近 N 分钟时序（用于详情页图表）
func (a *API) agentMetrics(c *gin.Context) {
	id := c.Param("id")
	// 简化：用 AlertEvent + CPU/内存字段做时序聚合；监控大屏 detail 阶段可接入 TSDB
	var host model.Server
	if err := a.DB.First(&host, id).Error; err != nil {
		c.JSON(404, gin.H{"error": "not found"})
		return
	}
	// 暂返回当前快照 + 最近告警作为 series
	var alerts []model.AlertEvent
	a.DB.Where("host_id = ?", host.ID).Order("fired_at DESC").Limit(50).Find(&alerts)
	c.JSON(200, gin.H{
		"host":   host,
		"alerts": alerts,
		"series": []gin.H{
			{"name": "CPU", "current": host.CPUUsage},
			{"name": "Memory", "current": host.MemUsage},
			{"name": "Disk", "current": host.DiskUsage},
		},
	})
}

// agentInstallScript 生成 Agent 安装脚本（一键安装）
func (a *API) agentInstallScript(c *gin.Context) {
	var req struct {
		HostIDs []uint `json:"host_ids"`
		OS      string `json:"os"` // linux / darwin / windows
	}
	_ = c.BindJSON(&req)
	serverURL := publicBaseURL(c)
	tokenBytes := make([]byte, 16)
	_, _ = rand.Read(tokenBytes)
	token := hex.EncodeToString(tokenBytes)

	os := strings.ToLower(req.OS)
	if os == "" {
		os = "linux"
	}
	registerCmd := fmt.Sprintf("curl -fsSL %s/install_agent.sh | sudo AIOPS_SERVER=%s AIOPS_TOKEN=%s OS=%s bash",
		serverURL, serverURL, token, os)

	var hosts []model.Server
	if len(req.HostIDs) > 0 {
		a.DB.Where("id IN ?", req.HostIDs).Find(&hosts)
	} else {
		a.DB.Where("agent_installed = ?", false).Limit(100).Find(&hosts)
	}
	c.JSON(200, gin.H{
		"command":      registerCmd,
		"install_url":  serverURL + "/install_agent.sh",
		"server_url":   serverURL,
		"token":        token,
		"matched_hosts": len(hosts),
		"script_hint":  "#!/bin/bash\nset -e\nAIOPS_SERVER=${AIOPS_SERVER:?}\nAIOPS_TOKEN=${AIOPS_TOKEN:?}\nOS=${OS:-linux}\ncurl -fsSL $AIOPS_SERVER/install_agent.sh | bash -s -- --server $AIOPS_SERVER --token $AIOPS_TOKEN --os $OS\n",
	})
}

// agentRefresh 强制刷新（重新探测所有已装 Agent）
func (a *API) agentRefresh(c *gin.Context) {
	cutoff := time.Now().Add(-5 * time.Minute)
	res := a.DB.Model(&model.Server{}).
		Where("agent_installed = ? AND (last_heartbeat IS NULL OR last_heartbeat < ?)", true, cutoff).
		Updates(map[string]interface{}{"status": "Offline"})
	c.JSON(200, gin.H{"marked_offline": res.RowsAffected})
}

// ---------- 数据源（Zabbix / Prometheus） ----------

func (a *API) listMonitorSources(c *gin.Context) {
	var ss []model.MonitorSource
	a.DB.Order("id DESC").Find(&ss)
	c.JSON(200, ss)
}

func (a *API) createMonitorSource(c *gin.Context) {
	var s model.MonitorSource
	if err := c.BindJSON(&s); err != nil || s.Type == "" || s.Endpoint == "" {
		c.JSON(400, gin.H{"error": "type/endpoint required"})
		return
	}
	if s.Type != "zabbix" && s.Type != "prometheus" {
		c.JSON(400, gin.H{"error": "type must be zabbix/prometheus"})
		return
	}
	if s.Password != "" {
		if enc, err := cryptox.Encrypt(s.Password); err == nil {
			s.Password = enc
		}
	}
	if err := a.DB.Create(&s).Error; err != nil {
		c.JSON(500, gin.H{"error": err.Error()})
		return
	}
	go a.syncMonitorSourceByID(s.ID)
	c.JSON(201, s)
}

func (a *API) deleteMonitorSource(c *gin.Context) {
	a.DB.Delete(model.MonitorSource{}, c.Param("id"))
	c.JSON(204, nil)
}

func (a *API) syncMonitorSource(c *gin.Context) {
	a.syncMonitorSourceByIDParam(c.Param("id"))
}

// syncMonitorSourceByID 根据 ID 触发同步
func (a *API) syncMonitorSourceByID(id uint) {
	var s model.MonitorSource
	if err := a.DB.First(&s, id).Error; err != nil {
		return
	}
	a.doSyncSource(&s)
}

// syncMonitorSourceByIDParam 同步（带 HTTP 响应）
func (a *API) syncMonitorSourceByIDParam(idStr string) {
	id, err := parseUint(idStr)
	if err != nil {
		return
	}
	var s model.MonitorSource
	if err := a.DB.First(&s, id).Error; err != nil {
		return
	}
	a.doSyncSource(&s)
}

func (a *API) doSyncSource(s *model.MonitorSource) {
	now := time.Now()
	defer func() {
		s.LastSync = &now
		a.DB.Save(s)
	}()
	switch s.Type {
	case "zabbix":
		if err := syncFromZabbix(a.DB, s); err != nil {
			s.LastError = err.Error()
		} else {
			s.LastError = ""
		}
	case "prometheus":
		if err := syncFromPrometheus(a.DB, s); err != nil {
			s.LastError = err.Error()
		} else {
			s.LastError = ""
		}
	}
}

// ---------- 资源监控 hosts ----------

// listMonitorHosts 合并 Agent + Zabbix + Prometheus 来源的主机
func (a *API) listMonitorHosts(c *gin.Context) {
	src := c.Query("source") // agent / zabbix / prometheus / 空=全部
	var (
		agentHosts   []model.Server
		external     []gin.H
		zabixCount   int
		promTargets  int
	)
	if src == "" || src == "agent" {
		a.DB.Where("agent_installed = ?", true).Order("name").Limit(500).Find(&agentHosts)
	}
	if src == "" || src == "zabbix" {
		var srcs []model.MonitorSource
		a.DB.Where("type = ? AND enabled = ?", "zabbix", true).Find(&srcs)
		for _, s := range srcs {
			hosts, _ := listZabbixHosts(&s)
			zabixCount += len(hosts)
			for _, h := range hosts {
				external = append(external, h)
			}
		}
	}
	if src == "" || src == "prometheus" {
		var srcs []model.MonitorSource
		a.DB.Where("type = ? AND enabled = ?", "prometheus", true).Find(&srcs)
		for _, s := range srcs {
			promTargets += countPromTargets(&s)
		}
	}
	c.JSON(200, gin.H{
		"agent":         agentHosts,
		"external":      external,
		"zabbix_count":  zabixCount,
		"prom_targets":  promTargets,
	})
}

// ---------- 告警 ----------

func (a *API) listAlerts(c *gin.Context) {
	q := a.DB.Model(&model.AlertEvent{})
	if status := c.Query("status"); status != "" {
		q = q.Where("status = ?", status)
	}
	if level := c.Query("level"); level != "" {
		q = q.Where("level = ?", level)
	}
	if src := c.Query("source"); src != "" {
		q = q.Where("source = ?", src)
	}
	if kw := c.Query("keyword"); kw != "" {
		q = q.Where("host_name ILIKE ? OR title ILIKE ?", "%"+kw+"%", "%"+kw+"%")
	}
	var alerts []model.AlertEvent
	q.Order("fired_at DESC").Limit(500).Find(&alerts)
	c.JSON(200, alerts)
}

func (a *API) ackAlert(c *gin.Context) {
	res := a.DB.Model(&model.AlertEvent{}).Where("id = ?", c.Param("id")).
		Update("status", "acknowledged")
	c.JSON(200, gin.H{"affected": res.RowsAffected})
}

func (a *API) resolveAlert(c *gin.Context) {
	now := time.Now()
	res := a.DB.Model(&model.AlertEvent{}).Where("id = ?", c.Param("id")).Updates(map[string]interface{}{
		"status":      "resolved",
		"resolved_at": now,
	})
	c.JSON(200, gin.H{"affected": res.RowsAffected})
}

// ingestAlert 接收外部告警 webhook（Zabbix / Prometheus Alertmanager / 自定义 Agent）
func (a *API) ingestAlert(c *gin.Context) {
	var payload struct {
		Source      string  `json:"source"`       // zabbix / prometheus / agent
		Host        string  `json:"host"`         // hostname
		HostID      uint    `json:"host_id"`
		Level       string  `json:"level"`        // info/warning/error/critical
		Metric      string  `json:"metric"`
		Title       string  `json:"title"`
		Description string  `json:"description"`
		Value       float64 `json:"value"`
		Threshold   float64 `json:"threshold"`
	}
	if err := c.BindJSON(&payload); err != nil {
		c.JSON(400, gin.H{"error": err.Error()})
		return
	}
	if payload.Source == "" {
		payload.Source = "external"
	}
	if payload.Level == "" {
		payload.Level = "warning"
	}
	if payload.Title == "" {
		payload.Title = fmt.Sprintf("%s on %s", payload.Metric, payload.Host)
	}
	if payload.HostID == 0 && payload.Host != "" {
		var srv model.Server
		if err := a.DB.Where("name = ?", payload.Host).First(&srv).Error; err == nil {
			payload.HostID = srv.ID
		}
	}
	ev := model.AlertEvent{
		Source:      payload.Source,
		HostID:      payload.HostID,
		HostName:    payload.Host,
		Level:       payload.Level,
		Metric:      payload.Metric,
		Title:       payload.Title,
		Description: payload.Description,
		Value:       payload.Value,
		Threshold:   payload.Threshold,
		Status:      "firing",
		FiredAt:     time.Now(),
	}
	if err := a.DB.Create(&ev).Error; err != nil {
		c.JSON(500, gin.H{"error": err.Error()})
		return
	}
	c.JSON(201, ev)
}

// ---------- 链路追踪 ----------

func (a *API) listTraces(c *gin.Context) {
	// 按 trace_id 分组返回最新 50 条
	type row struct {
		TraceID    string    `json:"trace_id"`
		Service    string    `json:"service"`
		SpanCount  int       `json:"span_count"`
		StartTime  time.Time `json:"start_time"`
		Duration   int64     `json:"duration_ms"`
		ErrorCount int       `json:"error_count"`
	}
	var rows []row
	a.DB.Raw(`
		SELECT trace_id,
		       MIN(service) AS service,
		       COUNT(*) AS span_count,
		       MIN(start_time) AS start_time,
		       MAX(duration) AS duration,
		       SUM(CASE WHEN status = 'error' THEN 1 ELSE 0 END) AS error_count
		FROM trace_spans
		GROUP BY trace_id
		ORDER BY start_time DESC
		LIMIT ?`, 50).Scan(&rows)
	c.JSON(200, rows)
}

func (a *API) getTrace(c *gin.Context) {
	var spans []model.TraceSpan
	a.DB.Where("trace_id = ?", c.Param("trace_id")).
		Order("start_time ASC").Find(&spans)
	c.JSON(200, spans)
}

// ingestTrace OTLP-like JSON：[{trace_id, span_id, parent_id, name, service, status, start_time, duration_ms, attrs}]
func (a *API) ingestTrace(c *gin.Context) {
	var raw json.RawMessage
	if err := c.BindJSON(&raw); err != nil {
		c.JSON(400, gin.H{"error": err.Error()})
		return
	}
	var batch []struct {
		TraceID    string                 `json:"trace_id"`
		SpanID     string                 `json:"span_id"`
		ParentID   string                 `json:"parent_id"`
		Name       string                 `json:"name"`
		Service    string                 `json:"service"`
		HostID     uint                   `json:"host_id"`
		Status     string                 `json:"status"`
		StartTime  time.Time              `json:"start_time"`
		DurationMs int64                  `json:"duration_ms"`
		Attrs      map[string]interface{} `json:"attrs"`
	}
	if err := json.Unmarshal(raw, &batch); err != nil {
		c.JSON(400, gin.H{"error": "expected JSON array"})
		return
	}
	spans := make([]model.TraceSpan, 0, len(batch))
	for _, b := range batch {
		attrs := ""
		if b.Attrs != nil {
			if v, err := json.Marshal(b.Attrs); err == nil {
				attrs = string(v)
			}
		}
		spans = append(spans, model.TraceSpan{
			TraceID: b.TraceID, SpanID: b.SpanID, ParentID: b.ParentID,
			Name: b.Name, Service: b.Service, HostID: b.HostID,
			Status: b.Status, StartTime: b.StartTime, Duration: b.DurationMs,
			Attrs: attrs,
		})
	}
	if err := a.DB.Create(&spans).Error; err != nil {
		c.JSON(500, gin.H{"error": err.Error()})
		return
	}
	c.JSON(201, gin.H{"accepted": len(spans)})
}

// promQuery Prometheus 代理（instant / range）
func (a *API) promQuery(c *gin.Context) {
	var req struct {
		SourceID uint   `json:"source_id" binding:"required"`
		Query    string `json:"query" binding:"required"`
		Start    int64  `json:"start"`
		End      int64  `json:"end"`
		Step     string `json:"step"`
	}
	if err := c.BindJSON(&req); err != nil {
		c.JSON(400, gin.H{"error": err.Error()})
		return
	}
	var src model.MonitorSource
	if err := a.DB.First(&src, req.SourceID).Error; err != nil {
		c.JSON(404, gin.H{"error": "source not found"})
		return
	}
	if src.Type != "prometheus" {
		c.JSON(400, gin.H{"error": "source is not prometheus"})
		return
	}
	endpoint := strings.TrimRight(src.Endpoint, "/")
	var promURL string
	if req.Start > 0 && req.End > 0 {
		promURL = fmt.Sprintf("%s/api/v1/query_range?query=%s&start=%d&end=%d&step=%s",
			endpoint, url.QueryEscape(req.Query), req.Start, req.End, url.QueryEscape(req.Step))
	} else {
		promURL = fmt.Sprintf("%s/api/v1/query?query=%s", endpoint, url.QueryEscape(req.Query))
	}
	httpReq, _ := http.NewRequest("GET", promURL, nil)
	if src.Username != "" {
		if dec, err := cryptox.Decrypt(src.Password); err == nil {
			httpReq.SetBasicAuth(src.Username, dec)
		}
	}
	resp, err := http.DefaultClient.Do(httpReq)
	if err != nil {
		c.JSON(502, gin.H{"error": err.Error()})
		return
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	var pretty interface{}
	_ = json.Unmarshal(body, &pretty)
	c.Data(200, "application/json", bytes.TrimSpace(body))
}

// ---------- 内部工具 ----------

func round1(f float64) float64 {
	return float64(int(f*10+0.5)) / 10
}

func parseUint(s string) (uint, error) {
	var n uint
	_, err := fmt.Sscanf(s, "%d", &n)
	return n, err
}

func publicBaseURL(c *gin.Context) string {
	scheme := "http"
	if c.Request.TLS != nil || c.GetHeader("X-Forwarded-Proto") == "https" {
		scheme = "https"
	}
	host := c.Request.Host
	if fwd := c.GetHeader("X-Forwarded-Host"); fwd != "" {
		host = fwd
	}
	return fmt.Sprintf("%s://%s", scheme, host)
}