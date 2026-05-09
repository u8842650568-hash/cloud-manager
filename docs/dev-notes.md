# CloudManager 开发笔记

> 最后更新: 2026-03-30

## 项目概述

BDC 云管理平台，集成 Nomad 集群、libvirt 虚拟机、Docker 容器和 Consul 服务发现。
部署为 Docker Compose 容器组，运行在 3 节点 x86_64 openEuler 24.03 集群上。

## 集群环境

### 节点信息
| 节点 | IP | CPU/内存 | 磁盘 | 角色 |
|------|-----|----------|------|------|
| nomad-server-node1 | 10.0.0.1 | 332核/754G | 462G (已用33G) | Nomad Server+Client |
| nomad-server-node2 | 10.0.0.2 | 332核/754G | 462G (已用389G 89%) | Nomad Server+Client |
| nomad-server-node3 | 10.0.0.3 | 332核/754G | 462G (已用26G) | Nomad Server+Client |

- Nomad Datacenter: `wskj1`（非默认 dc1）
- 所有 VM 当前集中在 Node 2 节点
- **无 Ceph/共享存储**，全部使用本地 ext4 文件系统

### 服务端口
| 服务 | 端口 |
|------|------|
| CloudManager Backend | 17002 |
| CloudManager Frontend (Nginx) | 17003 |
| MySQL | 17000 |
| Redis | 17001 |
| phpMyAdmin | 17004 |
| Nomad | 4646 (172.17.0.1) |
| Cloud Agent (Nomad system job) | 9190 |
| Docker Registry (Node 2) | 5000 |

### 访问地址
- 前端: http://<your-public-ip>:17003
- 后端 API: http://<your-public-ip>:17002
- Nomad: http://172.17.0.1:4646

## 技术栈
- 后端: Go + Gin + GORM
- 前端: Vue 2 + Element UI + Vite
- 数据库: MySQL 8.0
- 集群: Nomad (datacenter: wskj1)
- Agent: 独立 Go 服务 (cloud-agent)

## 重要配置

### 数据库
- 地址: cloud-manager-mysql:3306 (容器内)
- 数据库: `cloud_manager`
- 用户/密码: `root` / `<your-mysql-password>`

### 管理员
- 用户名: `admin`
- 密码: `<your-admin-password>`

### Nomad
- 地址: `http://172.17.0.1:4646`
- Datacenter: `wskj1`

### QEMU/KVM
- 模拟器: `/usr/libexec/qemu-kvm` (qemu-system-x86_64)
- 机型: `pc-i440fx-8.2`

## 架构设计

### 多节点 Agent 架构

```
浏览器 → CloudManager Backend (:17002)
              │    (中心 API + 数据库 + WebUI)
              │
    ┌─────────┼──────────┐
    ▼         ▼          ▼
 Agent-Node1  Agent-Node2  Agent-Node3
 (:9190)     (:9190)     (:9190)
 virsh       virsh       virsh
 libvirt     libvirt     libvirt
```

- Agent 作为 Nomad system job 部署到每个节点
- 通过 mTLS 双向证书认证与后端通信
- 后端根据 `node_name` 路由操作（本地 libvirt vs 远程 Agent）
- VNC 代理: Browser WS → Backend WS → Agent WS → VNC TCP

### VM 创建流程 (Nomad 调度)

```
用户创建 VM → Backend 构建 Nomad Job → 提交到 Nomad →
Nomad 调度到节点 → prepare-vm (prestart: 创建磁盘/cloud-init) →
start-vm (main: 定义+启动 libvirt VM, keep-alive) →
vm-health-check (poststart sidecar: 监控 VM 状态)
→ Backend 轮询 allocation 状态 → 更新 VM 状态为 created/error
```

关键文件:
- `backend/app/cloud/service/vm_nomad.go` — Nomad Job 构建器
- `backend/app/cloud/service/vm.go` — VM 服务（Create 重写为 Nomad 调度）
- `backend/main.go` — 调度状态检查 goroutine (30s 轮询)
- `frontend/src/views/cloud/VM/Create.vue` — 首选节点选择器

### VM 生命周期

```
Created → Running ↔ Stopped
              ↓
         User Delete → "pending_delete" status
              ↓
         3-hour cooling period (restorable)
              ↓
         Background task cleanup → Disk deleted
```

新增 `scheduling` 状态: VM 创建请求提交到 Nomad 后，30s 轮询 allocation 状态

## 关键文件索引

### 后端 (`backend/`)
```
app/cloud/
├── apis/
│   ├── vm.go          — VM 控制器
│   ├── vnc.go         — VNC WebSocket 代理
│   └── cluster.go     — 集群/节点 API
├── models/
│   ├── vm.go          — VM 模型 (含 NomadJobID, VMStatusScheduling)
│   └── ...
├── service/
│   ├── vm.go          — VM 服务 (创建/删除/同步)
│   ├── vm_nomad.go    — Nomad Job 构建器 (三任务模式)
│   ├── nomad.go       — Nomad 服务封装
│   ├── libvirt.go     — 本地 libvirt 操作
│   └── agent_client.go — Agent mTLS HTTP 客户端
├── dto/
│   └── vm.go          — 请求/响应 DTO
└── router/
    └── cloud.go       — 路由注册

config/
├── config.go          — 配置结构体
└── settings.yml       — 配置文件 (含 agent 节点列表)
```

