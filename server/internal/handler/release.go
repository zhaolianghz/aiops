package handler

import (
	"fmt"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/skyzhao/aiops/internal/cryptox"
	"github.com/skyzhao/aiops/internal/model"
)

// ---------- 应用发布 ----------

func (a *API) listAppServices(c *gin.Context) {
	var ss []model.AppService
	q := a.DB.Order("id DESC").Limit(200)
	if kw := c.Query("keyword"); kw != "" {
		q = q.Where("name ILIKE ?", "%"+kw+"%")
	}
	q.Find(&ss)
	c.JSON(200, ss)
}

func (a *API) createAppService(c *gin.Context) {
	var s model.AppService
	if err := c.BindJSON(&s); err != nil || s.Name == "" {
		c.JSON(400, gin.H{"error": "name required"})
		return
	}
	if s.Replicas == 0 {
		s.Replicas = 1
	}
	if uid, ok := c.Get("uid"); ok {
		s.Owner = uid.(uint)
	}
	if err := a.DB.Create(&s).Error; err != nil {
		c.JSON(500, gin.H{"error": err.Error()})
		return
	}
	c.JSON(201, s)
}

func (a *API) deleteAppService(c *gin.Context) {
	a.DB.Delete(&model.AppService{}, c.Param("id"))
	c.JSON(204, nil)
}

func (a *API) listDeployments(c *gin.Context) {
	q := a.DB.Order("id DESC").Limit(200)
	if sid := c.Query("service_id"); sid != "" {
		q = q.Where("service_id = ?", sid)
	}
	if st := c.Query("status"); st != "" {
		q = q.Where("status = ?", st)
	}
	var rows []model.Deployment
	q.Find(&rows)
	c.JSON(200, rows)
}

func (a *API) createDeployment(c *gin.Context) {
	var d model.Deployment
	if err := c.BindJSON(&d); err != nil || d.ServiceID == 0 || d.Version == "" {
		c.JSON(400, gin.H{"error": "service_id/version required"})
		return
	}
	var svc model.AppService
	if err := a.DB.First(&svc, d.ServiceID).Error; err != nil {
		c.JSON(400, gin.H{"error": "service not found"})
		return
	}
	d.Service = svc.Name
	if d.Strategy == "" {
		d.Strategy = "rolling"
	}
	d.Status = "pending"
	if uid, ok := c.Get("uid"); ok {
		d.OperatorID = uid.(uint)
	}
	if u, ok := c.Get("username"); ok {
		d.Operator = u.(string)
	}
	if err := a.DB.Create(&d).Error; err != nil {
		c.JSON(500, gin.H{"error": err.Error()})
		return
	}
	// 异步跑发布（演示用：sleep 后成功/失败）
	go func(dep model.Deployment) {
		now := time.Now()
		dep.Status = "running"
		dep.Log = fmt.Sprintf("[%s] 启动发布 %s -> %s (策略 %s)\n", now.Format(time.RFC3339), dep.Service, dep.Version, dep.Strategy)
		a.DB.Save(&dep)
		time.Sleep(2 * time.Second)
		dep.Log += fmt.Sprintf("[%s] 拉取镜像 %s:%s 成功\n", time.Now().Format(time.RFC3339), svc.ImageRepo, dep.Version)
		a.DB.Save(&dep)
		time.Sleep(2 * time.Second)
		end := time.Now()
		dep.Status = "success"
		dep.EndedAt = &end
		dep.Log += fmt.Sprintf("[%s] 发布完成（replicas=%d, strategy=%s）\n", end.Format(time.RFC3339), svc.Replicas, dep.Strategy)
		a.DB.Save(&dep)
	}(d)

	c.JSON(202, d)
}

func (a *API) rollbackDeployment(c *gin.Context) {
	var d model.Deployment
	if err := a.DB.First(&d, c.Param("id")).Error; err != nil {
		c.JSON(404, gin.H{"error": "not found"})
		return
	}
	if d.Status == "rolledback" {
		c.JSON(400, gin.H{"error": "already rolled back"})
		return
	}
	d.Status = "rolledback"
	d.Log += fmt.Sprintf("\n[%s] 回滚触发", time.Now().Format(time.RFC3339))
	a.DB.Save(&d)
	c.JSON(200, d)
}

func (a *API) getDeployment(c *gin.Context) {
	var d model.Deployment
	if err := a.DB.First(&d, c.Param("id")).Error; err != nil {
		c.JSON(404, gin.H{"error": "not found"})
		return
	}
	c.JSON(200, d)
}

// 镜像仓库

func (a *API) listImageRegistries(c *gin.Context) {
	var rs []model.ImageRegistry
	a.DB.Order("id DESC").Find(&rs)
	c.JSON(200, rs)
}

func (a *API) createImageRegistry(c *gin.Context) {
	var r model.ImageRegistry
	if err := c.BindJSON(&r); err != nil || r.Name == "" || r.Endpoint == "" {
		c.JSON(400, gin.H{"error": "name/endpoint required"})
		return
	}
	if r.Type == "" {
		r.Type = "harbor"
	}
	if r.Password != "" {
		if enc, err := cryptox.Encrypt(r.Password); err == nil {
			r.Password = enc
		}
	}
	if err := a.DB.Create(&r).Error; err != nil {
		c.JSON(500, gin.H{"error": err.Error()})
		return
	}
	c.JSON(201, r)
}

func (a *API) deleteImageRegistry(c *gin.Context) {
	a.DB.Delete(&model.ImageRegistry{}, c.Param("id"))
	c.JSON(204, nil)
}