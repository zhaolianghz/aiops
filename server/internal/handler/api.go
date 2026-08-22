package handler

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/skyzhao/aiops/internal/auth"
	"github.com/skyzhao/aiops/internal/cicd"
	"github.com/skyzhao/aiops/internal/cloud"
	"github.com/skyzhao/aiops/internal/cryptox"
	"github.com/skyzhao/aiops/internal/kube"
	"github.com/skyzhao/aiops/internal/middleware"
	"github.com/skyzhao/aiops/internal/model"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
)

type API struct {
	DB        *gorm.DB
	JWTSecret string
}

func (a *API) Register(r *gin.RouterGroup) {
	auth := r.Group("/auth")
	{
		auth.POST("/login", a.login)
		auth.GET("/oauth/:provider/url", a.oauthURL)
		auth.POST("/oauth/:provider/callback", a.oauthCallback)
		auth.POST("/users", a.adminOnly, a.createUser)
		auth.GET("/users", a.adminOnly, a.listUsers)
		auth.GET("/me", a.me)
	}

	cloudG := r.Group("/cloud", middleware.JWTAuth(a.JWTSecret))
	{
		cloudG.GET("/providers", func(c *gin.Context) { c.JSON(200, cloud.Providers()) })
		cloudG.GET("/accounts", middleware.RequirePerm(a.DB, "cloud", "view"), a.listAccounts)
		cloudG.POST("/accounts", a.adminOnly, a.createAccount)
		cloudG.POST("/accounts/:id/sync", middleware.RequirePerm(a.DB, "cloud", "edit"), a.syncAccount)
		cloudG.DELETE("/accounts/:id", a.adminOnly, a.deleteAccount)
	}

	assets := r.Group("/assets", middleware.JWTAuth(a.JWTSecret))
	{
		assets.GET("/servers", middleware.RequirePerm(a.DB, "server", "view"), a.listServers)
		assets.GET("/databases", middleware.RequirePerm(a.DB, "db", "view"), a.listDBs)
		assets.GET("/clusters", middleware.RequirePerm(a.DB, "cluster", "view"), a.listClusters)
		assets.POST("/clusters", middleware.RequirePerm(a.DB, "cluster", "edit"), a.importCluster)
		assets.POST("/clusters/:cluster/sync", middleware.RequirePerm(a.DB, "cluster", "edit"), a.syncCluster)
		assets.GET("/clusters/:cluster/workloads", middleware.RequirePerm(a.DB, "cluster", "view"), a.listWorkloads)
		assets.GET("/clusters/:cluster/pods", middleware.RequirePerm(a.DB, "cluster", "view"), a.listPods)
	}

	ci := r.Group("/cicd", middleware.JWTAuth(a.JWTSecret))
	{
		ci.GET("/pipelines", middleware.RequirePerm(a.DB, "pipeline", "view"), a.listPipelines)
		ci.POST("/pipelines", middleware.RequirePerm(a.DB, "pipeline", "edit"), a.createPipeline)
		ci.GET("/pipelines/:id", middleware.RequirePerm(a.DB, "pipeline", "view"), a.getPipeline)
		ci.GET("/pipelines/:id/webhook", middleware.RequirePerm(a.DB, "pipeline", "view"), a.pipelineWebhookURL)
		ci.DELETE("/pipelines/:id", middleware.RequirePerm(a.DB, "pipeline", "edit"), a.deletePipeline)
		ci.POST("/pipelines/:id/run", middleware.RequirePerm(a.DB, "pipeline", "deploy"), a.runPipeline)
		ci.GET("/runs/:id", middleware.RequirePerm(a.DB, "pipeline", "view"), a.getRun)
		ci.GET("/runs/:id/log", middleware.RequirePerm(a.DB, "pipeline", "view"), a.getRunLog)
	}

	// webhook 无需登录，凭随机 token 鉴权
	r.POST("/cicd/webhook/:token", a.pipelineWebhook)
}

func (a *API) adminOnly(c *gin.Context) {
	middleware.JWTAuth(a.JWTSecret)(c)
	if c.IsAborted() {
		return
	}
	if v, _ := c.Get("is_admin"); v != true {
		c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"error": "admin only"})
	}
}

// ---------- auth ----------

