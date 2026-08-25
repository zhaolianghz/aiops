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
	// Agent 主机扩展（监控大屏用）
	AgentVersion   string     `gorm:"size:32" json:"agent_version"`
	AgentInstalled bool       `json:"agent_installed"`
	LastHeartbeat  *time.Time `json:"last_heartbeat"`
	CPUUsage       float64    `json:"cpu_usage"`
	MemUsage       float64    `json:"mem_usage"`
	DiskUsage      float64    `json:"disk_usage"`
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

// ---------- 监控中心 ----------

// MonitorSource 监控数据源（Zabbix / Prometheus）
type MonitorSource struct {
	ID        uint      `gorm:"primaryKey" json:"id"`
	Name      string    `gorm:"size:64" json:"name"`
	Type      string    `gorm:"size:32;index" json:"type"` // zabbix / prometheus
	Endpoint  string    `gorm:"size:256" json:"endpoint"`
	Username  string    `gorm:"size:64" json:"username"`
	Password  string    `gorm:"size:256" json:"-"` // 加密存储
	Extra     string    `gorm:"type:text" json:"extra"`
	Enabled   bool      `json:"enabled"`
	LastSync  *time.Time `json:"last_sync"`
	LastError string    `json:"last_error"`
	CreatedAt time.Time
	UpdatedAt time.Time
}

// AlertEvent 告警事件（Zabbix / Prometheus / Agent 上报统一入口）
type AlertEvent struct {
	ID          uint      `gorm:"primaryKey" json:"id"`
	Source      string    `gorm:"size:32;index" json:"source"`   // agent / zabbix / prometheus
	HostID      uint      `gorm:"index" json:"host_id"`           // 关联 Server.ID，0 表示未关联
	HostName    string    `gorm:"size:128;index" json:"host_name"`
	Level       string    `gorm:"size:16" json:"level"`            // info / warning / error / critical
	Metric      string    `gorm:"size:64" json:"metric"`           // cpu / memory / disk / custom
	Title       string    `gorm:"size:256" json:"title"`
	Description string    `gorm:"type:text" json:"description"`
	Value       float64   `json:"value"`
	Threshold   float64   `json:"threshold"`
	Status      string    `gorm:"size:16;index" json:"status"` // firing / resolved
	FiredAt     time.Time `gorm:"index" json:"fired_at"`
	ResolvedAt  *time.Time `json:"resolved_at"`
	CreatedAt   time.Time
}

// MetricPoint 时序指标点（Agent 心跳里的 CPU/内存/磁盘落库，方便画历史曲线）
type MetricPoint struct {
	ID        uint      `gorm:"primaryKey" json:"id"`
	HostID    uint      `gorm:"index" json:"host_id"`
	HostName  string    `gorm:"size:128;index" json:"host_name"`
	CPU       float64   `json:"cpu"`
	Memory    float64   `json:"memory"`
	Disk      float64   `json:"disk"`
	CreatedAt time.Time `gorm:"index" json:"created_at"`
}

// TraceSpan 链路追踪 Span（OpenTelemetry-like）
type TraceSpan struct {
	ID        uint      `gorm:"primaryKey" json:"id"`
	TraceID   string    `gorm:"size:64;index" json:"trace_id"`
	SpanID    string    `gorm:"size:32;index" json:"span_id"`
	ParentID  string    `gorm:"size:32" json:"parent_id"`
	Name      string    `gorm:"size:128" json:"name"`
	Service   string    `gorm:"size:64;index" json:"service"`
	HostID    uint      `gorm:"index" json:"host_id"`
	Status    string    `gorm:"size:32" json:"status"` // ok / error
	StartTime time.Time `gorm:"index" json:"start_time"`
	Duration  int64     `json:"duration"` // ms
	Attrs     string    `gorm:"type:text" json:"attrs"` // JSON
	CreatedAt time.Time
}

// ---------- 日志中心 ----------

