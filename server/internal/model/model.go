package model

import (
	"time"

	"gorm.io/gorm"
)

// ---------- 账号与权限 ----------

type User struct {
	ID        uint   `gorm:"primaryKey" json:"id"`
	Username  string `gorm:"uniqueIndex;size:64" json:"username"`
	Password  string `gorm:"size:128" json:"-"` // bcrypt
	Email     string `gorm:"size:128" json:"email"`
	IsAdmin   bool   `json:"is_admin"`
	Source    string `gorm:"size:16;default:local"` // local / ldap / oauth
	Roles     []Role `gorm:"many2many:user_roles" json:"roles,omitempty"`
	Disabled  bool   `json:"disabled"`
	CreatedAt time.Time
	UpdatedAt time.Time
}

type Role struct {
	ID          uint         `gorm:"primaryKey" json:"id"`
	Name        string       `gorm:"uniqueIndex;size:64" json:"name"`
	Description string       `json:"description"`
	Permissions []Permission `gorm:"many2many:role_permissions" json:"permissions,omitempty"`
}

// Permission: subject(资源类型如 server/db/cluster/pipeline) + action(view/edit/exec/deploy)
type Permission struct {
	ID       uint   `gorm:"primaryKey" json:"id"`
	Subject  string `gorm:"index;size:64" json:"subject"`
	Action   string `gorm:"size:32" json:"action"`
	Scope    string `gorm:"size:128" json:"scope"` // 资源范围，如 project:prod 或 *
	RoleID   uint
}

// ---------- 云账号 ----------

type CloudAccount struct {
	ID        uint   `gorm:"primaryKey" json:"id"`
	Name      string `gorm:"size:64" json:"name"`
	Provider  string `gorm:"size:32;index" json:"provider"` // aliyun / tencent / aws
	Region    string `gorm:"size:32" json:"region"`
	AccessKey string `gorm:"size:256" json:"-"`
	Secret    string `gorm:"size:256" json:"-"`
	Extra     string `gorm:"type:text" json:"-"` // 额外 JSON 配置（roleArn 等）
	Enabled   bool   `json:"enabled"`
	LastSync  *time.Time
	LastError string `json:"last_error"`
	CreatedAt time.Time
	UpdatedAt time.Time
}

// ---------- 资产 ----------

type Server struct {
	ID             uint   `gorm:"primaryKey" json:"id"`
	AccountID      uint   `gorm:"index" json:"account_id"`
	Provider       string `gorm:"index;size:32" json:"provider"`
	Region         string `gorm:"size:32" json:"region"`
	InstanceID     string `gorm:"uniqueIndex;size:128" json:"instance_id"`
	Name           string `gorm:"size:128" json:"name"`
	PrivateIP      string `gorm:"size:64" json:"private_ip"`
	PublicIP       string `gorm:"size:64" json:"public_ip"`
	Status         string `gorm:"size:32" json:"status"`
	InstanceType   string `gorm:"size:64" json:"instance_type"`
	OS             string `gorm:"size:64" json:"os"`
	Tags           string `gorm:"type:text" json:"tags"` // JSON
	CPU            int
	MemoryMB       int
	SSHPort        int `gorm:"default:22" json:"ssh_port"`
	HostKey        string `gorm:"size:512" json:"-"` // SSH 主机公钥指纹（base64），首次连接自动记录(TOFU)
	SSHUser        string `gorm:"size:32" json:"ssh_user"`
	SSHPrivateKey  string `gorm:"type:text" json:"-"`
	SyncedAt       time.Time
	CreatedAt      time.Time
	UpdatedAt      time.Time
}

type DBInstance struct {
	ID         uint   `gorm:"primaryKey" json:"id"`
	AccountID  uint   `gorm:"index" json:"account_id"`
	Provider   string `gorm:"index;size:32" json:"provider"`
	Region     string `gorm:"size:32" json:"region"`
	InstanceID string `gorm:"uniqueIndex;size:128" json:"instance_id"`
	Engine     string `gorm:"size:32" json:"engine"` // mysql / pgsql / redis ...
	Version    string `gorm:"size:32" json:"version"`
	Status     string `gorm:"size:32" json:"status"`
	Endpoint   string `gorm:"size:128" json:"endpoint"`
	Port       int
	Tags       string `gorm:"type:text" json:"tags"`
	SyncedAt   time.Time
	CreatedAt  time.Time
	UpdatedAt  time.Time
}

