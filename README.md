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
- [ ] 数据库实例、K8s 集群同步
- [ ] Web Terminal（服务器 SSH + 容器 exec）
- [ ] 自研流水线引擎 + GitLab CI/Jenkins/ArgoCD 对接
- [ ] LDAP / OAuth / 钉钉扫码登录
- [ ] Web 前端
