# CloudManager 项目文件目录

> **最后更新**: 2026-04-01

---

## 根目录 `/bdc/cloud-manager/`

| 文件 | 说明 |
|------|------|
| `README.md` | 项目概述文档 |
| `CLAUDE.md` | Claude Code 开发指南与架构说明 |
| `ARCHITECTURE.md` | 集群架构、网络、开发进度完整文档 |
| `REGISTRY.md` | 本地容器镜像服务使用说明 |
| `Makefile` | 构建自动化脚本 |
| `docker-compose.prod.yml` | **生产环境** Docker Compose 配置 (MySQL/Redis/Backend/Frontend) |
| `docker-compose.dev.yml` | 开发环境 Docker Compose 配置 |
| `docker-deploy.sh` | Docker 部署脚本 |
| `vm-creation-flow.md` | 虚拟机创建流程文档 |
| `需求分析.md` | 项目需求分析 |
| `开发计划.md` | 开发计划 (7 个阶段) |
| `DEPLOY.md` | 部署文档 |
| `DEPLOYMENT.md` | 部署配置指南 |
| `DEVELOPMENT.md` | 开发环境搭建指南 |
| `DOCKER.md` | Docker 配置指南 |
| `deploy-status-203.md` | 203 节点部署状态 |
| `.gitignore` | Git 忽略规则 |
| `.claude/settings.local.json` | Claude Code 本地设置 |

---

## `agent/` - Cloud Agent (Go)

分布式 Agent，部署在集群每个节点上，负责本地 libvirt VM 管理和数据同步。

| 文件 | 说明 |
|------|------|
| `main.go` | 入口，启动 HTTP 服务、同步服务、选举；设置 LANG=C |
| `sync.go` | 同步服务：每 5s 向后端 POST VM+网络数据；collectNetworks() 采集 virsh 网络信息 |
| `handlers.go` | HTTP Handler：VM 定义/启停/删除/列表，VNC 代理，网络列表/创建/删除 |
| `libvirt.go` | libvirt 集成：通过 virsh 命令管理 VM |
| `vnc.go` | VNC WebSocket 代理 |
| `tls.go` | TLS 配置：加载证书、创建 HTTPS 服务器 |
| `election.go` | Consul-based Leader 选举 |
| `clock.go` | 时钟同步（Consul 协调） |
| `config.yml` | Agent 配置模板（端口/TLS/后端地址/同步 Token） |
| `Dockerfile` | Agent Docker 构建文件 |
| `go.mod` | Go 模块定义 |

---

## `backend/` - 后端 API 服务 (Go + Gin + GORM)

| 文件 | 说明 |
|------|------|
| `main.go` | **核心入口**：Gin 路由注册、中间件、后台同步任务 |
| `Dockerfile` | 后端 Docker 构建文件 |
| `go.mod` | Go 模块定义 |
| `.dockerignore` | Docker 构建忽略 |

### `backend/config/`

| 文件 | 说明 |
|------|------|
| `config.go` | 配置加载（YAML 解析，结构体定义） |
| `settings.yml` | **主配置**：MySQL/Redis/Nomad/Consul/libvirt/Agent 节点等 |
| `settings.local.yml` | 本地开发配置覆盖 |

### `backend/scripts/`

| 文件 | 说明 |
|------|------|
| `init_data.go` | 数据初始化 Go 脚本 |
| `init_data.sql` | 数据库 Schema 和初始数据 SQL |

### `backend/app/cloud/apis/` - API 控制器层

| 文件 | 说明 |
|------|------|
| `auth.go` | 认证：登录/注册/获取用户信息/修改密码 |
| `agent_sync.go` | **Agent 同步**：接收 Agent POST 的 VM+网络数据，upsert DB |
| `vm.go` | 虚拟机 CRUD + 启停/重启/控制台/快照/VNC |
| `network.go` | **网络管理**：列表/创建/删除/同步（调用 virsh 或 Agent） |
| `cluster.go` | 集群概览/节点列表/资源监控 |
| `job.go` | Nomad 作业 CRUD + 部署/启停/日志 |
| `image.go` | 镜像管理：同步/注册/上传/删除 |
| `template.go` | VM 模板 CRUD |
| `disk.go` | 磁盘管理：列表/详情/删除 |
| `port.go` | 端口转发 CRUD + 检查/可用端口 |
| `alert.go` | 告警规则 CRUD + 历史/检查 |
| `project.go` | 项目空间 CRUD + 统计 |
| `user.go` | 用户 CRUD + 密码重置 |
| `role.go` | 角色 CRUD + 权限分配 |
| `consul.go` | Consul KV 操作 |
| `vnc.go` | VNC WebSocket 代理 |

