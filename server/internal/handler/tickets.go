package handler

import (
	"time"

	"github.com/gin-gonic/gin"
	"github.com/skyzhao/aiops/internal/model"
)

// ---------- 资源申请 / 工单 / 审批 ----------

func (a *API) listTickets(c *gin.Context) {
	q := a.DB.Model(&model.Ticket{})
	if st := c.Query("status"); st != "" {
		q = q.Where("status = ?", st)
	}
	if tp := c.Query("type"); tp != "" {
		q = q.Where("type = ?", tp)
	}
	if kw := c.Query("keyword"); kw != "" {
		q = q.Where("title ILIKE ? OR applicant ILIKE ?", "%"+kw+"%", "%"+kw+"%")
	}
	var rows []model.Ticket
	q.Order("created_at DESC").Limit(500).Find(&rows)
	c.JSON(200, rows)
}

func (a *API) createTicket(c *gin.Context) {
	var t model.Ticket
	if err := c.BindJSON(&t); err != nil || t.Title == "" {
		c.JSON(400, gin.H{"error": "title required"})
		return
	}
	if t.Type == "" {
		t.Type = "resource"
	}
	if t.Status == "" {
		t.Status = "pending"
	}
	if uid, ok := c.Get("uid"); ok {
		t.ApplicantID = uid.(uint)
	}
	if u, ok := c.Get("username"); ok {
		t.Applicant = u.(string)
	}
	if err := a.DB.Create(&t).Error; err != nil {
		c.JSON(500, gin.H{"error": err.Error()})
		return
	}
	// 自动起一条审批记录（step=1）
	a.DB.Create(&model.Approval{
		TicketID: t.ID, Step: 1,
		ApproverID: t.ApproverID, Approver: t.Approver,
		Decision: "pending",
	})
	c.JSON(201, t)
}

func (a *API) getTicket(c *gin.Context) {
	var t model.Ticket
	if err := a.DB.First(&t, c.Param("id")).Error; err != nil {
		c.JSON(404, gin.H{"error": "not found"})
		return
	}
	var approvals []model.Approval
	a.DB.Where("ticket_id = ?", t.ID).Order("step ASC").Find(&approvals)
	c.JSON(200, gin.H{"ticket": t, "approvals": approvals})
}

func (a *API) deleteTicket(c *gin.Context) {
	a.DB.Where("ticket_id = ?", c.Param("id")).Delete(&model.Approval{})
	a.DB.Delete(&model.Ticket{}, c.Param("id"))
	c.JSON(204, nil)
}

// decideTicket 审批人决策
func (a *API) decideTicket(c *gin.Context) {
	var req struct {
		Decision string `json:"decision"` // approved / rejected
		Comment  string `json:"comment"`
	}
	if err := c.BindJSON(&req); err != nil || (req.Decision != "approved" && req.Decision != "rejected") {
		c.JSON(400, gin.H{"error": "decision must be approved/rejected"})
		return
	}
	var t model.Ticket
	if err := a.DB.First(&t, c.Param("id")).Error; err != nil {
		c.JSON(404, gin.H{"error": "not found"})
		return
	}
	uid, _ := c.Get("uid")
	uname, _ := c.Get("username")
	now := time.Now()
	// 找当前 pending 的 approval
	var ap model.Approval
	if err := a.DB.Where("ticket_id = ? AND decision = 'pending'", t.ID).Order("step ASC").First(&ap).Error; err != nil {
		c.JSON(400, gin.H{"error": "no pending approval"})
		return
	}
	ap.Decision = req.Decision
	ap.Comment = req.Comment
	ap.DecidedAt = &now
	ap.ApproverID = uid.(uint)
	ap.Approver = uname.(string)
	a.DB.Save(&ap)

	t.Status = req.Decision
	t.Comment = req.Comment
	t.ApproverID = uid.(uint)
	t.Approver = uname.(string)
	a.DB.Save(&t)

	// 写一条 insight 留痕
	a.DB.Create(&model.AIInsight{
		Type: "ticket", Scope: "global", Target: t.Title,
		Title: "工单 " + t.Title + " 已" + map[string]string{"approved": "批准", "rejected": "驳回"}[req.Decision],
		Severity: "info", Source: "workflow",
	})
	c.JSON(200, t)
}

func (a *API) listApprovals(c *gin.Context) {
	var rows []model.Approval
	q := a.DB.Order("id DESC").Limit(200)
	if tid := c.Query("ticket_id"); tid != "" {
		q = q.Where("ticket_id = ?", tid)
	}
	q.Find(&rows)
	c.JSON(200, rows)
}