func (a *API) login(c *gin.Context) {
	var req struct{ Username, Password string }
	if err := c.BindJSON(&req); err != nil || req.Username == "" {
		c.JSON(400, gin.H{"error": "bad request"})
		return
	}
	var u model.User
	errLocal := a.DB.Preload("Roles.Permissions").Where("username = ? AND disabled = false", req.Username).First(&u).Error
	if errLocal != nil {
		// 本地账号不存在/密码错 → 尝试 LDAP
		if cfg := auth.LDAPFromEnv(); cfg != nil {
			if lu, err := auth.LDAPLogin(a.DB, cfg, req.Username, req.Password); err == nil {
				token, err := middleware.GenerateToken(a.JWTSecret, lu)
				if err != nil {
					c.JSON(500, gin.H{"error": err.Error()})
					return
				}
				c.JSON(200, gin.H{"token": token, "user": lu})
				return
			}
		}
		c.JSON(401, gin.H{"error": "invalid credentials"})
		return
	}
	if bcrypt.CompareHashAndPassword([]byte(u.Password), []byte(req.Password)) != nil {
		c.JSON(401, gin.H{"error": "invalid credentials"})
		return
	}
	token, err := middleware.GenerateToken(a.JWTSecret, &u)
	if err != nil {
		c.JSON(500, gin.H{"error": err.Error()})
		return
	}
	c.JSON(200, gin.H{"token": token, "user": u})
}

func (a *API) me(c *gin.Context) {
	middleware.JWTAuth(a.JWTSecret)(c)
	if c.IsAborted() {
		return
	}
	uid, _ := c.Get("uid")
	var u model.User
	a.DB.Preload("Roles.Permissions").First(&u, uid)
	c.JSON(200, u)
}

func (a *API) createUser(c *gin.Context) {
	var req struct {
		Username, Password, Email string
		IsAdmin                   bool
	}
	if err := c.BindJSON(&req); err != nil || req.Username == "" || req.Password == "" {
		c.JSON(400, gin.H{"error": "bad request"})
		return
	}
	hash, _ := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)
	u := model.User{Username: req.Username, Password: string(hash), Email: req.Email, IsAdmin: req.IsAdmin}
	if err := a.DB.Create(&u).Error; err != nil {
		c.JSON(409, gin.H{"error": err.Error()})
		return
	}
	c.JSON(201, u)
}

func (a *API) listUsers(c *gin.Context) {
	var users []model.User
	a.DB.Preload("Roles").Find(&users)
	c.JSON(200, users)
}

// ---------- cloud accounts ----------

func (a *API) listAccounts(c *gin.Context) {
	var accounts []model.CloudAccount
	a.DB.Find(&accounts)
	c.JSON(200, accounts)
}

func (a *API) createAccount(c *gin.Context) {
	var acct model.CloudAccount
	if err := c.BindJSON(&acct); err != nil {
		c.JSON(400, gin.H{"error": "bad request"})
		return
	}
	valid := map[string]bool{"aliyun": true, "tencent": true, "aws": true, "azure": true, "gcp": true}
	if !valid[acct.Provider] {
		c.JSON(400, gin.H{"error": "provider must be aliyun/tencent/aws/azure/gcp"})
		return
	}
	// 凭证加密存储
	if acct.Secret != "" {
		enc, err := cryptox.Encrypt(acct.Secret)
		if err != nil {
			c.JSON(500, gin.H{"error": err.Error()})
			return
		}
		acct.Secret = enc
	}
	if err := a.DB.Create(&acct).Error; err != nil {
		c.JSON(500, gin.H{"error": err.Error()})
		return
	}
	go cloud.SyncAccount(a.DB, acct)
	c.JSON(201, acct)
}

func (a *API) syncAccount(c *gin.Context) {
	var acct model.CloudAccount
	if err := a.DB.First(&acct, c.Param("id")).Error; err != nil {
		c.JSON(404, gin.H{"error": "not found"})
		return
	}
	if dec, err := cryptox.Decrypt(acct.Secret); err == nil {
		acct.Secret = dec
	}
	if err := cloud.SyncAccount(a.DB, acct); err != nil {
		c.JSON(500, gin.H{"error": err.Error()})
		return
	}
	a.DB.First(&acct, acct.ID)
	c.JSON(200, acct)
}

func (a *API) deleteAccount(c *gin.Context) {
	a.DB.Delete(&model.CloudAccount{}, c.Param("id"))
	c.JSON(204, nil)
}

// ---------- assets ----------

func (a *API) listServers(c *gin.Context) {
	var servers []model.Server
	q := a.DB
	for _, f := range []string{"provider", "region", "status"} {
		if v := c.Query(f); v != "" {
			q = q.Where(f+" = ?", v)
		}
	}
	if kw := c.Query("keyword"); kw != "" {
		q = q.Where("name ILIKE ? OR private_ip ILIKE ? OR public_ip ILIKE ?", "%"+kw+"%", "%"+kw+"%", "%"+kw+"%")
	}
	q.Order("updated_at DESC").Limit(500).Find(&servers)
	c.JSON(200, servers)
}

func (a *API) listDBs(c *gin.Context) {
	var dbs []model.DBInstance
	a.DB.Order("updated_at DESC").Limit(500).Find(&dbs)
	c.JSON(200, dbs)
}

