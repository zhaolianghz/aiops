package handler

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/skyzhao/aiops/internal/cryptox"
	"github.com/skyzhao/aiops/internal/model"
	"gorm.io/gorm"
)

// ---------- Zabbix 同步 ----------

// syncFromZabbix 调 Zabbix JSON-RPC host.get → 写 alert event + 维护 server 表占位
func syncFromZabbix(db *gorm.DB, s *model.MonitorSource) error {
	token, err := zabbixLogin(s)
	if err != nil {
		return fmt.Errorf("zabbix login: %w", err)
	}
	body := map[string]interface{}{
		"jsonrpc": "2.0",
		"method":  "host.get",
		"params": map[string]interface{}{
			"output": []string{"hostid", "host", "name", "status"},
		},
		"id":   1,
		"auth": token,
	}
	raw, err := zabbixRPC(s.Endpoint, body)
	if err != nil {
		return err
	}
	var resp struct {
		Result []struct {
			HostID string `json:"hostid"`
			Host   string `json:"host"`
			Name   string `json:"name"`
			Status string `json:"status"`
		} `json:"result"`
	}
	if err := json.Unmarshal(raw, &resp); err != nil {
		return err
	}
	now := time.Now()
	for _, h := range resp.Result {
		// 用 Zabbix host 表做映射（不污染原 Server 表）
		var exist model.Server
		if err := db.Where("instance_id = ? AND provider = ?", "zabbix:"+h.HostID, "zabbix").First(&exist).Error; err == nil {
			exist.Name = h.Name
			exist.Status = zbxStatusText(h.Status)
			exist.SyncedAt = now
			db.Save(&exist)
			continue
		}
		db.Create(&model.Server{
			InstanceID: "zabbix:" + h.HostID,
			Name:       h.Name,
			Provider:   "zabbix",
			Status:     zbxStatusText(h.Status),
			SyncedAt:   now,
		})
	}
	// 拉 trigger 写告警
	trigBody := map[string]interface{}{
		"jsonrpc": "2.0",
		"method":  "trigger.get",
		"params": map[string]interface{}{
			"output":        []string{"triggerid", "description", "priority", "lastchange", "value"},
			"filter":        map[string]interface{}{"value": 1},
			"selectHosts":   []string{"host"},
			"recent":        true,
			"sortfield":     "lastchange",
			"sortorder":     "DESC",
			"limit":         50,
		},
		"id":   2,
		"auth": token,
	}
	raw2, err := zabbixRPC(s.Endpoint, trigBody)
	if err == nil {
		var tr struct {
			Result []struct {
				TriggerID    string `json:"triggerid"`
				Description string `json:"description"`
				Priority    string `json:"priority"`
				LastChange  string `json:"lastchange"`
				Hosts       []struct {
					Host string `json:"host"`
				} `json:"hosts"`
			} `json:"result"`
		}
		if json.Unmarshal(raw2, &tr) == nil {
			for _, t := range tr.Result {
				hostName := ""
				if len(t.Hosts) > 0 {
					hostName = t.Hosts[0].Host
				}
				ts, _ := parseUnixTime(t.LastChange)
				db.Create(&model.AlertEvent{
					Source:   "zabbix",
					HostName: hostName,
					Level:    zbxLevelText(t.Priority),
					Title:    t.Description,
					Status:   "firing",
					FiredAt:  ts,
				})
			}
		}
	}
	return nil
}

func listZabbixHosts(s *model.MonitorSource) ([]gin.H, error) {
	token, err := zabbixLogin(s)
	if err != nil {
		return nil, err
	}
	body := map[string]interface{}{
		"jsonrpc": "2.0",
		"method":  "host.get",
		"params":  map[string]interface{}{"output": []string{"hostid", "host", "name", "status"}},
		"id":      1,
		"auth":    token,
	}
	raw, err := zabbixRPC(s.Endpoint, body)
	if err != nil {
		return nil, err
	}
	var resp struct {
		Result []struct {
			HostID string `json:"hostid"`
			Host   string `json:"host"`
			Name   string `json:"name"`
			Status string `json:"status"`
		} `json:"result"`
	}
	if err := json.Unmarshal(raw, &resp); err != nil {
		return nil, err
	}
	out := make([]gin.H, 0, len(resp.Result))
	for _, h := range resp.Result {
		out = append(out, gin.H{
			"id":     "zabbix:" + h.HostID,
			"name":   h.Name,
			"status": zbxStatusText(h.Status),
			"source": "zabbix",
		})
	}
	return out, nil
}

