package handler

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/skyzhao/aiops/internal/model"
	"gorm.io/gorm"
)

// ---------- 作业任务 ----------

func (a *API) listJobTasks(c *gin.Context) {
	q := a.DB.Order("id DESC").Limit(200)
	if kw := c.Query("keyword"); kw != "" {
		q = q.Where("name ILIKE ? OR command ILIKE ?", "%"+kw+"%", "%"+kw+"%")
	}
	if s := c.Query("status"); s != "" {
		q = q.Where("status = ?", s)
	}
	var rows []model.JobTask
	q.Find(&rows)
	c.JSON(200, rows)
}

func (a *API) createJobTask(c *gin.Context) {
	var t model.JobTask
	if err := c.BindJSON(&t); err != nil || t.Name == "" || t.Command == "" {
		c.JSON(400, gin.H{"error": "name/command required"})
		return
	}
	if t.Type == "" {
		t.Type = "script"
	}
	if t.Status == "" {
		t.Status = "enabled"
	}
	if t.TimeoutSec == 0 {
		t.TimeoutSec = 60
	}
	if uid, ok := c.Get("uid"); ok {
		t.Owner = uid.(uint)
	}
	if err := a.DB.Create(&t).Error; err != nil {
		c.JSON(500, gin.H{"error": err.Error()})
		return
	}
	c.JSON(201, t)
}

func (a *API) updateJobTask(c *gin.Context) {
	var t model.JobTask
	if err := a.DB.First(&t, c.Param("id")).Error; err != nil {
		c.JSON(404, gin.H{"error": "not found"})
		return
	}
	var patch map[string]interface{}
	if err := c.BindJSON(&patch); err != nil {
		c.JSON(400, gin.H{"error": err.Error()})
		return
	}
	a.DB.Model(&t).Updates(patch)
	c.JSON(200, t)
}

func (a *API) deleteJobTask(c *gin.Context) {
	a.DB.Where("task_id = ?", c.Param("id")).Delete(&model.JobRun{})
	a.DB.Delete(&model.JobTask{}, c.Param("id"))
	c.JSON(204, nil)
}

// runJobTask 触发一次执行（这里用 HTTP 调用目标 host 上的 agent endpoint 做演示）
// 真实生产应该 SSH 过去执行
func (a *API) runJobTask(c *gin.Context) {
	var t model.JobTask
	if err := a.DB.First(&t, c.Param("id")).Error; err != nil {
		c.JSON(404, gin.H{"error": "not found"})
		return
	}
	uname, _ := c.Get("username")
	now := time.Now()
	run := model.JobRun{
		TaskID: t.ID, Status: "running", StartedAt: now,
		TriggerBy: "manual:" + fmt.Sprint(uname),
	}
	a.DB.Create(&run)

	go func(task model.JobTask, r model.JobRun) {
		out, errStr := execJobTask(a.DB, &task, &r)
		end := time.Now()
		r.EndedAt = &end
		if errStr != "" {
			r.Status = "failed"
			r.Error = errStr
		} else {
			r.Status = "success"
		}
		r.Output = out
		a.DB.Save(&r)
		t.LastRunID = r.ID
		a.DB.Save(&t)
	}(t, run)

	c.JSON(202, run)
}

func (a *API) listJobRuns(c *gin.Context) {
	q := a.DB.Order("id DESC").Limit(200)
	if tid := c.Query("task_id"); tid != "" {
		q = q.Where("task_id = ?", tid)
	}
	if st := c.Query("status"); st != "" {
		q = q.Where("status = ?", st)
	}
	var rows []model.JobRun
	q.Find(&rows)
	c.JSON(200, rows)
}

// execJobTask 真实执行：解析 targets JSON 拿到 host_id，对每台发起 /monitoring/agent/exec
// 当前简化：仅当 targets 为空时演示用 echo 返回
func execJobTask(db *gorm.DB, t *model.JobTask, r *model.JobRun) (string, string) {
	type target struct {
		HostID uint   `json:"host_id"`
		IP     string `json:"ip"`
	}
	var targets []target
	_ = json.Unmarshal([]byte(t.Targets), &targets)
	if len(targets) == 0 {
		return "[demo] 任务 " + t.Name + " 无目标，仅记录执行", ""
	}
	var buf bytes.Buffer
	for _, tg := range targets {
		if tg.IP == "" {
			var srv model.Server
			if err := db.First(&srv, tg.HostID).Error; err != nil {
				fmt.Fprintf(&buf, "[host %d] lookup failed\n", tg.HostID)
				continue
			}
			tg.IP = srv.PrivateIP
		}
		// 演示用 HTTP POST（生产替换为 SSH 调 remote.Exec）
		req, _ := http.NewRequest("POST", "http://"+tg.IP+":9000/exec", bytes.NewBufferString(t.Command))
		req.Header.Set("Content-Type", "text/plain")
		client := &http.Client{Timeout: time.Duration(t.TimeoutSec) * time.Second}
		resp, err := client.Do(req)
		if err != nil {
			fmt.Fprintf(&buf, "[%s] error: %v\n", tg.IP, err)
			continue
		}
		body, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		fmt.Fprintf(&buf, "[%s] exit=%d out=%s\n", tg.IP, resp.StatusCode, string(body))
	}
	return buf.String(), ""
}