type K8sCluster struct {
	ID         uint   `gorm:"primaryKey" json:"id"`
	AccountID  uint   `gorm:"index" json:"account_id"` // 0 表示自建
	Provider   string `gorm:"size:32" json:"provider"` // aliyun/tencent/aws/self
	Name       string `gorm:"uniqueIndex;size:128" json:"name"`
	Region     string `gorm:"size:32" json:"region"`
	APIServer  string `gorm:"size:256" json:"api_server"`
	Version    string `gorm:"size:32" json:"version"`
	Status     string `gorm:"size:32" json:"status"`
	Kubeconfig string `gorm:"type:text" json:"-"` // 加密存储
	SyncedAt   time.Time
	CreatedAt  time.Time
	UpdatedAt  time.Time
}

// ---------- CI/CD ----------

type Pipeline struct {
	ID          uint   `gorm:"primaryKey" json:"id"`
	Name        string `gorm:"size:128" json:"name"`
	Project     string `gorm:"size:64;index" json:"project"`
	RepoURL     string `gorm:"size:256" json:"repo_url"`
	Branch      string `gorm:"size:64" json:"branch"`
	Stages      string `gorm:"type:text" json:"stages"` // JSON 阶段定义
	DeployTo    string `gorm:"size:32" json:"deploy_to"` // k8s / host / none
	TargetRef   string `gorm:"size:128" json:"target_ref"` // 集群名或服务器 ID 列表
	ExternalCI  string `gorm:"size:32" json:"external_ci"` // gitlab/jenkins/argocd/空=自研
	ExternalURL string `gorm:"size:256" json:"external_url"`
	WebhookToken string `gorm:"uniqueIndex;size:64" json:"-"` // webhook 触发令牌
	CreatedBy   uint
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

type PipelineRun struct {
	ID         uint   `gorm:"primaryKey" json:"id"`
	PipelineID uint   `gorm:"index" json:"pipeline_id"`
	Commit     string `gorm:"size:64" json:"commit"`
	Status     string `gorm:"size:32" json:"status"` // pending/running/success/failed
	Log        string `gorm:"type:text" json:"log"`
	TriggerBy  string `gorm:"size:64" json:"trigger_by"`
	StartedAt  time.Time
	EndedAt    *time.Time
	CreatedAt  time.Time
}

// ---------- 终端审计 ----------

type TerminalSession struct {
	ID        uint   `gorm:"primaryKey" json:"id"`
	UserID    uint   `gorm:"index" json:"user_id"`
	Kind      string `gorm:"size:16" json:"kind"` // ssh / exec
	Target    string `gorm:"size:256" json:"target"` // server:xx / cluster:ns:pod
	StartedAt time.Time
	EndedAt   *time.Time
	Recording string `gorm:"size:256" json:"recording"` // 录像文件路径
}

func Migrate(db *gorm.DB) error {
	return db.AutoMigrate(
		&User{}, &Role{}, &Permission{},
		&CloudAccount{},
		&Server{}, &DBInstance{}, &K8sCluster{},
		&K8sDeployment{}, &K8sPod{},
		&Pipeline{}, &PipelineRun{},
		&TerminalSession{},
	)
}

type K8sDeployment struct {
	ID        uint   `gorm:"primaryKey" json:"id"`
	ClusterID uint   `gorm:"index" json:"cluster_id"`
	Namespace string `gorm:"size:64;index" json:"namespace"`
	Name      string `gorm:"size:128" json:"name"`
	Replicas  int    `json:"replicas"`
	Ready     int    `json:"ready"`
	Images    string `gorm:"type:text" json:"images"`
	SyncedAt  time.Time
	CreatedAt time.Time
	UpdatedAt time.Time
}

type K8sPod struct {
	ID         uint   `gorm:"primaryKey" json:"id"`
	ClusterID  uint   `gorm:"index" json:"cluster_id"`
	Namespace  string `gorm:"size:64;index" json:"namespace"`
	Name       string `gorm:"size:128;index" json:"name"`
	Node       string `gorm:"size:128" json:"node"`
	Status     string `gorm:"size:32" json:"status"`
	PodIP      string `gorm:"size:64" json:"pod_ip"`
	Containers string `gorm:"type:text" json:"containers"` // JSON [{name,image}]
	Labels     string `gorm:"type:text" json:"labels"`
	SyncedAt   time.Time
	CreatedAt  time.Time
	UpdatedAt  time.Time
}
