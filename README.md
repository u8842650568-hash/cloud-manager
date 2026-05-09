# CloudManager - 云虚拟机管理平台

基于 Nomad 集群的统一云虚拟机管理平台，运行在 x86_64 openEuler 24.03 三节点集群上。

## 架构概览

```
┌─────────────────────────────────────────────────────────┐
│                    用户浏览器                             │
│              http://10.0.0.1:57000                        │
└──────────────────────┬──────────────────────────────────┘
                       │
┌──────────────────────▼──────────────────────────────────┐
│              Nginx (前端静态资源 + 反向代理)               │
│              :57000 → :57001/api                         │
└──────────────────────┬──────────────────────────────────┘
                       │
┌──────────────────────▼──────────────────────────────────┐
│              Backend (Go + Gin + GORM)                   │
│              :57001  JWT认证 + REST API                   │
│              MySQL + Redis                               │
└───────┬──────────┬──────────┬───────────────────────────┘
        │          │          │
   ┌────▼───┐ ┌───▼────┐ ┌──▼─────┐
   │ Nomad  │ │ Agent  │ │ Ceph   │
   │ API    │ │ (mTLS) │ │ RBD    │
   │ :4646  │ │ :9190  │ │        │
   └────────┘ └───┬────┘ └────────┘
                 │
        ┌────────┼────────┐
        ▼        ▼        ▼
   Node 1     Node 2     Node 3
   (libvirt)  (libvirt)  (libvirt)
```

**三节点集群**: 3 节点高可用集群 (x86_64 Linux)

## 技术栈

| 组件 | 技术 | 说明 |
|------|------|------|
| 后端 | Go 1.23 + Gin + GORM | REST API, JWT 认证 |
| 前端 | Vue 3 + Element Plus | SPA, Vite 构建 |
| Agent | Go 1.23 | 宿主机代理, mTLS 双向认证 |
| 数据库 | MySQL 8.0 | Docker 容器 |
| 缓存 | Redis | 会话/锁 |
| 虚拟化 | libvirt + QEMU (x86_64) | virsh 命令行 |
| 容器编排 | HashiCorp Nomad | raw_exec + docker |
| 存储 | Ceph | RBD 块存储 |
| 服务发现 | Consul | 节点注册/Leader 选举 |

## 目录结构

```
cloud-manager/
├── backend/                 # Go 后端
│   ├── app/cloud/
│   │   ├── apis/           # API handlers (18 个模块)
│   │   ├── service/        # 业务逻辑 (20 个模块)
│   │   ├── models/         # GORM 数据模型 (16 个)
│   │   └── dto/            # 请求/响应结构
│   ├── config/             # 配置文件
│   └── Dockerfile
├── frontend/                # Vue 3 前端
│   ├── src/
│   │   ├── api/cloud/      # API 请求方法
│   │   ├── views/cloud/    # 页面组件 (62 个文件)
│   │   ├── store/          # 状态管理
│   │   ├── router/         # 路由配置
│   │   └── layout/         # 布局组件
│   ├── nginx.conf          # Nginx 配置 (含 WebSocket 代理)
│   └── Dockerfile
├── agent/                   # 宿主机 Agent
│   ├── main.go             # 入口 + HTTP 路由
│   ├── handlers.go         # 请求处理器 (VM/磁盘/网络/镜像/快照)
│   ├── libvirt.go          # libvirt virsh 封装
│   ├── image.go            # 镜像操作 (flatten/export/import/clean)
│   ├── sync.go             # 状态同步 (5s 周期)
│   ├── election.go         # Consul Leader 选举
│   ├── vnc.go              # VNC WebSocket 代理
│   └── config.yml          # Agent 配置模板
├── deploy/                  # Nomad 部署文件
│   ├── cloud-manager.nomad # 后端+前端 Nomad Job
│   └── cloud-agent.nomad   # Agent Nomad Job
├── scripts/                 # 工具脚本
│   ├── init.sql            # 数据库初始化
│   └── gen-certs.sh        # TLS 证书生成
├── docker-compose.prod.yml  # 生产环境 Docker Compose
└── Makefile                 # 构建命令
```

## 核心功能

### 虚拟机管理
- 创建/启动/停止/强制停止/重启/删除
- 软关机 (ACPI/APIC 支持)
- VNC 控制台 (noVNC WebSocket)
- 快照管理 (Ceph RBD + 本地 qcow2)
- 热插拔磁盘
- 磁盘扩容
- 制作镜像 (flatten → 清理个人化数据 → Ceph RBD 导入)
- DHCP MAC 绑定 (固定 IP)
- 端口转发 (iptables DNAT, 自动 IP 变化同步)

### 镜像管理
- 从 VM 制作镜像 (Ceph RBD 或本地存储)
- 个人化数据清理 (bash history, machine-id, SSH keys 等)
- 零块压缩 (dd 清零未使用空间)
- Ceph RBD protected snapshot (COW 克隆)
- 多节点分发 (SCP)

### 网络管理
- libvirt 桥接网络 (virbr0, virbr-subnet-01, virbr-subnet-02)
- DHCP 范围管理
- DHCP MAC→IP 绑定 (virsh net-update)
- 端口转发 (iptables DNAT)

### 集群管理
- Nomad 节点状态监控
- Consul 服务发现
- 资源使用统计
- Job 管理