// LogSource 日志数据源（Loki / Elasticsearch）
type LogSource struct {
	ID        uint      `gorm:"primaryKey" json:"id"`
	Name      string    `gorm:"size:64" json:"name"`
	Type      string    `gorm:"size:32;index" json:"type"` // loki / elasticsearch
	Endpoint  string    `gorm:"size:256" json:"endpoint"`   // http://loki.local:3100
	Username  string    `gorm:"size:64" json:"username"`
	Password  string    `gorm:"size:256" json:"-"`          // 加密
	Extra     string    `gorm:"type:text" json:"extra"`     // JSON（ES index pattern 等）
	Enabled   bool      `json:"enabled"`
	LastError string    `json:"last_error"`
	CreatedAt time.Time
	UpdatedAt time.Time
}

// SavedQuery 保存的日志查询
type SavedQuery struct {
	ID        uint      `gorm:"primaryKey" json:"id"`
	Name      string    `gorm:"size:128" json:"name"`
	SourceID  uint      `gorm:"index" json:"source_id"`
	SourceType string   `gorm:"size:32" json:"source_type"` // loki / elasticsearch
	Query     string    `gorm:"type:text" json:"query"`     // LogQL / DSL
	Range     string    `gorm:"size:32" json:"range"`       // 1h / 24h / 7d
	Tags      string    `gorm:"size:256" json:"tags"`
	Owner     uint      `json:"owner"`
	CreatedAt time.Time
	UpdatedAt time.Time
}

// LogAlertRule 日志告警规则
type LogAlertRule struct {
	ID         uint      `gorm:"primaryKey" json:"id"`
	Name       string    `gorm:"size:128" json:"name"`
	SourceID   uint      `gorm:"index" json:"source_id"`
	SourceType string    `gorm:"size:32" json:"source_type"`
	Query      string    `gorm:"type:text" json:"query"`
	Threshold  int       `json:"threshold"`     // N 条匹配
	Window     string    `gorm:"size:16" json:"window"` // 5m / 15m / 1h
	Level      string    `gorm:"size:16" json:"level"`  // warning / error / critical
	Enabled    bool      `json:"enabled"`
	LastFire   *time.Time `json:"last_fire"`
	Owner      uint      `json:"owner"`
	CreatedAt  time.Time
	UpdatedAt  time.Time
}

// LogPermission 日志访问权限（按索引 / 字段）
type LogPermission struct {
	ID        uint      `gorm:"primaryKey" json:"id"`
	UserID    uint      `gorm:"index" json:"user_id"`
	Username  string    `gorm:"size:64;index" json:"username"`
	SourceID  uint      `gorm:"index" json:"source_id"`
	Index     string    `gorm:"size:128" json:"index"`  // ES index pattern / Loki label matcher
	Action    string    `gorm:"size:32" json:"action"`  // view / query / export
	CreatedAt time.Time
}

// ---------- 通知渠道 ----------

// NotifyChannel 通知渠道（钉钉 / 企业微信 / 飞书 / Webhook）
type NotifyChannel struct {
	ID        uint      `gorm:"primaryKey" json:"id"`
	Name      string    `gorm:"size:64" json:"name"`
	Type      string    `gorm:"size:32;index" json:"type"`  // dingtalk / wecom / feishu / webhook
	Webhook   string    `gorm:"size:512" json:"webhook"`   // 群机器人 webhook URL
	Secret    string    `gorm:"size:256" json:"-"`          // 加签密钥（钉钉 / 飞书）
	Mention   string    `gorm:"size:256" json:"mention"`    // @的人（企业微信）
	Extra     string    `gorm:"type:text" json:"extra"`     // JSON 扩展配置
	Enabled   bool      `json:"enabled"`
	LastError string    `json:"last_error"`
	CreatedAt time.Time
	UpdatedAt time.Time
}

// ---------- AIOps 智能 ----------