func (a *API) listClusters(c *gin.Context) {
	var clusters []model.K8sCluster
	a.DB.Find(&clusters)
	c.JSON(200, clusters)
}

func (a *API) importCluster(c *gin.Context) {
	var cl model.K8sCluster
	if err := c.BindJSON(&cl); err != nil || cl.Name == "" || cl.Kubeconfig == "" {
		c.JSON(400, gin.H{"error": "name and kubeconfig required"})
		return
	}
	if cl.Provider == "" {
		cl.Provider = "self"
	}
	if enc, err := cryptox.Encrypt(cl.Kubeconfig); err == nil {
		cl.Kubeconfig = enc
	}
	if err := a.DB.Create(&cl).Error; err != nil {
		c.JSON(500, gin.H{"error": err.Error()})
		return
	}
	c.JSON(201, cl)
}

// ---------- CI/CD ----------

func (a *API) listPipelines(c *gin.Context) {
	var ps []model.Pipeline
	q := a.DB
	if kw := c.Query("keyword"); kw != "" {
		q = q.Where("name ILIKE ? OR project ILIKE ?", "%"+kw+"%", "%"+kw+"%")
	}
	q.Order("updated_at DESC").Find(&ps)
	c.JSON(200, ps)
}

func (a *API) createPipeline(c *gin.Context) {
	var p model.Pipeline
	if err := c.BindJSON(&p); err != nil || p.Name == "" {
		c.JSON(400, gin.H{"error": "bad request"})
		return
	}
	// 校验 stages 是合法 JSON
	if p.Stages != "" {
		if _, err := cicd.ParseStages(p.Stages); err != nil {
			c.JSON(400, gin.H{"error": "invalid stages JSON: " + err.Error()})
			return
		}
	}
	// 生成 webhook token
	if p.WebhookToken == "" {
		b := make([]byte, 16)
		rand.Read(b)
		p.WebhookToken = hex.EncodeToString(b)
	}
	if uid, ok := c.Get("uid"); ok {
		p.CreatedBy = uid.(uint)
	}
	if err := a.DB.Create(&p).Error; err != nil {
		c.JSON(500, gin.H{"error": err.Error()})
		return
	}
	c.JSON(201, p)
}

func (a *API) getPipeline(c *gin.Context) {
	var p model.Pipeline
	if err := a.DB.First(&p, c.Param("id")).Error; err != nil {
		c.JSON(404, gin.H{"error": "not found"})
		return
	}
	var runs []model.PipelineRun
	a.DB.Where("pipeline_id = ?", p.ID).Order("id DESC").Limit(20).Find(&runs)
	c.JSON(200, gin.H{"pipeline": p, "runs": runs})
}

func (a *API) deletePipeline(c *gin.Context) {
	a.DB.Delete(&model.Pipeline{}, c.Param("id"))
	a.DB.Where("pipeline_id = ?", c.Param("id")).Delete(&model.PipelineRun{})
	c.JSON(204, nil)
}

func (a *API) runPipeline(c *gin.Context) {
	var p model.Pipeline
	if err := a.DB.First(&p, c.Param("id")).Error; err != nil {
		c.JSON(404, gin.H{"error": "not found"})
		return
	}
	// 外部 CI 只做跳转触发记录，不本地执行
	if p.ExternalCI != "" {
		c.JSON(200, gin.H{"external": true, "url": p.ExternalURL})
		return
	}
	username, _ := c.Get("username")
	run := model.PipelineRun{PipelineID: p.ID, Status: "pending", TriggerBy: fmt.Sprint(username)}
	if err := a.DB.Create(&run).Error; err != nil {
		c.JSON(500, gin.H{"error": err.Error()})
		return
	}
	go cicd.Run(a.DB, p, &run)
	c.JSON(202, run)
}

func (a *API) getRun(c *gin.Context) {
	var run model.PipelineRun
	if err := a.DB.First(&run, c.Param("id")).Error; err != nil {
		c.JSON(404, gin.H{"error": "not found"})
		return
	}
	c.JSON(200, run)
}

func (a *API) getRunLog(c *gin.Context) {
	var run model.PipelineRun
	if err := a.DB.First(&run, c.Param("id")).Error; err != nil {
		c.JSON(404, gin.H{"error": "not found"})
		return
	}
	c.String(200, run.Log)
}

// ---------- K8s 资源 ----------

func (a *API) findCluster(c *gin.Context) (*model.K8sCluster, bool) {
	var cl model.K8sCluster
	if err := a.DB.Where("id = ? OR name = ?", c.Param("cluster"), c.Param("cluster")).First(&cl).Error; err != nil {
		c.JSON(404, gin.H{"error": "cluster not found"})
		return nil, false
	}
	return &cl, true
}

