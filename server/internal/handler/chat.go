package handler

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/skyzhao/aiops/internal/chat"
	"github.com/skyzhao/aiops/internal/cryptox"
	"github.com/skyzhao/aiops/internal/model"
)

// ---------- 服务商 ----------

func (a *API) listProviders(c *gin.Context) {
	var ps []model.AIProvider
	a.DB.Order("is_default DESC, id ASC").Find(&ps)
	c.JSON(200, ps)
}

func (a *API) createProvider(c *gin.Context) {
	var p model.AIProvider
	if err := c.BindJSON(&p); err != nil || p.Name == "" || p.Type == "" {
		c.JSON(400, gin.H{"error": "name/type required"})
		return
	}
	valid := map[string]bool{"openai": true, "anthropic": true, "deepseek": true, "qwen": true, "ollama": true, "custom": true}
	if !valid[p.Type] {
		c.JSON(400, gin.H{"error": "type must be openai/anthropic/deepseek/qwen/ollama/custom"})
		return
	}
	if p.APIKey != "" {
		if enc, err := cryptox.Encrypt(p.APIKey); err == nil {
			p.APIKey = enc
		}
	}
	if p.IsDefault {
		a.DB.Model(&model.AIProvider{}).Where("is_default = ?", true).Update("is_default", false)
	}
	if err := a.DB.Create(&p).Error; err != nil {
		c.JSON(500, gin.H{"error": err.Error()})
		return
	}
	c.JSON(201, p)
}

func (a *API) updateProvider(c *gin.Context) {
	var p model.AIProvider
	if err := a.DB.First(&p, c.Param("id")).Error; err != nil {
		c.JSON(404, gin.H{"error": "not found"})
		return
	}
	var patch map[string]interface{}
	if err := c.BindJSON(&patch); err != nil {
		c.JSON(400, gin.H{"error": err.Error()})
		return
	}
	if s, ok := patch["api_key"].(string); ok && s != "" {
		if enc, err := cryptox.Encrypt(s); err == nil {
			patch["api_key"] = enc
		}
	}
	if def, ok := patch["is_default"].(bool); ok && def {
		a.DB.Model(&model.AIProvider{}).Where("id <> ? AND is_default = ?", p.ID, true).Update("is_default", false)
	}
	a.DB.Model(&p).Updates(patch)
	c.JSON(200, p)
}

func (a *API) deleteProvider(c *gin.Context) {
	a.DB.Delete(&model.AIProvider{}, c.Param("id"))
	c.JSON(204, nil)
}

