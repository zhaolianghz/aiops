package handler

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/skyzhao/aiops/internal/cloud"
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
	}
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
	if err := a.DB.Preload("Roles.Permissions").Where("username = ? AND disabled = false", req.Username).First(&u).Error; err != nil {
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
	valid := map[string]bool{"aliyun": true, "tencent": true, "aws": true}
	if !valid[acct.Provider] {
		c.JSON(400, gin.H{"error": "provider must be aliyun/tencent/aws"})
		return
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
	if err := a.DB.Create(&cl).Error; err != nil {
		c.JSON(500, gin.H{"error": err.Error()})
		return
	}
	c.JSON(201, cl)
}
