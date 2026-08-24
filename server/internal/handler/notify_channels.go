package handler

import (
	"github.com/gin-gonic/gin"
	"github.com/skyzhao/aiops/internal/cryptox"
	"github.com/skyzhao/aiops/internal/model"
	"github.com/skyzhao/aiops/internal/notify"
)

func (a *API) listNotifyChannels(c *gin.Context) {
	var rows []model.NotifyChannel
	a.DB.Order("id DESC").Find(&rows)
	c.JSON(200, rows)
}

func (a *API) createNotifyChannel(c *gin.Context) {
	var ch model.NotifyChannel
	if err := c.BindJSON(&ch); err != nil || ch.Name == "" || ch.Webhook == "" {
		c.JSON(400, gin.H{"error": "name/webhook required"})
		return
	}
	valid := map[string]bool{"dingtalk": true, "wecom": true, "feishu": true, "webhook": true}
	if !valid[ch.Type] {
		c.JSON(400, gin.H{"error": "type must be dingtalk/wecom/feishu/webhook"})
		return
	}
	if ch.Secret != "" {
		if enc, err := cryptox.Encrypt(ch.Secret); err == nil {
			ch.Secret = enc
		}
	}
	if err := a.DB.Create(&ch).Error; err != nil {
		c.JSON(500, gin.H{"error": err.Error()})
		return
	}
	c.JSON(201, ch)
}

func (a *API) updateNotifyChannel(c *gin.Context) {
	var ch model.NotifyChannel
	if err := a.DB.First(&ch, c.Param("id")).Error; err != nil {
		c.JSON(404, gin.H{"error": "not found"})
		return
	}
	var patch map[string]interface{}
	if err := c.BindJSON(&patch); err != nil {
		c.JSON(400, gin.H{"error": err.Error()})
		return
	}
	if s, ok := patch["secret"].(string); ok && s != "" {
		if enc, err := cryptox.Encrypt(s); err == nil {
			patch["secret"] = enc
		}
	}
	a.DB.Model(&ch).Updates(patch)
	c.JSON(200, ch)
}

func (a *API) deleteNotifyChannel(c *gin.Context) {
	a.DB.Delete(&model.NotifyChannel{}, c.Param("id"))
	c.JSON(204, nil)
}

// testNotifyChannel 测试发送
func (a *API) testNotifyChannel(c *gin.Context) {
	if err := notify.SendByChannelID(a.DB, parseID(c.Param("id"))); err != nil {
		a.DB.Model(&model.NotifyChannel{}).Where("id = ?", c.Param("id")).Update("last_error", err.Error())
		c.JSON(502, gin.H{"error": err.Error()})
		return
	}
	a.DB.Model(&model.NotifyChannel{}).Where("id = ?", c.Param("id")).Update("last_error", "")
	c.JSON(200, gin.H{"ok": true})
}

func parseID(s string) uint {
	var n uint
	for _, c := range s {
		if c < '0' || c > '9' {
			return 0
		}
		n = n*10 + uint(c-'0')
	}
	return n
}