// syncCluster 同步集群的 Deployment/Pod
func (a *API) syncCluster(c *gin.Context) {
	cl, ok := a.findCluster(c)
	if !ok {
		return
	}
	if err := kube.Sync(a.DB, cl); err != nil {
		c.JSON(502, gin.H{"error": err.Error()})
		return
	}
	c.JSON(200, gin.H{"status": "ok"})
}

func (a *API) listWorkloads(c *gin.Context) {
	cl, ok := a.findCluster(c)
	if !ok {
		return
	}
	q := a.DB.Where("cluster_id = ?", cl.ID)
	if ns := c.Query("ns"); ns != "" {
		q = q.Where("namespace = ?", ns)
	}
	var deps []model.K8sDeployment
	q.Order("namespace, name").Find(&deps)
	c.JSON(200, deps)
}

func (a *API) listPods(c *gin.Context) {
	cl, ok := a.findCluster(c)
	if !ok {
		return
	}
	q := a.DB.Where("cluster_id = ?", cl.ID)
	if ns := c.Query("ns"); ns != "" {
		q = q.Where("namespace = ?", ns)
	}
	if kw := c.Query("keyword"); kw != "" {
		q = q.Where("name ILIKE ?", "%"+kw+"%")
	}
	var pods []model.K8sPod
	q.Order("namespace, name").Limit(1000).Find(&pods)
	c.JSON(200, pods)
}

// ---------- OAuth 登录 ----------

// oauthURL 返回第三方登录跳转地址
func (a *API) oauthURL(c *gin.Context) {
	p := auth.Get(c.Param("provider"))
	if p == nil {
		c.JSON(404, gin.H{"error": "provider not configured"})
		return
	}
	state := c.Query("state")
	if state == "" {
		state = "web"
	}
	c.JSON(200, gin.H{"url": p.AuthorizeURL(state)})
}

// oauthCallback 用授权码换用户信息并签发 JWT
func (a *API) oauthCallback(c *gin.Context) {
	p := auth.Get(c.Param("provider"))
	if p == nil {
		c.JSON(404, gin.H{"error": "provider not configured"})
		return
	}
	var req struct{ Code string }
	if err := c.BindJSON(&req); err != nil || req.Code == "" {
		c.JSON(400, gin.H{"error": "code required"})
		return
	}
	uid, name, email, err := p.ExchangeUserInfo(req.Code)
	if err != nil {
		c.JSON(401, gin.H{"error": err.Error()})
		return
	}
	u, err := auth.FindOrCreateUser(a.DB, p.Name(), uid, name, email)
	if err != nil {
		c.JSON(500, gin.H{"error": err.Error()})
		return
	}
	token, err := middleware.GenerateToken(a.JWTSecret, u)
	if err != nil {
		c.JSON(500, gin.H{"error": err.Error()})
		return
	}
	c.JSON(200, gin.H{"token": token, "user": gin.H{"id": u.ID, "username": u.Username, "email": u.Email}})
}

// ---------- Webhook 触发（无需登录，凭 token） ----------

// pipelineWebhook POST /cicd/webhook/:token
// 兼容 GitLab/Jenkins/Gitea 等 webhook payload：若带 ref 且流水线配置了 branch，则校验匹配。
func (a *API) pipelineWebhook(c *gin.Context) {
	var p model.Pipeline
	if err := a.DB.Where("webhook_token = ?", c.Param("token")).First(&p).Error; err != nil {
		c.JSON(404, gin.H{"error": "invalid webhook token"})
		return
	}
	var payload struct {
		Ref   string `json:"ref"`
		After string `json:"after"`
	}
	_ = c.BindJSON(&payload)
	if payload.Ref != "" && p.Branch != "" && payload.Ref != "refs/heads/"+p.Branch {
		c.JSON(200, gin.H{"skipped": true, "reason": "branch mismatch: " + payload.Ref})
		return
	}
	if p.ExternalCI != "" {
		c.JSON(200, gin.H{"external": true, "url": p.ExternalURL})
		return
	}
	run := model.PipelineRun{PipelineID: p.ID, Status: "pending", TriggerBy: "webhook", Commit: payload.After}
	if err := a.DB.Create(&run).Error; err != nil {
		c.JSON(500, gin.H{"error": err.Error()})
		return
	}
	go cicd.Run(a.DB, p, &run)
	c.JSON(202, gin.H{"run_id": run.ID})
}

// pipelineWebhookURL 返回流水线的 webhook 调用地址（供前端展示）
func (a *API) pipelineWebhookURL(c *gin.Context) {
	var p model.Pipeline
	if err := a.DB.First(&p, c.Param("id")).Error; err != nil {
		c.JSON(404, gin.H{"error": "not found"})
		return
	}
	c.JSON(200, gin.H{"url": "/api/v1/cicd/webhook/" + p.WebhookToken})
}