### 其他
- 项目空间 (资源隔离)
- 规格管理 (CPU/内存组合)
- RBAC 权限控制
- 审计日志
- 告警管理
- QEMU Guest Agent 命令执行

## 数据模型

| 模型 | 说明 |
|------|------|
| VM | 虚拟机 (状态机: created→running↔stopped→pending_delete→deleted) |
| Image | 镜像 (本地 qcow2 + Ceph RBD) |
| Network | 网络 (libvirt bridge) |
| PortForward | 端口转发 (iptables DNAT) |
| Project | 项目空间 |
| Flavor | 规格配置 |
| User/Role/Permission | 用户/角色/权限 |
| AuditLog | 审计日志 |
| Alert/AlertRule/AlertChannel | 告警规则/通道 |
| Job/NomadJobDescription | Nomad Job |
| Disk/VMTemplate/VMTemplateVersion | 磁盘/模板 |

## API 端点

| 模块 | 前缀 | 说明 |
|------|------|------|
| 认证 | `/api/v1/auth` | 登录/JWT |
| 虚拟机 | `/api/v1/vms` | CRUD + 快照/镜像/控制台 |
| 镜像 | `/api/v1/images` | 镜像列表/删除 |
| 网络 | `/api/v1/networks` | 网络管理 |
| 端口转发 | `/api/v1/port-forwards` | DNAT 规则 |
| 项目 | `/api/v1/projects` | 项目空间 |
| 规格 | `/api/v1/flavors` | 规格配置 |
| 集群 | `/api/v1/cluster` | 节点状态 |
| Nomad | `/api/v1/nomad` | Job 管理 |
| 用户 | `/api/v1/users` | 用户管理 |
| 角色 | `/api/v1/roles` | 角色管理 |
| 告警 | `/api/v1/alerts` | 告警管理 |
| Agent | `/api/v1/agent` | Agent 同步 (mTLS) |

## Agent API

Agent 运行在每个宿主节点上 (端口 9190, mTLS 双向认证):

| 端点 | 说明 |
|------|------|
| `/vm/define` | 定义 VM |
| `/vm/start` `/vm/stop` `/vm/force-stop` | VM 生命周期 |
| `/vm/list` `/vm/info` `/vm/ip` | VM 信息 |
| `/vm/snapshot/*` | 快照管理 |
| `/vm/rbd-snapshot/*` | Ceph RBD 快照 |
| `/vm/local-snapshot/*` | 本地快照到 Ceph 备份 |
| `/vm/guest-exec` | QEMU Guest Agent 命令执行 |
| `/vm/vnc/stream` | VNC WebSocket 流 |
| `/disk/*` | 磁盘操作 (创建/删除/热插拔/扩容/RBD) |
| `/network/*` | 网络管理 |
| `/network/dhcp-host/add` `/remove` | DHCP MAC 绑定 |
| `/image/*` | 镜像操作 (flatten/export/import/clean/distribute) |
| `/port/forward/add` `/remove` | iptables DNAT |
| `/cloud-init/generate` | Cloud-init ISO |

## 构建部署

### 后端
```bash
cd /bdc/cloud-manager
docker compose -f docker-compose.prod.yml build backend --no-cache
docker compose -f docker-compose.prod.yml up -d backend
```

### 前端
```bash
docker compose -f docker-compose.prod.yml build frontend --no-cache
docker compose -f docker-compose.prod.yml up -d frontend
```

### Agent (3 节点滚动更新)
```bash
cd /bdc/cloud-manager/agent
docker run --rm -v $(pwd):/src -w /src \
  -e GOPROXY=https://goproxy.cn,direct golang:1.23 \
  go build -o cloud-agent .

for node in 10.0.0.1 10.0.0.2 10.0.0.3; do
  sshpass -p '<your-ssh-password>' scp -o StrictHostKeyChecking=no cloud-agent root@$node:/tmp/cloud-agent-new
  sshpass -p '<your-ssh-password>' ssh -o StrictHostKeyChecking=no root@$node \
    'pkill cloud-agent 2>/dev/null; sleep 1; cp /tmp/cloud-agent-new /opt/cloud-agent/cloud-agent; chmod +x /opt/cloud-agent/cloud-agent; rm /tmp/cloud-agent-new'
done
```

## 关键设计决策

1. **Agent 模式**: libvirt 操作通过宿主机 Agent 执行（非容器内），Agent 有完整的 virsh/qemu/rbd/mount 权限
2. **mTLS 安全**: Backend ↔ Agent 通过双向 TLS 认证通信
3. **iptables 端口转发**: 使用 PREROUTING DNAT，共享 iptables-nft 子系统
4. **Ceph RBD 存储**: VM 系统盘支持 Ceph RBD，通过 protected snapshot 实现 COW 克隆
5. **DHCP MAC 绑定**: VM 创建时通过 `virsh net-update` 添加固定 IP 绑定
6. **VM 状态机**: created → running ↔ stopped → pending_delete (3小时冷却期) → deleted
7. **Nomad 调度**: VM 通过 Nomad raw_exec job 调度，支持指定节点

## 代码统计

| 模块 | 文件数 | 代码行数 |
|------|--------|---------|
| Backend (Go) | 67 | ~16,000 |
| Agent (Go) | 10 | ~3,300 |
| Frontend (Vue/JS) | 62 | ~11,800 |
| **总计** | **139** | **~31,100** |

---

*最后更新: 2026-04-09*