### `backend/app/cloud/dto/` - 数据传输对象

| 文件 | 说明 |
|------|------|
| `vm.go` | VM 请求/响应结构体 |
| `network.go` | **网络** DTO：列表请求/创建请求/响应 |
| `job.go` | 作业 DTO |
| `image.go` | 镜像 DTO |
| `cluster.go` | 集群 DTO |
| `alert.go` | 告警 DTO |
| `auth.go` | 认证 DTO |
| `common.go` | 通用分页/响应结构体 |
| `disk.go` | 磁盘 DTO |
| `port.go` | 端口转发 DTO |
| `project.go` | 项目 DTO |
| `role.go` | 角色 DTO |
| `user.go` | 用户 DTO |

### `backend/app/cloud/models/` - GORM 数据库模型

| 文件 | 说明 |
|------|------|
| `base.go` | 基础模型（ID/时间戳/软删除） |
| `models.go` | AllModels 注册 + AutoMigrate |
| `vm.go` | VM 模型 |
| `network.go` | **网络模型**：复合唯一索引 idx_name_node (name+node_name) |
| `job.go` | 作业模型 |
| `image.go` | 镜像模型 |
| `vm_template.go` | VM 模板模型 |
| `alert.go` | 告警模型 |
| `audit_log.go` | 审计日志模型 |
| `permission.go` | 权限模型 + **PermNetwork** 常量 |
| `port_forward.go` | 端口转发模型 |
| `project.go` | 项目模型 |
| `role.go` | 角色模型 |
| `user.go` | 用户模型 |

### `backend/app/cloud/service/` - 业务逻辑层

| 文件 | 说明 |
|------|------|
| `vm.go` | VM 服务：SyncLibvirtVMs（不覆盖状态）、CRUD |
| `vm_nomad.go` | VM-Nomad 集成 |
| `network.go` | **网络服务**：virsh 命令封装、本地/远程网络管理 |
| `nomad.go` | Nomad API 封装 |
| `agent_client.go` | **Agent 客户端**：mTLS 连接，VM/网络操作 |
| `libvirt.go` | libvirt virsh 命令封装 |
| `auth.go` | 认证服务 |
| `jwt.go` | JWT Token 管理 |
| `image.go` | 镜像服务 |
| `template.go` | 模板服务 |
| `job.go` | 作业服务 |
| `port.go` | 端口转发服务 |
| `project.go` | 项目服务 |
| `user.go` | 用户服务 |
| `alert.go` | 告警服务 |
| `consul.go` | Consul 服务集成 |
| `prometheus.go` | Prometheus 监控集成 |

### `backend/app/cloud/middleware/` - 中间件

| 文件 | 说明 |
|------|------|
| `auth.go` | JWT 认证中间件 |
| `permission.go` | RBAC 权限检查中间件 |
| `audit.go` | 审计日志中间件 |

---

## `frontend/` - 前端 SPA (Vue 2 + Element UI + Vite)

| 文件 | 说明 |
|------|------|
| `package.json` | Node.js 依赖 |
| `vite.config.js` | Vite 构建配置 |
| `index.html` | 入口 HTML |
| `nginx.conf` | Nginx 配置（SPA 路由 + API 代理） |
| `Dockerfile` | 前端 Docker 构建 |
| `README.md` | 前端文档 |
| `.dockerignore` / `.gitignore` | 忽略规则 |

### `frontend/src/`

| 文件/目录 | 说明 |
|-----------|------|
| `main.js` | 应用入口 |
| `App.vue` | 根组件 |
| `layout/Index.vue` | **布局组件**：侧边栏菜单 (含网络菜单) |
| `store/index.js` | Vuex 状态管理 |
| `styles/index.scss` | 全局样式 |
| `utils/request.js` | Axios HTTP 封装 |
| `router/index.js` | 路由主入口 |
| `router/modules/cloud.js` | **Cloud 模块路由**（含网络路由） |

### `frontend/src/api/cloud/`

