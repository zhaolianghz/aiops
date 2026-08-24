# AIOps 运维平台

多云资产自动同步（服务器 / 数据库 / Kubernetes）、RBAC 权限、Web Terminal（SSH / 容器 exec）、CI/CD 流水线。

## 架构

```
┌────────────┐   ┌──────────────────────────────────────────┐
│  Web UI    │◄──┤  API Gateway (Gin)                        │
│ (React/AD) │WS │  ├─ auth        JWT 登录 / LDAP / OAuth   │
└────────────┘   │  ├─ rbac        用户-角色-资源权限         │
                 │  ├─ cloud       云账号 + 资产同步          │
                 │  │    ├─ Aliyun (RPC 签名)                │
                 │  │    ├─ Tencent (TC3 签名)               │
                 │  │    └─ AWS (SigV4)                      │
                 │  ├─ terminal    SSH / kubectl exec (WS)   │
                 │  └─ cicd        自研流水线 + 外部对接       │
                 └───────┬──────────────┬───────────┘
                    PostgreSQL        Redis
```

## 目录

```
server/            Go 后端
  cmd/aiops        入口
  internal/
    config         配置
    model          GORM 模型 + 迁移
    middleware     JWT / RBAC / CORS
    handler        REST handlers
    cloud          多云 provider 接口与实现
    terminal       WebSocket SSH / 容器终端
    cicd           流水线引擎 + 外部 CI 对接
deploy/
  docker-compose.yml
  k8s/             平台自身部署清单
web/               React + Ant Design 前端（后续）
```

## 云厂商接入说明

| 厂商 | 凭证 | 服务器 | 数据库 | K8s | kubeconfig |
|---|---|---|---|---|---|
| 阿里云 | AK/SK | ✅ ECS | ✅ RDS | ✅ ACK | ✅ 自动拉取 |
| 腾讯云 | AK/SK | ✅ CVM | ✅ CDB | ✅ TKE | ✅ 自动拉取 |
| AWS | AK/SK | ✅ EC2 | - | ✅ EKS | ✅ STS token 生成 |
| Azure | 服务主体（Client ID/Secret + Tenant/Subscription） | ✅ VM（含电源状态/内网 IP） | ✅ PostgreSQL | ✅ AKS | ✅ 自动拉取 |
| Google Cloud | 服务账号 JSON | ✅ GCE（全 zone） | ✅ Cloud SQL | ✅ GKE | ✅ 连接时自动刷新 token |

## 快速开始

```bash
cd server && go run ./cmd/aiops        # 默认 :8080
# 或
docker compose -f deploy/docker-compose.yml up -d
```

默认管理员：`admin / admin123`（首次登录后请修改）。

## Roadmap