// AIInsight 智能洞察（异常检测 / 根因 / 收敛建议）
type AIInsight struct {
	ID        uint      `gorm:"primaryKey" json:"id"`
	Type      string    `gorm:"size:32;index" json:"type"` // anomaly / rootcause / correlation / prediction
	Scope     string    `gorm:"size:64" json:"scope"`      // host / cluster / global
	Target    string    `gorm:"size:128" json:"target"`    // hostname / metric
	Title     string    `gorm:"size:256" json:"title"`
	Summary   string    `gorm:"type:text" json:"summary"`  // 简短说明
	Detail    string    `gorm:"type:text" json:"detail"`   // JSON / 长描述
	Severity  string    `gorm:"size:16" json:"severity"`   // info / warning / error / critical
	Confidence float64  `json:"confidence"`                // 0..1
	Source    string    `gorm:"size:32" json:"source"`     // agent / prometheus / log
	CreatedAt time.Time `gorm:"index" json:"created_at"`
}

// AnomalyEvent 异常事件（CPU 突变 / 内存泄漏 / 磁盘涨速异常等）
type AnomalyEvent struct {
	ID        uint      `gorm:"primaryKey" json:"id"`
	HostID    uint      `gorm:"index" json:"host_id"`
	HostName  string    `gorm:"size:128" json:"host_name"`
	Metric    string    `gorm:"size:64;index" json:"metric"`  // cpu / mem / disk / net
	Baseline  float64   `json:"baseline"`                     // 正常基线
	Value     float64   `json:"value"`                        // 异常时值
	Delta     float64   `json:"delta"`                        // 偏离 (%)
	Kind      string    `gorm:"size:32" json:"kind"`          // spike / drop / drift
	Severity  string    `gorm:"size:16" json:"severity"`      // info / warning / error
	Detail    string    `gorm:"type:text" json:"detail"`      // 关联窗口、对比组
	CreatedAt time.Time `gorm:"index" json:"created_at"`
}

// AlertCluster 告警收敛：把同一根因的多个 alert 聚合到一条
type AlertCluster struct {
	ID         uint      `gorm:"primaryKey" json:"id"`
	Title      string    `gorm:"size:256" json:"title"`
	Pattern    string    `gorm:"size:256" json:"pattern"`    // 命中 pattern，如 host+metric
	AlertIDs   string    `gorm:"type:text" json:"alert_ids"`  // JSON 数组
	Count      int       `json:"count"`
	Severity   string    `gorm:"size:16" json:"severity"`
	FirstSeen  time.Time `json:"first_seen"`
	LastSeen   time.Time `json:"last_seen"`
	Status     string    `gorm:"size:16" json:"status"` // open / resolved
	CreatedAt  time.Time
	UpdatedAt  time.Time
}

// ---------- 资源申请 / 审批 ----------