| 文件 | 说明 |
|------|------|
| `index.js` | API 统一导出 |
| `auth.js` | 认证 API |
| `vm.js` | 虚拟机 API |
| `network.js` | **网络 API**：列表/详情/创建/删除/同步 |
| `cluster.js` | 集群 API |
| `job.js` | 作业 API |
| `image.js` | 镜像 API |
| `template.js` | 模板 API |
| `disk.js` | 磁盘 API |
| `port.js` | 端口转发 API |
| `project.js` | 项目 API |
| `service.js` | Consul 服务 API |
| `template.js` | 模板 API |
| `user.js` | 用户 API |
| `alert.js` | 告警 API |

### `frontend/src/views/`

| 文件/目录 | 说明 |
|-----------|------|
| `Login.vue` | 登录页 |
| `Dashboard.vue` | 控制台 |
| `404.vue` | 404 页面 |
| `cloud/VM/List.vue` | 虚拟机列表 |
| `cloud/VM/Create.vue` | 创建虚拟机 |
| `cloud/VM/Detail.vue` | 虚拟机详情 |
| `cloud/VM/Console.vue` | VNC 控制台 |
| `cloud/Network/List.vue` | **网络列表**（节点/状态筛选、同步、删除） |
| `cloud/Network/Create.vue` | **创建网络**（节点选择、子网/网关/DHCP、XML 预览） |
| `cloud/Cluster/Overview.vue` | 集群概览 |
| `cloud/Cluster/NodeList.vue` | 节点列表 |
| `cloud/Job/List.vue` | 作业列表 |
| `cloud/Job/Create.vue` | 创建作业 |
| `cloud/Job/Detail.vue` | 作业详情 |
| `cloud/Job/Logs.vue` | 作业日志 |
| `cloud/Job/Exec.vue` | 容器终端 |
| `cloud/Image/List.vue` | 镜像列表 |
| `cloud/Image/Register.vue` | 注册镜像 |
| `cloud/Template/List.vue` | 模板列表 |
| `cloud/Template/Create.vue` | 创建模板 |
| `cloud/Disk/List.vue` | 磁盘列表 |
| `cloud/Port/List.vue` | 端口转发 |
| `cloud/Alert/List.vue` | 告警规则 |
| `cloud/Alert/History.vue` | 告警历史 |
| `cloud/Notification/List.vue` | 通知渠道 |
| `cloud/Service/List.vue` | 服务发现 |
| `cloud/Project/List.vue` | 项目列表 |
| `cloud/Project/Create.vue` | 创建项目 |
| `cloud/Project/Detail.vue` | 项目详情 |
| `cloud/User/List.vue` | 用户管理 |
| `cloud/Role/List.vue` | 角色管理 |
| `cloud/Audit/List.vue` | 审计日志 |
| `cloud/Console.vue` | 通用控制台 |
| `cloud/Exec.vue` | 命令执行 |
| `cloud/Logs.vue` | 系统日志 |
| `cloud/History.vue` | 操作历史 |
| `cloud/Placeholder.vue` | 占位页 |

---

## `certs/` - TLS 证书

| 文件 | 说明 |
|------|------|
| `ca.crt` / `ca.key` / `ca.srl` | Certificate Authority |
| `backend.crt` / `backend.key` | 后端服务证书 |
| `agent.crt` / `agent.key` | Agent 服务证书 |

---

## `deploy/` - Nomad 部署文件

| 文件 | 说明 |
|------|------|
| `cloud-agent.nomad` | Agent 系统作业定义 (raw_exec, 3 节点) |
| `cloud-manager.nomad` | 后端 API 服务作业定义 |
| `certs/` | 部署用证书 |

---

## `scripts/` - 运维脚本

| 文件 | 说明 |
|------|------|
| `gen-certs.sh` | TLS 证书生成脚本 |
| `init.sql` | 数据库初始化 SQL |
| `start.sh` | 启动脚本 |
| `dev.sh` | 开发环境脚本 |
| `check-safety.sh` | 安全检查脚本 |

---

## `docs/` - 开发文档

| 文件 | 说明 |
|------|------|
| `dev-guide.md` | 开发指南 |
| `dev-notes.md` | 开发笔记 |

---

## `cloud-manager/` - 历史备份 (deploy.bak)

原始项目备份，包含 `agent.bak/`, `backend.bak/`, `frontend.bak/`, `certs.bak/`, `deploy.bak/`, `docs.bak/`, `scripts.bak/` 等。用于参考原始实现。