func zabbixLogin(s *model.MonitorSource) (string, error) {
	pass, err := cryptox.Decrypt(s.Password)
	if err != nil {
		pass = s.Password // 兼容未加密旧数据
	}
	body := map[string]interface{}{
		"jsonrpc": "2.0",
		"method":  "user.login",
		"params": map[string]interface{}{
			"username": s.Username,
			"password": pass,
		},
		"id": 0,
	}
	raw, err := zabbixRPC(s.Endpoint, body)
	if err != nil {
		return "", err
	}
	var resp struct {
		Result string `json:"result"`
		Error  struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.Unmarshal(raw, &resp); err != nil {
		return "", err
	}
	if resp.Result == "" {
		return "", fmt.Errorf("zabbix login failed: %s", resp.Error.Message)
	}
	return resp.Result, nil
}

func zabbixRPC(endpoint string, body interface{}) ([]byte, error) {
	buf, _ := json.Marshal(body)
	req, _ := http.NewRequest("POST", strings.TrimRight(endpoint, "/"), bytes.NewReader(buf))
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	return io.ReadAll(resp.Body)
}

func zbxStatusText(code string) string {
	if code == "0" {
		return "enabled"
	}
	return "disabled"
}

func zbxLevelText(p string) string {
	switch p {
	case "5":
		return "critical"
	case "4":
		return "error"
	case "3":
		return "warning"
	default:
		return "info"
	}
}

func parseUnixTime(s string) (time.Time, error) {
	var sec int64
	_, err := fmt.Sscanf(s, "%d", &sec)
	if err != nil {
		return time.Time{}, err
	}
	return time.Unix(sec, 0), nil
}

// ---------- Prometheus 同步 ----------

func syncFromPrometheus(db *gorm.DB, s *model.MonitorSource) error {
	targets, err := listPromTargets(s)
	if err != nil {
		return err
	}
	// 拉 up{} 作为可达性
	upResp, err := promInstant(s, "up")
	if err == nil {
		var r struct {
			Data struct {
				Result []struct {
					Metric map[string]string `json:"metric"`
					Value  []interface{}      `json:"value"`
				} `json:"result"`
			} `json:"data"`
		}
		if json.Unmarshal(upResp, &r) == nil {
			for _, item := range r.Data.Result {
				if len(item.Value) < 2 {
					continue
				}
				val, _ := item.Value[1].(string)
				if val == "1" {
					delete(item.Metric, "__name__")
					delete(item.Metric, "job")
					delete(item.Metric, "instance")
				}
			}
		}
	}
	_ = targets
	_ = db
	return nil
}

func listPromTargets(s *model.MonitorSource) ([]gin.H, error) {
	endpoint := strings.TrimRight(s.Endpoint, "/")
	req, _ := http.NewRequest("GET", endpoint+"/api/v1/targets?state=active", nil)
	if s.Username != "" {
		if dec, err := cryptox.Decrypt(s.Password); err == nil {
			req.SetBasicAuth(s.Username, dec)
		}
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	var r struct {
		Data struct {
			ActiveTargets []struct {
				DiscoveredLabels map[string]string `json:"discoveredLabels"`
				Labels           map[string]string `json:"labels"`
				Health           string            `json:"health"`
				LastScrape       string            `json:"lastScrape"`
				ScrapeURL        string            `json:"scrapeUrl"`
			} `json:"activeTargets"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &r); err != nil {
		return nil, err
	}
	out := make([]gin.H, 0, len(r.Data.ActiveTargets))
	for _, t := range r.Data.ActiveTargets {
		instance := t.Labels["instance"]
		if instance == "" {
			instance = t.DiscoveredLabels["__address__"]
		}
		out = append(out, gin.H{
			"instance":    instance,
			"job":         t.Labels["job"],
			"health":      t.Health,
			"last_scrape": t.LastScrape,
			"scrape_url":  t.ScrapeURL,
			"source":      "prometheus",
		})
	}
	return out, nil
}

func countPromTargets(s *model.MonitorSource) int {
	ts, err := listPromTargets(s)
	if err != nil {
		return 0
	}
	return len(ts)
}

func promInstant(s *model.MonitorSource, query string) ([]byte, error) {
	endpoint := strings.TrimRight(s.Endpoint, "/")
	url := fmt.Sprintf("%s/api/v1/query?query=%s", endpoint, query)
	req, _ := http.NewRequest("GET", url, nil)
	if s.Username != "" {
		if dec, err := cryptox.Decrypt(s.Password); err == nil {
			req.SetBasicAuth(s.Username, dec)
		}
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	return io.ReadAll(resp.Body)
}