// testProvider 用一条 hello 测连通
func (a *API) testProvider(c *gin.Context) {
	var p model.AIProvider
	if err := a.DB.First(&p, c.Param("id")).Error; err != nil {
		c.JSON(404, gin.H{"error": "not found"})
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	res, err := chat.Chat(ctx, &p, []chat.ChatMessage{
		{Role: "user", Content: "ping"},
	})
	if err != nil {
		a.DB.Model(&p).Update("last_error", err.Error())
		c.JSON(502, gin.H{"error": err.Error()})
		return
	}
	a.DB.Model(&p).Update("last_error", "")
	c.JSON(200, gin.H{"ok": true, "reply": res.Content, "model": res.Model, "tokens": res.Tokens})
}

// ---------- 智能体对话 ----------

func (a *API) listChatSessions(c *gin.Context) {
	uid, _ := c.Get("uid")
	var ss []model.ChatSession
	q := a.DB.Where("user_id = ?", uid).Order("updated_at DESC")
	if c.Query("archived") == "1" {
		q = q.Where("archived = ?", true)
	}
	q.Limit(100).Find(&ss)
	c.JSON(200, ss)
}

func (a *API) createChatSession(c *gin.Context) {
	var req struct {
		Title      string `json:"title"`
		ProviderID uint   `json:"provider_id"`
	}
	if err := c.BindJSON(&req); err != nil {
		c.JSON(400, gin.H{"error": err.Error()})
		return
	}
	uid, _ := c.Get("uid")
	uname, _ := c.Get("username")
	sess := model.ChatSession{
		UserID: uid.(uint), Title: req.Title,
	}
	if uid != nil {
		sess.UserID = uid.(uint)
	}
	_ = uname
	// 选服务商：指定 / 默认 / 第一个启用
	var prov model.AIProvider
	if req.ProviderID > 0 {
		if err := a.DB.First(&prov, req.ProviderID).Error; err != nil {
			c.JSON(400, gin.H{"error": "provider not found"})
			return
		}
	} else if err := a.DB.Where("is_default = ? AND enabled = ?", true, true).First(&prov).Error; err != nil {
		if err := a.DB.Where("enabled = ?", true).First(&prov).Error; err != nil {
			c.JSON(400, gin.H{"error": "no available provider"})
			return
		}
	}
	sess.ProviderID = prov.ID
	sess.ProviderType = prov.Type
	sess.Model = prov.Model
	if sess.Title == "" {
		sess.Title = "新会话 " + time.Now().Format("01-02 15:04")
	}
	if err := a.DB.Create(&sess).Error; err != nil {
		c.JSON(500, gin.H{"error": err.Error()})
		return
	}
	c.JSON(201, sess)
}

func (a *API) getChatSession(c *gin.Context) {
	uid, _ := c.Get("uid")
	var sess model.ChatSession
	if err := a.DB.Where("id = ? AND user_id = ?", c.Param("id"), uid).First(&sess).Error; err != nil {
		c.JSON(404, gin.H{"error": "not found"})
		return
	}
	var msgs []model.ChatMessage
	a.DB.Where("session_id = ?", sess.ID).Order("id ASC").Find(&msgs)
	c.JSON(200, gin.H{"session": sess, "messages": msgs})
}

func (a *API) renameChatSession(c *gin.Context) {
	var req struct{ Title string `json:"title"` }
	_ = c.BindJSON(&req)
	uid, _ := c.Get("uid")
	a.DB.Model(&model.ChatSession{}).Where("id = ? AND user_id = ?", c.Param("id"), uid).Update("title", req.Title)
	c.JSON(200, gin.H{"ok": true})
}

func (a *API) archiveChatSession(c *gin.Context) {
	uid, _ := c.Get("uid")
	a.DB.Model(&model.ChatSession{}).Where("id = ? AND user_id = ?", c.Param("id"), uid).Update("archived", true)
	c.JSON(204, nil)
}

func (a *API) deleteChatSession(c *gin.Context) {
	uid, _ := c.Get("uid")
	id := c.Param("id")
	a.DB.Where("session_id = ?", id).Delete(&model.ChatMessage{})
	a.DB.Where("id = ? AND user_id = ?", id, uid).Delete(&model.ChatSession{})
	c.JSON(204, nil)
}

// chatSend 提问（非流式）
func (a *API) chatSend(c *gin.Context) {
	var req struct {
		SessionID uint   `json:"session_id" binding:"required"`
		Content   string `json:"content" binding:"required"`
		ProviderID uint  `json:"provider_id"` // 可临时切换
	}
	if err := c.BindJSON(&req); err != nil {
		c.JSON(400, gin.H{"error": err.Error()})
		return
	}
	uid, _ := c.Get("uid")
	var sess model.ChatSession
	if err := a.DB.Where("id = ? AND user_id = ?", req.SessionID, uid).First(&sess).Error; err != nil {
		c.JSON(404, gin.H{"error": "session not found"})
		return
	}
	// 落用户消息
	a.DB.Create(&model.ChatMessage{SessionID: sess.ID, Role: "user", Content: req.Content, CreatedAt: time.Now()})

	// 拉历史组装消息
	var history []model.ChatMessage
	a.DB.Where("session_id = ?", sess.ID).Order("id ASC").Limit(40).Find(&history)
	llmMsgs := []chat.ChatMessage{{Role: "system", Content: chat.DefaultSystem}}
	for _, m := range history {
		llmMsgs = append(llmMsgs, chat.ChatMessage{Role: m.Role, Content: m.Content})
	}

	// 取服务商
	var prov model.AIProvider
	if req.ProviderID > 0 {
		a.DB.First(&prov, req.ProviderID)
	} else {
		a.DB.First(&prov, sess.ProviderID)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	res, err := chat.Chat(ctx, &prov, llmMsgs)
	if err != nil {
		a.DB.Create(&model.ChatMessage{SessionID: sess.ID, Role: "assistant", Content: "", Error: err.Error(), CreatedAt: time.Now()})
		c.JSON(502, gin.H{"error": err.Error()})
		return
	}
	// 落 assistant 消息
	a.DB.Create(&model.ChatMessage{SessionID: sess.ID, Role: "assistant", Content: res.Content, Tokens: res.Tokens, CreatedAt: time.Now()})
	a.DB.Model(&sess).Update("updated_at", time.Now())
	c.JSON(200, gin.H{"content": res.Content, "model": res.Model, "tokens": res.Tokens})
}

// chatSendStream 提问（流式 SSE）
func (a *API) chatSendStream(c *gin.Context) {
	var req struct {
		SessionID  uint   `json:"session_id" binding:"required"`
		Content    string `json:"content" binding:"required"`
		ProviderID uint   `json:"provider_id"`
	}
	if err := c.BindJSON(&req); err != nil {
		c.JSON(400, gin.H{"error": err.Error()})
		return
	}
	uid, _ := c.Get("uid")
	var sess model.ChatSession
	if err := a.DB.Where("id = ? AND user_id = ?", req.SessionID, uid).First(&sess).Error; err != nil {
		c.JSON(404, gin.H{"error": "session not found"})
		return
	}
	a.DB.Create(&model.ChatMessage{SessionID: sess.ID, Role: "user", Content: req.Content, CreatedAt: time.Now()})

	var history []model.ChatMessage
	a.DB.Where("session_id = ?", sess.ID).Order("id ASC").Limit(40).Find(&history)
	llmMsgs := []chat.ChatMessage{{Role: "system", Content: chat.DefaultSystem}}
	for _, m := range history {
		llmMsgs = append(llmMsgs, chat.ChatMessage{Role: m.Role, Content: m.Content})
	}

	var prov model.AIProvider
	if req.ProviderID > 0 {
		a.DB.First(&prov, req.ProviderID)
	} else {
		a.DB.First(&prov, sess.ProviderID)
	}

	c.Writer.Header().Set("Content-Type", "text/event-stream")
	c.Writer.Header().Set("Cache-Control", "no-cache")
	c.Writer.Header().Set("X-Accel-Buffering", "no")

	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()

	flusher, _ := c.Writer.(interface{ Flush() })

	writeEvent := func(event string, data string) {
		fmt.Fprintf(c.Writer, "event: %s\ndata: %s\n\n", event, strings.ReplaceAll(data, "\n", "\\n"))
		if flusher != nil {
			flusher.Flush()
		}
	}

	writeEvent("start", `{"ok":true}`)

	var full string
	res, err := chat.Stream(ctx, &prov, llmMsgs, func(chunk string) error {
		full += chunk
		writeEvent("chunk", chunk)
		return nil
	})

	if err != nil {
		writeEvent("error", err.Error())
		a.DB.Create(&model.ChatMessage{SessionID: sess.ID, Role: "assistant", Content: full, Error: err.Error(), CreatedAt: time.Now()})
		return
	}
	a.DB.Create(&model.ChatMessage{SessionID: sess.ID, Role: "assistant", Content: full, Tokens: res.Tokens, CreatedAt: time.Now()})
	a.DB.Model(&sess).Update("updated_at", time.Now())
	writeEvent("done", fmt.Sprintf(`{"model":"%s","tokens":%d}`, res.Model, res.Tokens))
}

// ---------- WorkOrder 维护服务商工单 ----------

func (a *API) listWorkOrders(c *gin.Context) {
	var ws []model.WorkOrder
	q := a.DB.Order("id DESC").Limit(200)
	if pid := c.Query("provider_id"); pid != "" {
		q = q.Where("provider_id = ?", pid)
	}
	if st := c.Query("status"); st != "" {
		q = q.Where("status = ?", st)
	}
	q.Find(&ws)
	c.JSON(200, ws)
}

func (a *API) createWorkOrder(c *gin.Context) {
	var w model.WorkOrder
	if err := c.BindJSON(&w); err != nil || w.ProviderID == 0 || w.Title == "" {
		c.JSON(400, gin.H{"error": "provider_id/title required"})
		return
	}
	w.Status = "pending"
	if err := a.DB.Create(&w).Error; err != nil {
		c.JSON(500, gin.H{"error": err.Error()})
		return
	}
	c.JSON(201, w)
}

func (a *API) updateWorkOrder(c *gin.Context) {
	var w model.WorkOrder
	if err := a.DB.First(&w, c.Param("id")).Error; err != nil {
		c.JSON(404, gin.H{"error": "not found"})
		return
	}
	var patch map[string]interface{}
	if err := c.BindJSON(&patch); err != nil {
		c.JSON(400, gin.H{"error": err.Error()})
		return
	}
	a.DB.Model(&w).Updates(patch)
	c.JSON(200, w)
}

func (a *API) deleteWorkOrder(c *gin.Context) {
	a.DB.Delete(&model.WorkOrder{}, c.Param("id"))
	c.JSON(204, nil)
}

var _ = json.Marshal