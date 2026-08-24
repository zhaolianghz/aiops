package handler

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/skyzhao/aiops/internal/model"
	"gorm.io/gorm"
)

// ---------- 简易 cron 调度 ----------

// fieldMatch 判断单个字段（num, *, num-num, */n, n,n）是否匹配给定 value
func fieldMatch(field string, value int, min, max int) bool {
	field = strings.TrimSpace(field)
	if field == "*" {
		return true
	}
	// 步进 */n
	if strings.HasPrefix(field, "*/") {
		step, _ := strconv.Atoi(strings.TrimPrefix(field, "*/"))
		if step <= 0 {
			return false
		}
		return (value-min)%step == 0
	}
	// 逗号列表
	for _, part := range strings.Split(field, ",") {
		// 区间 a-b
		if strings.Contains(part, "-") {
			ab := strings.SplitN(part, "-", 2)
			a, _ := strconv.Atoi(ab[0])
			b, _ := strconv.Atoi(ab[1])
			if value >= a && value <= b {
				return true
			}
		} else if v, err := strconv.Atoi(part); err == nil {
			if v == value {
				return true
			}
		}
	}
	return false
}

// matchCron 检查 expr（5 字段：分 时 日 月 周）是否匹配 t
func matchCron(expr string, t time.Time) bool {
	parts := strings.Fields(expr)
	if len(parts) != 5 {
		return false
	}
	if !fieldMatch(parts[0], t.Minute(), 0, 59) {
		return false
	}
	if !fieldMatch(parts[1], t.Hour(), 0, 23) {
		return false
	}
	if !fieldMatch(parts[2], t.Day(), 1, 31) {
		return false
	}
	if !fieldMatch(parts[3], int(t.Month()), 1, 12) {
		return false
	}
	// 周：0=Sunday，cron 周字段 0-6
	w := int(t.Weekday())
	if w == 0 {
		w = 7
	}
	if !fieldMatch(parts[4], w%7, 0, 6) {
		return false
	}
	return true
}

// StartJobScheduler 启动 cron 调度（main 调一次），每分钟扫一次 enabled + cron_expr 非空的任务
func StartJobScheduler(db *gorm.DB) {
	go func() {
		// 上次已匹配时间，避免每分钟重复触发同一分钟内已触发过的任务
		lastMin := ""
		t := time.NewTicker(30 * time.Second)
		defer t.Stop()
		for range t.C {
			now := time.Now()
			key := now.Format("2006-01-02 15:04")
			if key == lastMin {
				continue
			}
			lastMin = key
			var tasks []model.JobTask
			db.Where("status = ? AND cron_expr <> ''", "enabled").Find(&tasks)
			for _, task := range tasks {
				if matchCron(task.CronExpr, now) {
					fmt.Println("[cron] fire task", task.ID, task.Name)
					tt := task
					runCronJob(db, &tt)
				}
			}
		}
	}()
}

func runCronJob(db *gorm.DB, t *model.JobTask) {
	now := time.Now()
	run := model.JobRun{
		TaskID: t.ID, Status: "running", StartedAt: now, TriggerBy: "cron",
	}
	db.Create(&run)
	out, errStr := execJobTask(db, t, &run)
	end := time.Now()
	run.EndedAt = &end
	if errStr != "" {
		run.Status = "failed"
		run.Error = errStr
	} else {
		run.Status = "success"
	}
	run.Output = out
	db.Save(&run)
	t.LastRunID = run.ID
	db.Save(t)
}

// ---------- K8s Deployment / Pod 全局列表 ----------

func (a *API) listK8sDeploymentsAll(c *gin.Context) {
	var rows []model.K8sDeployment
	q := a.DB.Order("cluster_id, namespace, name")
	if ns := c.Query("ns"); ns != "" {
		q = q.Where("namespace = ?", ns)
	}
	if cid := c.Query("cluster_id"); cid != "" {
		q = q.Where("cluster_id = ?", cid)
	}
	if kw := c.Query("keyword"); kw != "" {
		q = q.Where("name ILIKE ?", "%"+kw+"%")
	}
	q.Limit(1000).Find(&rows)
	c.JSON(200, rows)
}

func (a *API) listK8sPodsAll(c *gin.Context) {
	var rows []model.K8sPod
	q := a.DB.Order("cluster_id, namespace, name")
	if ns := c.Query("ns"); ns != "" {
		q = q.Where("namespace = ?", ns)
	}
	if cid := c.Query("cluster_id"); cid != "" {
		q = q.Where("cluster_id = ?", cid)
	}
	if kw := c.Query("keyword"); kw != "" {
		q = q.Where("name ILIKE ?", "%"+kw+"%")
	}
	q.Limit(2000).Find(&rows)
	c.JSON(200, rows)
}

// ---------- 权限管理（RBAC） ----------

func (a *API) listUsersAdmin(c *gin.Context) {
	var users []model.User
	a.DB.Preload("Roles").Find(&users)
	c.JSON(200, users)
}

func (a *API) listRolesAdmin(c *gin.Context) {
	var roles []model.Role
	a.DB.Preload("Permissions").Find(&roles)
	c.JSON(200, roles)
}

func (a *API) createRole(c *gin.Context) {
	var r model.Role
	if err := c.BindJSON(&r); err != nil || r.Name == "" {
		c.JSON(400, gin.H{"error": "name required"})
		return
	}
	if err := a.DB.Create(&r).Error; err != nil {
		c.JSON(500, gin.H{"error": err.Error()})
		return
	}
	c.JSON(201, r)
}

func (a *API) deleteRole(c *gin.Context) {
	a.DB.Exec("DELETE FROM role_permissions WHERE role_id = ?", c.Param("id"))
	a.DB.Exec("DELETE FROM user_roles WHERE role_id = ?", c.Param("id"))
	a.DB.Delete(&model.Role{}, c.Param("id"))
	c.JSON(204, nil)
}

func (a *API) updateRolePerms(c *gin.Context) {
	var req struct {
		Perms []struct {
			Subject string `json:"subject"`
			Action  string `json:"action"`
			Scope   string `json:"scope"`
		} `json:"perms"`
	}
	if err := c.BindJSON(&req); err != nil {
		c.JSON(400, gin.H{"error": err.Error()})
		return
	}
	rid, _ := strconv.ParseUint(c.Param("id"), 10, 64)
	a.DB.Where("role_id = ?", rid).Delete(&model.Permission{})
	for _, p := range req.Perms {
		a.DB.Create(&model.Permission{
			Subject: p.Subject, Action: p.Action, Scope: p.Scope, RoleID: uint(rid),
		})
	}
	c.JSON(200, gin.H{"updated": len(req.Perms)})
}

func (a *API) updateUserRoles(c *gin.Context) {
	var req struct {
		RoleIDs []uint `json:"role_ids"`
	}
	if err := c.BindJSON(&req); err != nil {
		c.JSON(400, gin.H{"error": err.Error()})
		return
	}
	uid, _ := strconv.ParseUint(c.Param("id"), 10, 64)
	a.DB.Exec("DELETE FROM user_roles WHERE user_id = ?", uid)
	for _, rid := range req.RoleIDs {
		a.DB.Exec("INSERT INTO user_roles (user_id, role_id) VALUES (?, ?)", uid, rid)
	}
	c.JSON(200, gin.H{"updated": len(req.RoleIDs)})
}

var _ = bytes.NewReader
var _ = io.ReadAll
var _ = json.Marshal
var _ = http.Get
var _ = strings.TrimSpace