- [x] 项目骨架、JWT 本地账号、RBAC 模型
- [x] 云账号接入 + 阿里云/腾讯云/AWS 服务器资产同步
- [x] 数据库实例（阿里云 RDS / 腾讯云 CDB）、K8s 集群手动导入
- [x] Web Terminal（服务器 SSH + 容器 exec，均带会话审计）
- [x] 自研流水线引擎（阶段化执行 + 实时日志）+ 外部 CI 对接入口
- [x] 云凭证 / kubeconfig AES-GCM 加密存储
- [x] Web 前端（React + AntD + xterm.js）
- [x] K8s 集群自动发现：阿里云 ACK（含 kubeconfig 自动拉取）、腾讯云 TKE（含 kubeconfig）、AWS EKS（集群列表；kubeconfig 需 STS token，待实现）
- [x] Deployment / Pod 同步与容器终端入口
- [x] 钉钉扫码 OAuth 登录（可扩展的 Provider 框架，环境变量配置）
- [x] 流水线 webhook 触发（随机 token 鉴权，兼容 GitLab/Jenkins/Gitea payload，分支校验）
- [x] LDAP 登录（go-ldap，环境变量配置，本地账号不存在时自动回退 LDAP 并开户）
- [x] 钉钉群机器人通知（流水线运行结果推送，支持加签）
- [x] 容器终端动态 resize（ResizeObserver + FitAddon + 帧协议）
- [x] EKS kubeconfig 自动生成（STS presigned token，k8s-aws-v1 格式）
- [x] 终端录像落盘（asciinema v2 格式，`asciinema play` 可回放）
- [x] SSH 主机指纹校验（TOFU：首次记录，之后强校验防 MITM；`AIOPS_STRICT_HOST_KEY=1` 严格模式）
- [x] 监控中心：Agent 主机心跳 / Zabbix & Prometheus 同步 / 监控大屏 / 告警中心 / 链路追踪 OTLP-like ingest
- [x] 日志中心：Loki / Elasticsearch 查询代理 / 日志库（保存查询） / 日志告警规则 / 按用户的访问权限
- [x] 数据源统一管理（日志源 + 监控源）
- [x] AIOps 智能：异常检测（CPU/内存/磁盘突增） / 告警收敛（按 host+metric 聚合） / 洞察列表
- [x] 资源申请：工单 CRUD + 多步审批 + 决策 Insight 留痕
- [x] 作业任务：手动 / cron 表达式（5 字段极简 parser） / 目标主机批量执行 / 执行历史回放
- [x] 应用发布：服务定义 / 发布单（滚动 / 蓝绿 / 灰度） / 回滚 / 镜像仓库（Harbor / ACR / TCR / DockerHub）
- [x] 资产管理聚合：服务器 / 数据库 / 集群统一视图 + Provider / 状态 / 区域分布可视化
- [x] 顶层仪表盘：8 项核心指标卡 + 最近告警 / 工单双 List
- [x] K8s 全局 Deployment / Pod 列表页
- [x] Agent 时序指标入库（MetricPoint）+ echarts 时序曲线图（详情页）
- [x] RBAC 管理前端（用户 ↔ 角色 ↔ 权限矩阵）+ 用户角色绑定
- [x] 多通知渠道：钉钉 / 企业微信 / 飞书 / 通用 Webhook（统一派发，单条测试）

## 功能模块（截图菜单对齐）

| 截图菜单 | 后端 | 前端 |
|---|---|---|
| 仪表盘 | `GET /api/v1/dashboard/summary` | `/dashboard` |
| 资产管理 | `GET /api/v1/assets/{summary,servers,databases,clusters,...}` | `/assets` |
| Kubernetes | K8s 接口已存在 + `GET /api/v1/k8s/{deployments,pods}` | `/k8s`（Deployment/Pod 列表） |
| 应用发布 | `/api/v1/release/{services,deployments,registries,...}` | `/release`（3 Tabs） |
| 监控中心 | `/api/v1/monitoring/{dashboard,agents,alerts,traces,sources,...}` | `/monitoring/overview` + `host/:id` + `hosts` + `traces` + `alerts` |
| 数据源 | 监控源 + 日志源统一 | `/datasources` |
| 日志中心 | `/api/v1/logs/{sources,loki/query,es/query,queries,alerts,permissions}` | `/logs/{loki,es,library,alerts,permissions}` |
| 作业任务 | `/api/v1/jobs/{tasks,runs}` + `StartJobScheduler` cron | `/jobs` |
| AIOps 智能 | `/api/v1/aiops/{summary,insights,anomalies,clusters,detect,correlate}` | `/aiops` |
| 资源申请 | `/api/v1/tickets` + `/tickets/:id/decide` | `/request` |
| 扩展：权限管理 | `/api/v1/admin/{users,roles,...}` | `/permissions` |
| 扩展：通知渠道 | `/api/v1/notify-channels` | `/notify-channels` |
- [x] 流水线 webhook 触发（随机 token 鉴权，兼容 GitLab/Jenkins/Gitea payload，分支校验）、审批门（Tickets 多步审批）、镜像仓库集成（Harbor/ACR/TCR/DockerHub）