### Agent (`agent/`)
```
agent/
├── main.go            — Agent 入口, 配置加载, mTLS
├── handlers.go        — HTTP handlers
├── libvirt.go         — virsh 命令封装
├── tls.go             — TLS 配置
├── go.mod / go.sum    — 独立 Go module
├── Dockerfile         — 多阶段构建
└── config.yml         — 配置模板
```

### 前端 (`frontend/`)
```
src/
├── api/cloud/
│   ├── vm.js          — VM API
│   ├── cluster.js     — 集群 API (getNodeList)
│   └── ...
├── views/cloud/VM/
│   ├── Create.vue     — 创建 VM (含首选节点选择器)
│   ├── List.vue       — VM 列表 (含 scheduling 状态)
│   ├── Detail.vue     — VM 详情 (含 Nomad Job ID 显示)
│   └── Console.vue    — VNC 控制台
└── utils/
    └── request.js     — Axios 拦截器 (自动解包 {code,data})
```

### 部署 (`deploy/`)
```
deploy/
├── cloud-agent.nomad  — Agent Nomad system job (端口 9190, DC: wskj1)
└── certs/             — Agent 证书
certs/                 — 全部证书 (ca, backend, agent)
```

## mTLS 证书

- CA: `certs/ca.crt` + `ca.key`
- 后端客户端: `certs/backend.crt` + `backend.key`
- Agent 服务端+客户端: `certs/agent.crt` + `agent.key`
- 各节点部署路径: `/opt/certs/`
- 生成脚本: `scripts/gen-certs.sh`

## 部署命令速查

```bash
# 后端构建部署
cd /bdc/cloud-manager && docker compose -f docker-compose.prod.yml build backend
docker compose -f docker-compose.prod.yml up -d backend

# 前端构建部署
docker compose -f docker-compose.prod.yml build frontend
docker compose -f docker-compose.prod.yml up -d frontend

# Agent 镜像构建 + 分发
cd /bdc/cloud-manager/agent && docker build -t cloud-agent:latest .
docker save cloud-agent:latest | gzip > /tmp/cloud-agent.tar.gz
# 推送到本地 registry
docker tag cloud-agent:latest localhost:5000/cloud-agent:latest
docker push localhost:5000/cloud-agent:latest
# 在各节点拉取
for ip in 10.0.0.1 10.0.0.2 10.0.0.3; do
  ssh $ip "docker pull <your-registry-ip>:5000/cloud-agent:latest"
done

# Nomad Agent 部署
nomad job run deploy/cloud-agent.nomad

# 证书分发
for ip in 10.0.0.1 10.0.0.2 10.0.0.3; do
  ssh $ip "mkdir -p /opt/certs"
  scp certs/ca.crt certs/agent.crt certs/agent.key $ip:/opt/certs/
done
```

## 已知问题与注意事项

1. **MySQL 密码**: 在 `docker-compose.prod.yml` 和 `settings.yml` 中配置，确保两处一致
2. **disk_size 单位**: MB（前端发 GB，后端 Create 需乘 1024）
3. **后端重启后 cloud_jobs 表数据丢失**: 启动时自动同步 Nomad 作业
4. **Node 2 磁盘已用 89%**: 后续 VM 应优先调度到 Node 1/Node 3
5. **Agent 端口冲突**: 确保端口不与其他服务冲突
6. **Nomad Docker driver**: 默认尝试从 Docker Hub 拉取镜像，需使用本地 registry
7. **前端响应拦截器**: `request.js` 自动解包 `{code:200, data:...}` → 返回 `data`，API 调用直接拿到 data
8. **Agent Nomad job datacenter**: 必须用 `wskj1`，不是默认的 `dc1`
9. **Agent 节点名**: 返回 `localhost.localdomain`（需要修复，应使用 hostname）

## cloud-init 实现细节
- ISO 路径: `/var/lib/libvirt/images/cloud-init-<libvirtName>.iso`
- 工具: genisoimage 生成 cidata ISO
- 密码哈希: python3 crypt 模块 ($6$ SHA-512)
- user-data: hostname, 用户密码, DHCP 网络, 安装 qemu-guest-agent

## 存储现状
- **全部 VM 使用本地存储** (`/var/lib/libvirt/images/`)
- 无 Ceph、NFS 等共享存储
- VM 绑定在创建节点上，无法跨节点迁移
- 节点宕机 = VM 不可用

## 相关文档
- 需求文档: `/bdc/cloud-manager/需求分析.md`
- 开发计划: `/bdc/cloud-manager/开发计划.md`
