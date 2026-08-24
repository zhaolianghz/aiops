package handler

import (
	"bytes"
	"encoding/base64"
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

// ---------- 日志数据源 ----------

func (a *API) listLogSources(c *gin.Context) {
	var ss []model.LogSource
	a.DB.Order("id DESC").Find(&ss)
	c.JSON(200, ss)
}

func (a *API) createLogSource(c *gin.Context) {
	var s model.LogSource
	if err := c.BindJSON(&s); err != nil || s.Type == "" || s.Endpoint == "" {
		c.JSON(400, gin.H{"error": "type/endpoint required"})
		return
	}
	if s.Type != "loki" && s.Type != "elasticsearch" {
		c.JSON(400, gin.H{"error": "type must be loki/elasticsearch"})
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
	c.JSON(201, s)
}

func (a *API) deleteLogSource(c *gin.Context) {
	id := c.Param("id")
	a.DB.Where("source_id = ?", id).Delete(&model.SavedQuery{})
	a.DB.Where("source_id = ?", id).Delete(&model.LogAlertRule{})
	a.DB.Delete(&model.LogSource{}, id)
	c.JSON(204, nil)
}

// ---------- Loki / ES 查询代理 ----------

// queryLoki 调 Loki HTTP API：/loki/api/v1/query_range
func queryLoki(s *model.LogSource, logQL, since string, limit int) (gin.H, error) {
	endpoint := strings.TrimRight(s.Endpoint, "/")
	dur, _ := time.ParseDuration(since)
	if dur == 0 {
		dur = time.Hour
	}
	end := time.Now()
	start := end.Add(-dur)

	u := fmt.Sprintf("%s/loki/api/v1/query_range?query=%s&start=%d&end=%d&limit=%d&direction=backward",
		endpoint, url.QueryEscape(logQL), start.UnixNano(), end.UnixNano(), limit)
	req, _ := http.NewRequest("GET", u, nil)
	if s.Username != "" {
		if dec, err := cryptox.Decrypt(s.Password); err == nil {
			req.SetBasicAuth(s.Username, dec)
		}
	}
	req.Header.Set("Accept", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	var out gin.H
	_ = json.Unmarshal(raw, &out)
	return out, nil
}

// queryES 调 Elasticsearch _search
func queryES(s *model.LogSource, index, query, since string, size int) (gin.H, error) {
	endpoint := strings.TrimRight(s.Endpoint, "/")
	dur, _ := time.ParseDuration(since)
	if dur == 0 {
		dur = time.Hour
	}
	from := time.Now().Add(-dur).UTC().Format(time.RFC3339)
	body := map[string]interface{}{
		"size": size,
		"sort": []map[string]interface{}{
			{"@timestamp": map[string]string{"order": "desc"}},
		},
		"query": map[string]interface{}{
			"bool": map[string]interface{}{
				"must": []map[string]interface{}{
					{"query_string": map[string]string{"query": query}},
					{"range": map[string]interface{}{"@timestamp": map[string]string{"gte": "now-" + since, "lte": "now"}}},
				},
			},
		},
	}
	buf, _ := json.Marshal(body)
	u := fmt.Sprintf("%s/%s/_search", endpoint, index)
	req, _ := http.NewRequest("POST", u, bytes.NewReader(buf))
	req.Header.Set("Content-Type", "application/json")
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
	raw, _ := io.ReadAll(resp.Body)
	var out gin.H
	_ = json.Unmarshal(raw, &out)
	if out == nil {
		out = gin.H{"raw": string(raw), "from": from}
	}
	return out, nil
}

// listLokiLabels 取 Loki label 列表（用于查询页补全）
func listLokiLabels(s *model.LogSource) ([]string, error) {
	endpoint := strings.TrimRight(s.Endpoint, "/")
	req, _ := http.NewRequest("GET", endpoint+"/loki/api/v1/labels", nil)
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
	var r struct {
		Data []string `json:"data"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&r)
	return r.Data, nil
}

// listESIndices 取 ES 索引列表
func listESIndices(s *model.LogSource) ([]string, error) {
	endpoint := strings.TrimRight(s.Endpoint, "/")
	req, _ := http.NewRequest("GET", endpoint+"/_cat/indices?format=json&h=index", nil)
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
	var arr []map[string]string
	_ = json.NewDecoder(resp.Body).Decode(&arr)
	out := make([]string, 0, len(arr))
	for _, m := range arr {
		out = append(out, m["index"])
	}
	return out, nil
}

// lokiQuery 调 Loki（前端传 source_id + query + range）
func (a *API) lokiQuery(c *gin.Context) {
	var req struct {
		SourceID uint   `json:"source_id" binding:"required"`
		Query    string `json:"query" binding:"required"`
		Range    string `json:"range"`
		Limit    int    `json:"limit"`
	}
	if err := c.BindJSON(&req); err != nil {
		c.JSON(400, gin.H{"error": err.Error()})
		return
	}
	if req.Limit <= 0 || req.Limit > 1000 {
		req.Limit = 200
	}
	var src model.LogSource
	if err := a.DB.First(&src, req.SourceID).Error; err != nil {
		c.JSON(404, gin.H{"error": "source not found"})
		return
	}
	if src.Type != "loki" {
		c.JSON(400, gin.H{"error": "source is not loki"})
		return
	}
	// 权限校验：当前用户是否有该 source 的 view 权限
	if !a.hasLogPerm(c, req.SourceID, "query") {
		c.JSON(403, gin.H{"error": "no log permission"})
		return
	}
	res, err := queryLoki(&src, req.Query, req.Range, req.Limit)
	if err != nil {
		c.JSON(502, gin.H{"error": err.Error()})
		return
	}
	c.JSON(200, res)
}

// esQuery 调 Elasticsearch
func (a *API) esQuery(c *gin.Context) {
	var req struct {
		SourceID uint   `json:"source_id" binding:"required"`
		Index    string `json:"index"`
		Query    string `json:"query" binding:"required"`
		Range    string `json:"range"`
		Size     int    `json:"size"`
	}
	if err := c.BindJSON(&req); err != nil {
		c.JSON(400, gin.H{"error": err.Error()})
		return
	}
	if req.Index == "" {
		req.Index = "_all"
	}
	if req.Size <= 0 || req.Size > 1000 {
		req.Size = 100
	}
	var src model.LogSource
	if err := a.DB.First(&src, req.SourceID).Error; err != nil {
		c.JSON(404, gin.H{"error": "source not found"})
		return
	}
	if src.Type != "elasticsearch" {
		c.JSON(400, gin.H{"error": "source is not elasticsearch"})
		return
	}
	if !a.hasLogPerm(c, req.SourceID, "query") {
		c.JSON(403, gin.H{"error": "no log permission"})
		return
	}
	res, err := queryES(&src, req.Index, req.Query, req.Range, req.Size)
	if err != nil {
		c.JSON(502, gin.H{"error": err.Error()})
		return
	}
	c.JSON(200, res)
}

// listLokiLabelsProxy 透传 Loki label 列表
func (a *API) listLokiLabelsProxy(c *gin.Context) {
	var src model.LogSource
	if err := a.DB.First(&src, c.Param("id")).Error; err != nil {
		c.JSON(404, gin.H{"error": "not found"})
		return
	}
	labels, err := listLokiLabels(&src)
	if err != nil {
		c.JSON(502, gin.H{"error": err.Error()})
		return
	}
	c.JSON(200, gin.H{"labels": labels})
}

// listESIndicesProxy 透传 ES 索引列表
func (a *API) listESIndicesProxy(c *gin.Context) {
	var src model.LogSource
	if err := a.DB.First(&src, c.Param("id")).Error; err != nil {
		c.JSON(404, gin.H{"error": "not found"})
		return
	}
	indices, err := listESIndices(&src)
	if err != nil {
		c.JSON(502, gin.H{"error": err.Error()})
		return
	}
	c.JSON(200, gin.H{"indices": indices})
}

// ---------- 日志库（保存的查询） ----------

func (a *API) listSavedQueries(c *gin.Context) {
	var qs []model.SavedQuery
	q := a.DB.Order("updated_at DESC")
	if t := c.Query("type"); t != "" {
		q = q.Where("source_type = ?", t)
	}
	if kw := c.Query("keyword"); kw != "" {
		q = q.Where("name ILIKE ? OR query ILIKE ?", "%"+kw+"%", "%"+kw+"%")
	}
	q.Limit(500).Find(&qs)
	c.JSON(200, qs)
}

func (a *API) createSavedQuery(c *gin.Context) {
	var q model.SavedQuery
	if err := c.BindJSON(&q); err != nil || q.Name == "" || q.Query == "" {
		c.JSON(400, gin.H{"error": "name/query required"})
		return
	}
	if q.SourceID == 0 {
		c.JSON(400, gin.H{"error": "source_id required"})
		return
	}
	var src model.LogSource
	if err := a.DB.First(&src, q.SourceID).Error; err != nil {
		c.JSON(400, gin.H{"error": "source_id invalid"})
		return
	}
	q.SourceType = src.Type
	if q.Range == "" {
		q.Range = "1h"
	}
	if uid, ok := c.Get("uid"); ok {
		q.Owner = uid.(uint)
	}
	if err := a.DB.Create(&q).Error; err != nil {
		c.JSON(500, gin.H{"error": err.Error()})
		return
	}
	c.JSON(201, q)
}

func (a *API) deleteSavedQuery(c *gin.Context) {
	a.DB.Delete(&model.SavedQuery{}, c.Param("id"))
	c.JSON(204, nil)
}

// ---------- 日志告警规则 ----------

func (a *API) listLogAlertRules(c *gin.Context) {
	var rs []model.LogAlertRule
	a.DB.Order("id DESC").Limit(500).Find(&rs)
	c.JSON(200, rs)
}

func (a *API) createLogAlertRule(c *gin.Context) {
	var r model.LogAlertRule
	if err := c.BindJSON(&r); err != nil || r.Name == "" || r.Query == "" {
		c.JSON(400, gin.H{"error": "name/query required"})
		return
	}
	if r.SourceID == 0 {
		c.JSON(400, gin.H{"error": "source_id required"})
		return
	}
	var src model.LogSource
	if err := a.DB.First(&src, r.SourceID).Error; err != nil {
		c.JSON(400, gin.H{"error": "source_id invalid"})
		return
	}
	r.SourceType = src.Type
	if r.Window == "" {
		r.Window = "5m"
	}
	if r.Level == "" {
		r.Level = "warning"
	}
	if uid, ok := c.Get("uid"); ok {
		r.Owner = uid.(uint)
	}
	if err := a.DB.Create(&r).Error; err != nil {
		c.JSON(500, gin.H{"error": err.Error()})
		return
	}
	c.JSON(201, r)
}

func (a *API) updateLogAlertRule(c *gin.Context) {
	var r model.LogAlertRule
	if err := a.DB.First(&r, c.Param("id")).Error; err != nil {
		c.JSON(404, gin.H{"error": "not found"})
		return
	}
	var patch map[string]interface{}
	if err := c.BindJSON(&patch); err != nil {
		c.JSON(400, gin.H{"error": err.Error()})
		return
	}
	a.DB.Model(&r).Updates(patch)
	c.JSON(200, r)
}

func (a *API) deleteLogAlertRule(c *gin.Context) {
	a.DB.Delete(&model.LogAlertRule{}, c.Param("id"))
	c.JSON(204, nil)
}

// evaluateLogAlert 单条规则评估（手动触发 / 定时调）
func (a *API) evaluateLogAlert(c *gin.Context) {
	var r model.LogAlertRule
	if err := a.DB.First(&r, c.Param("id")).Error; err != nil {
		c.JSON(404, gin.H{"error": "not found"})
		return
	}
	var src model.LogSource
	if err := a.DB.First(&src, r.SourceID).Error; err != nil {
		c.JSON(502, gin.H{"error": "source missing"})
		return
	}
	var count int
	switch src.Type {
	case "loki":
		out, err := queryLoki(&src, r.Query, r.Window, 500)
		if err != nil {
			c.JSON(502, gin.H{"error": err.Error()})
			return
		}
		count = countLokiResult(out)
	case "elasticsearch":
		out, err := queryES(&src, "_all", r.Query, r.Window, 500)
		if err != nil {
			c.JSON(502, gin.H{"error": err.Error()})
			return
		}
		count = countESResult(out)
	}
	fired := count >= r.Threshold
	if fired {
		now := time.Now()
		r.LastFire = &now
		a.DB.Save(&r)
		// 触发告警中心事件
		a.DB.Create(&model.AlertEvent{
			Source:   "log:" + src.Type,
			HostName: r.Name,
			Level:    r.Level,
			Metric:   "log_count",
			Title:    fmt.Sprintf("日志告警：%s（%d 条 / %s）", r.Name, count, r.Window),
			Value:    float64(count),
			Threshold: float64(r.Threshold),
			Status:   "firing",
			FiredAt:  now,
		})
	}
	c.JSON(200, gin.H{"matched": count, "threshold": r.Threshold, "fired": fired})
}

// countLokiResult 数 Loki data.result[].values[] 总条数
func countLokiResult(out gin.H) int {
	data, _ := out["data"].(map[string]interface{})
	res, _ := data["result"].([]interface{})
	n := 0
	for _, r := range res {
		m, _ := r.(map[string]interface{})
		vals, _ := m["values"].([]interface{})
		n += len(vals)
	}
	return n
}

// countESResult 数 ES hits.total.value
func countESResult(out gin.H) int {
	hits, _ := out["hits"].(map[string]interface{})
	total, _ := hits["total"].(map[string]interface{})
	switch v := total["value"].(type) {
	case float64:
		return int(v)
	case int:
		return v
	}
	return 0
}

// ---------- 日志权限 ----------

func (a *API) listLogPermissions(c *gin.Context) {
	var ps []model.LogPermission
	q := a.DB.Order("id DESC")
	if uid, _ := c.Get("uid"); uid != nil && c.Query("user_only") == "1" {
		q = q.Where("user_id = ?", uid)
	}
	if srcID := c.Query("source_id"); srcID != "" {
		q = q.Where("source_id = ?", srcID)
	}
	q.Limit(500).Find(&ps)
	c.JSON(200, ps)
}

func (a *API) createLogPermission(c *gin.Context) {
	var p model.LogPermission
	if err := c.BindJSON(&p); err != nil || p.Username == "" || p.SourceID == 0 {
		c.JSON(400, gin.H{"error": "username/source_id required"})
		return
	}
	if p.Action == "" {
		p.Action = "view"
	}
	// 反查 user_id
	var u model.User
	if err := a.DB.Where("username = ?", p.Username).First(&u).Error; err == nil {
		p.UserID = u.ID
	}
	if err := a.DB.Create(&p).Error; err != nil {
		c.JSON(500, gin.H{"error": err.Error()})
		return
	}
	c.JSON(201, p)
}

func (a *API) deleteLogPermission(c *gin.Context) {
	a.DB.Delete(&model.LogPermission{}, c.Param("id"))
	c.JSON(204, nil)
}

// hasLogPerm 判断当前用户是否对 source 有指定 action 权限
// admin 默认可访问所有 source；其他用户必须有显式 LogPermission 记录
func (a *API) hasLogPerm(c *gin.Context, sourceID uint, action string) bool {
	if v, _ := c.Get("is_admin"); v == true {
		return true
	}
	uid, _ := c.Get("uid")
	var n int64
	a.DB.Model(&model.LogPermission{}).Where("user_id = ? AND source_id = ? AND action = ?", uid, sourceID, action).Count(&n)
	if n > 0 {
		return true
	}
	// action=view 时，query 权限也覆盖
	if action == "view" {
		a.DB.Model(&model.LogPermission{}).Where("user_id = ? AND source_id = ? AND action = 'query'", uid, sourceID).Count(&n)
		return n > 0
	}
	return false
}

// ---------- 通用：客户端上传日志（可选，方便压测 / 自定义源） ----------

// ingestLog 直接把日志行写入 SavedQuery 旁的隐藏表（这里简化：复用 AlertEvent 但 source=log）
// 不做持久化，只作为 ingest endpoint 占位
func (a *API) ingestLog(c *gin.Context) {
	var payload struct {
		Source string `json:"source"`
		Lines  []struct {
			Ts    string `json:"ts"`
			Level string `json:"level"`
			Msg   string `json:"msg"`
		} `json:"lines"`
	}
	if err := c.BindJSON(&payload); err != nil {
		c.JSON(400, gin.H{"error": err.Error()})
		return
	}
	_ = base64.StdEncoding.EncodeToString([]byte(payload.Source))
	c.JSON(202, gin.H{"accepted": len(payload.Lines)})
}