// Ticket 工单（资源申请 / 服务开通 / 变更）
type Ticket struct {
	ID          uint      `gorm:"primaryKey" json:"id"`
	Title       string    `gorm:"size:256" json:"title"`
	Type        string    `gorm:"size:32;index" json:"type"`   // resource / change / access
	Category    string    `gorm:"size:64" json:"category"`    // server / db / k8s / network
	Resource    string    `gorm:"size:256" json:"resource"`    // 申请的具体资源描述
	Quantity    int       `json:"quantity"`
	Reason      string    `gorm:"type:text" json:"reason"`
	Status      string    `gorm:"size:16;index" json:"status"` // pending / approved / rejected / done
	ApplicantID uint      `gorm:"index" json:"applicant_id"`
	Applicant   string    `gorm:"size:64" json:"applicant"`
	ApproverID  uint      `gorm:"index" json:"approver_id"`
	Approver    string    `gorm:"size:64" json:"approver"`
	Comment     string    `gorm:"type:text" json:"comment"`
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

// Approval 审批记录
type Approval struct {
	ID         uint      `gorm:"primaryKey" json:"id"`
	TicketID   uint      `gorm:"index" json:"ticket_id"`
	Step       int       `json:"step"`           // 审批步骤（1,2...）
	ApproverID uint      `gorm:"index" json:"approver_id"`
	Approver   string    `gorm:"size:64" json:"approver"`
	Decision   string    `gorm:"size:16" json:"decision"` // pending / approved / rejected
	Comment    string    `gorm:"type:text" json:"comment"`
	DecidedAt  *time.Time `json:"decided_at"`
	CreatedAt  time.Time
}

// ---------- 作业任务 ----------

// JobTask 作业任务（批量执行 / 定时任务）
type JobTask struct {
	ID         uint      `gorm:"primaryKey" json:"id"`
	Name       string    `gorm:"size:128" json:"name"`
	Type       string    `gorm:"size:32;index" json:"type"`  // script / ansible / cron
	CronExpr   string    `gorm:"size:64" json:"cron_expr"`  // "* */5 * * *"
	Command    string    `gorm:"type:text" json:"command"`
	Targets    string    `gorm:"type:text" json:"targets"`   // JSON: [{"host_id":1}, ...]
	TimeoutSec int       `json:"timeout_sec"`
	Status     string    `gorm:"size:16" json:"status"`     // enabled / disabled
	Owner      uint      `json:"owner"`
	LastRunID  uint      `json:"last_run_id"`
	CreatedAt  time.Time
	UpdatedAt  time.Time
}

// JobRun 作业执行记录
type JobRun struct {
	ID        uint      `gorm:"primaryKey" json:"id"`
	TaskID    uint      `gorm:"index" json:"task_id"`
	Status    string    `gorm:"size:16;index" json:"status"` // pending / running / success / failed
	Output    string    `gorm:"type:text" json:"output"`
	Error     string    `gorm:"type:text" json:"error"`
	StartedAt time.Time
	EndedAt   *time.Time
	TriggerBy string    `gorm:"size:64" json:"trigger_by"` // manual / cron
}

// ---------- 应用发布 ----------

// AppService 应用 / 服务定义
type AppService struct {
	ID        uint      `gorm:"primaryKey" json:"id"`
	Name      string    `gorm:"uniqueIndex;size:128" json:"name"`
	Repo      string    `gorm:"size:256" json:"repo"`
	ImageRepo string    `gorm:"size:256" json:"image_repo"`
	Cluster   string    `gorm:"size:128" json:"cluster"`
	Namespace string    `gorm:"size:64" json:"namespace"`
	Replicas  int       `json:"replicas"`
	Owner     uint      `json:"owner"`
	CreatedAt time.Time
	UpdatedAt time.Time
}

// Deployment 发布单
type Deployment struct {
	ID        uint      `gorm:"primaryKey" json:"id"`
	ServiceID uint      `gorm:"index" json:"service_id"`
	Service   string    `gorm:"size:128" json:"service"`
	Version   string    `gorm:"size:64" json:"version"`
	Strategy  string    `gorm:"size:32" json:"strategy"`  // rolling / bluegreen / canary
	Status    string    `gorm:"size:16;index" json:"status"` // pending / running / success / failed / rolledback
	Log       string    `gorm:"type:text" json:"log"`
	OperatorID uint     `json:"operator_id"`
	Operator  string    `gorm:"size:64" json:"operator"`
	CreatedAt time.Time
	EndedAt   *time.Time
}

// ImageRegistry 镜像仓库
type ImageRegistry struct {
	ID        uint      `gorm:"primaryKey" json:"id"`
	Name      string    `gorm:"uniqueIndex;size:64" json:"name"`
	Type      string    `gorm:"size:32" json:"type"`     // harbor / acr / tcr / dockerhub
	Endpoint  string    `gorm:"size:256" json:"endpoint"`
	Username  string    `gorm:"size:64" json:"username"`
	Password  string    `gorm:"size:256" json:"-"`
	Enabled   bool      `json:"enabled"`
	CreatedAt time.Time
	UpdatedAt time.Time
}

// ---------- 服务商 / 智能体 ----------

// AIProvider 服务商配置（OpenAI / Anthropic / DeepSeek / 通义千问 / Ollama / 自定义）
type AIProvider struct {
	ID        uint      `gorm:"primaryKey" json:"id"`
	Name      string    `gorm:"size:64" json:"name"`           // 展示名（"生产 DeepSeek"、"测试 OpenAI"）
	Type      string    `gorm:"size:32;index" json:"type"`     // openai / anthropic / deepseek / qwen / ollama / custom
	Endpoint  string    `gorm:"size:512" json:"endpoint"`     // https://api.deepseek.com/v1 / http://localhost:11434/v1
	APIKey    string    `gorm:"size:512" json:"-"`            // 加密存储
	Model     string    `gorm:"size:128" json:"model"`        // 默认模型 deepseek-chat / gpt-4o / claude-3-5-sonnet-...
	Extra     string    `gorm:"type:text" json:"extra"`       // JSON：temperature / max_tokens / proxy
	Enabled   bool      `json:"enabled"`
	IsDefault bool      `json:"is_default"`                    // 默认服务商（智能问答首选）
	LastError string    `json:"last_error"`
	CreatedAt time.Time
	UpdatedAt time.Time
}

// ChatSession 智能体对话会话
type ChatSession struct {
	ID         uint      `gorm:"primaryKey" json:"id"`
	UserID     uint      `gorm:"index" json:"user_id"`
	Title      string    `gorm:"size:256" json:"title"`
	ProviderID uint      `gorm:"index" json:"provider_id"`
	ProviderType string  `gorm:"size:32" json:"provider_type"`
	Model      string    `gorm:"size:128" json:"model"`
	Archived   bool      `json:"archived"`
	CreatedAt  time.Time
	UpdatedAt  time.Time
}

// ChatMessage 对话消息
type ChatMessage struct {
	ID        uint      `gorm:"primaryKey" json:"id"`
	SessionID uint      `gorm:"index" json:"session_id"`
	Role      string    `gorm:"size:16" json:"role"`     // user / assistant / system
	Content   string    `gorm:"type:text" json:"content"`
	Tokens    int       `json:"tokens"`
	Error     string    `gorm:"size:512" json:"error"`
	CreatedAt time.Time `gorm:"index" json:"created_at"`
}

// WorkOrder 维护服务商工单（服务商关联工单时使用）
type WorkOrder struct {
	ID          uint      `gorm:"primaryKey" json:"id"`
	ProviderID  uint      `gorm:"index" json:"provider_id"` // 关联 AIProvider（维护服务商）
	TicketID    uint      `gorm:"index" json:"ticket_id"`   // 关联 Ticket
	Title       string    `gorm:"size:256" json:"title"`
	Status      string    `gorm:"size:16;index" json:"status"` // pending / processing / done / failed
	Assignee    string    `gorm:"size:64" json:"assignee"`
	Contact     string    `gorm:"size:256" json:"contact"`     // 联系方式
	Note        string    `gorm:"type:text" json:"note"`
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

func Migrate(db *gorm.DB) error {
	return db.AutoMigrate(
		&User{}, &Role{}, &Permission{},
		&CloudAccount{},
		&Server{}, &DBInstance{}, &K8sCluster{},
		&K8sDeployment{}, &K8sPod{},
		&Pipeline{}, &PipelineRun{},
		&TerminalSession{},
		&MonitorSource{},
		&AlertEvent{}, &TraceSpan{}, &MetricPoint{},
		&LogSource{}, &SavedQuery{}, &LogAlertRule{}, &LogPermission{},
		&AIInsight{}, &AnomalyEvent{}, &AlertCluster{},
		&NotifyChannel{},
		&Ticket{}, &Approval{},
		&JobTask{}, &JobRun{},
		&AppService{}, &Deployment{}, &ImageRegistry{},
		&AIProvider{}, &ChatSession{}, &ChatMessage{}, &WorkOrder{},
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
