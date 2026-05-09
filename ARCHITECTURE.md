# CloudManager 集群架构与环境文档

> **最后更新**: 2026-04-01
> **每次前后端重建后需同步更新本文档**

---

## 一、集群物理架构

### 1.1 节点信息

| 节点 | IP | 主机名 | 角色 | OS |
|------|-----|--------|------|-----|
| Node 1 | 10.0.0.1 | consul-node1 / nomad-node1 | Server+Client | x86_64 Linux |
| Node 2 | 10.0.0.2 | consul-node2 / nomad-node2 | Server+Client | x86_64 Linux |
| Node 3 | 10.0.0.3 | consul-node3 / nomad-node3 | Server+Client | x86_64 Linux |

- SSH 密码 (所有节点): `<your-ssh-password>`

### 1.2 存储集群 (Ceph)

| 项目 | 值 |
|------|-----|
| 版本 | Ceph (cephadm 部署) |
| OSD | 每节点 HDD + NVMe 混合存储 |
| 服务 | MON, MGR, OSD, MDS, RGW |
| Dashboard | `https://<node-ip>:8443` (admin / <your-ceph-admin-password>) |

### 1.3 本地容器镜像服务 (Docker Registry)

| 项目 | 值 |
|------|-----|
| 地址 | `https://10.0.0.1:5000` |
| 用户/密码 | `admin` / `<your-harbor-password>` |
| 数据目录 | `/opt/registry/data` (Node 1) |
| 证书目录 | `/opt/registry/certs` |
| 认证方式 | htpasswd (Basic Auth) + TLS |

---

## 二、Nomad / Consul / Vault 集群

### 2.1 版本与配置

| 组件 | 版本 | 配置路径 | 模式 |
|------|------|----------|------|
| Nomad | v1.9.6 | `/etc/nomad.d/nomad.hcl` | 3节点 Server+Client, ACL 开启 |
| Consul | v1.19.2 | `/etc/consul.d/consul.hcl` | 3节点 Server 集群, dc1 |
| Vault | v1.18.2 | `/etc/vault.d/vault.hcl` | 3节点 HA, Raft 存储 |
| nomad-driver-virt | v0.0.1-beta.1 | - | libvirt VM 驱动, 3节点 Healthy |

### 2.2 ACL / Token

| 凭证 | 值 |
|------|-----|
| Nomad Management Token | `<your-nomad-management-token>` |
| Vault Root Token | `<your-vault-root-token>` |
| Vault Unseal | 5 key / threshold 3 |

### 2.3 Nomad 作业

| Job ID | 类型 | 状态 | 说明 |
|--------|------|------|------|
| cloud-agent | system | running | 3节点 Agent (raw_exec, 端口 9190) |
| cm-vm-* | service | running/stopped | 用户创建的 VM |
| vm-rawexec-test | service | running | VM 测试作业 |

---

## 三、CloudManager 架构

### 3.1 技术栈

| 层 | 技术 |
|----|------|
| 后端 | Go 1.23 + Gin + GORM |
| 前端 | Vue 2 + Element UI + Vite |
| 数据库 | MySQL 8.0 |
| 缓存 | Redis 7 |
| 虚拟化 | libvirt/QEMU (virsh 命令行) |
| 调度 | Nomad (nomad-driver-virt) |
| 服务发现 | Consul |
| 容器 | Docker 29.3.1 |

### 3.2 Docker Compose 部署 (仅 203 节点)

| 服务 | 容器名 | 端口映射 | 说明 |
|------|--------|----------|------|
| MySQL | cloud-manager-mysql | 3306 (内部) | 数据库 |
| Redis | cloud-manager-redis | 6379 (内部) | 缓存 |
| Backend | cloud-manager-backend | **57001 → 8080** | Go API 服务 |
| Frontend | cloud-manager-frontend | **57000 → 80** | Vue SPA (Nginx) |

- Compose 文件: `/bdc/cloud-manager/docker-compose.prod.yml`
- 网络: `cloud-manager-network` (bridge)
- 数据卷: `mysql-data`, `redis-data`
- 管理员账户: `admin` / `<your-admin-password>`

### 3.3 后端配置

配置文件: `/bdc/cloud-manager/backend/config/settings.yml`

| 配置项 | 值 |
|--------|-----|
| 服务端口 | 8080 |
| MySQL | mysql:3306, root, 密码 `<your-mysql-password>`, 库 cloud_manager |
| Redis | redis:6379, 密码 `<your-redis-password>` |
| Nomad | `http://172.17.0.1:4646` (docker0 网关) |
| Consul | `172.20.0.1:8500` |
| libvirt | qemu:///system, VNC host 172.17.0.1 |
| 默认网桥 | virbr0, 192.168.122.0/24 |
| VM IP 范围 | 192.168.122.100-200 |
| VM 端口范围 | 10000-19999 |

### 3.4 Agent 配置

| 配置项 | 值 |
|--------|-----|
| 二进制路径 | `/opt/cloud-agent/cloud-agent` |
| 证书目录 | `/opt/certs/` (ca.crt, agent.crt, agent.key) |
| HTTPS 端口 | 9190 |
| 后端地址 | `http://10.0.0.1:57001` |
| 同步 Token | `<your-agent-sync-token>` |
| 同步间隔 | 5 秒 |
| Leader 选举 | Consul KV `cloud-agent/leader` |

Agent 节点配置 (settings.yml):
```
consul-node1: https://10.0.0.1:9190
consul-node2: https://10.0.0.2:9190
consul-node3: https://10.0.0.3:9190
```

---

## 四、网络架构

### 4.1 物理网络

| 网段 | 用途 | 接口 |
|------|------|------|
| 10.0.0.0/24 | 管理网络 (物理) | ens1f0np0 |
| 172.17.0.0/16 | Docker 默认网桥 | docker0 |
| 172.18-20.0.0/16 | Docker 自定义网桥 | br-* |
| 192.168.122.0/24 | libvirt NAT 虚拟机网络 | virbr0 |

### 4.2 服务端口

| 端口 | 服务 | 节点 |
|------|------|------|
| 4646 | Nomad HTTP | 所有节点 |
| 8500 | Consul HTTP | 所有节点 |
| 8200 | Vault HTTP | 所有节点 |
| 9190 | Cloud Agent (HTTPS/mTLS) | 所有节点 |
| 5000 | Docker Registry (HTTPS) | Node 1 |
| 57000 | CloudManager Frontend | Node 1 |
| 57001 | CloudManager Backend API | Node 1 |

### 4.3 虚拟机网络

- 所有 VM 通过 virbr0 (192.168.122.0/24) NAT 网桥连接
- DHCP 范围: 192.168.122.2 - 192.168.122.254
- VM IP 分配范围: 192.168.122.100 - 200
- VNC 访问通过 172.17.0.1 (docker0 网关)

---

## 五、API 路由结构

### 5.1 后端 API (Gin, 前缀 `/api/v1`)

**公开接口:**
- `POST /auth/login` - 登录
- `POST /auth/register` - 注册
- `GET /health` - 健康检查

**Agent 同步 (Token 认证):**
- `POST /agent/sync` - Agent 数据同步 (VM + 网络)

**受保护接口 (JWT 认证 + RBAC):**

| 模块 | 路由 | 权限前缀 |
|------|------|----------|
| 用户 | /users CRUD + 密码重置 | user:* |
| 角色 | /roles CRUD + 权限分配 | role:* |
| 项目 | /projects CRUD + 统计 | project:* |
| 集群 | /cluster overview, nodes, resources | cluster:* |
| 虚拟机 | /vms CRUD + start/stop/restart/console/VNC/snapshot/sync | vm:* |
| 模板 | /templates CRUD | template:* |
| 镜像 | /images sync/register/upload/delete | image:* |
| 磁盘 | /disks list/detail/delete | disk:* |
| 作业 | /jobs CRUD + deploy/start/stop/logs/exec/sync | job:* |
| 端口 | /ports CRUD + check/available/sync | port:* |
| 网络 | /networks list/create/delete/sync | network:* |
| 服务 | /services list/health (Consul) | service:* |
| KV | Consul KV CRUD | service:* |
| 告警 | /alerts rules/history/check | alert:* |

### 5.2 前端路由

| 路径 | 页面 | 权限 |
|------|------|------|
| /login | 登录 | 公开 |
| /dashboard | 控制台 | requiresAuth |
| /cloud/projects | 项目空间 | project:list:read |
| /cloud/cluster | 集群概览 | cluster:list:read |
| /cloud/vms | 虚拟机列表 | vm:list:read |
| /cloud/vms/create | 创建虚拟机 | vm:create:write |
| /cloud/vms/:id | 虚拟机详情 | vm:list:read |
| /cloud/vms/:id/console | 控制台 | vm:console:read |
| /cloud/templates | 模板 | template:list:read |
| /cloud/images | 镜像管理 | image:list:read |
| /cloud/networks | 网络列表 | network:list:read |
| /cloud/networks/create | 创建网络 | network:create:write |
| /cloud/disks | 磁盘 | disk:list:read |
| /cloud/jobs | 作业管理 | job:list:read |
| /cloud/ports | 端口转发 | port:list:read |
| /cloud/alerts | 告警 | alert:list:read |
| /cloud/services | 服务发现 | service:list:read |
| /cloud/users | 用户管理 | user:list:read |
| /cloud/roles | 角色管理 | role:list:read |
| /cloud/audit | 审计日志 | audit:list:read |

---

## 六、开发进度

### 6.1 已完成功能

| 模块 | 功能 | 状态 |
|------|------|------|
| 认证 | JWT 登录/登出, RBAC 权限控制 | ✅ |
| 用户管理 | CRUD, 密码重置, 角色分配 | ✅ |
| 角色管理 | CRUD, 权限树 | ✅ |
| 项目空间 | CRUD, 资源统计 | ✅ |
| 集群管理 | Nomad 集群概览, 节点列表, 资源监控 | ✅ |
| 虚拟机 | CRUD, 创建(ISO/镜像), 启动/停止/强制停止/重启, VNC 控制台, 快照 | ✅ |
| Agent 同步 | VM 信息同步 (不覆盖状态), 网络同步 | ✅ |
| 虚拟机模板 | CRUD | ✅ |
| 镜像管理 | 列表, 注册, 上传, 同步, 删除 | ✅ |
| 磁盘管理 | 列表, 详情, 删除 | ✅ |
| 作业管理 | CRUD, 部署, 启停, 日志, 终端, 同步 | ✅ |
| 端口转发 | CRUD, 检查, 可用端口, 同步 | ✅ |
| 网络管理 | 列表, 创建, 删除, 同步 (3 节点) | ✅ |
| 服务发现 | Consul 服务列表, 健康检查 | ✅ |
| 告警系统 | 规则 CRUD, 历史记录, 告警检查 | ✅ |
| 审计日志 | 操作记录查询 | ✅ |

### 6.2 已修复的问题

| 问题 | 修复说明 |
|------|----------|
| Agent sync 覆盖 VM 状态 | 移除 sync 中的 status 更新, 状态仅由用户操作管理 |
| SyncLibvirtVMs 覆盖状态 | 移除 libvirt 同步中的 status 字段 |
| 网络列表为空 | 修复: 不跳过 "default" 网络, 修复 virsh 中文 locale 解析 |
| 远程节点网络不同步 | 移除 Agent 选举限制, 所有 Agent 均执行 sync |
| DB uniqueIndex 冲突 | 改为复合索引 idx_name_node (name+node_name) |
| XML 属性引号解析 | virsh net-dumpxml 使用单引号, 修复解析兼容 |
| DHCP 字段为空 | 修复 gateway/netmask/DHCP 范围解析逻辑 |

### 6.3 待完善

| 项目 | 说明 |
|------|------|
| 205 节点 Docker 配置 | 需部署 Registry 证书并配置信任 |
| 前端 unhealthy | cloud-manager-frontend 容器健康检查失败 |
| JWT Secret | 仍为默认值 `change-me-in-production` |
| Agent 网络同步数据 | 部分 DHCP 字段可能仍有空值 (virsh dumpxml 解析) |

---

## 七、已修改文件清单

### 7.1 后端 (Go)

| 文件 | 修改内容 |
|------|----------|
| `backend/main.go` | 添加 NetworkController, 路由注册, 移除 vmStatus/status 变量 |
| `backend/config/settings.yml` | 添加 agent 配置 (3 节点, TLS, sync_token), node_name |
| `backend/config/settings.local.yml` | 同步 agent 配置 |
| `backend/app/cloud/apis/agent_sync.go` | 添加 Networks 同步, 修复 dhc_end 列名 |
| `backend/app/cloud/apis/network.go` | **新建** - Network CRUD API |
| `backend/app/cloud/dto/network.go` | **新建** - Network DTO |
| `backend/app/cloud/models/network.go` | **新建** - Network GORM 模型 |
| `backend/app/cloud/models/models.go` | 注册 Network 到 AllModels |
| `backend/app/cloud/models/permission.go` | 添加 PermNetworkList/Create/Delete |
| `backend/app/cloud/service/network.go` | **新建** - Network 服务 (virsh 命令) |
| `backend/app/cloud/service/agent_client.go` | 添加 CreateNetwork/DeleteNetwork/ListNetworks |
| `backend/app/cloud/service/vm.go` | SyncLibvirtVMs 移除 status 更新 |

### 7.2 Agent (Go)

| 文件 | 修改内容 |
|------|----------|
| `agent/main.go` | 添加 LANG=C, LC_ALL=C 环境变量 |
| `agent/sync.go` | 添加 collectNetworks(), 修复 XML 引号解析, 移除选举限制 |
| `agent/handlers.go` | 添加 NetworkList/Create/Delete handlers, 修复 XML 引号解析 |
| `agent/election.go` | 不再限制非 leader 同步 |

### 7.3 前端 (Vue)

| 文件 | 修改内容 |
|------|----------|
| `frontend/src/api/cloud/network.js` | **新建** - Network API 调用 |
| `frontend/src/api/cloud/index.js` | 导出 network API |
| `frontend/src/views/cloud/Network/List.vue` | **新建** - 网络列表页 |
| `frontend/src/views/cloud/Network/Create.vue` | **新建** - 创建网络页 |
| `frontend/src/router/modules/cloud.js` | 添加网络路由 |
| `frontend/src/layout/Index.vue` | 添加网络菜单 |

---

## 八、Agent 部署更新流程

### 8.1 构建 Agent

```bash
# AMD64 (当前集群架构)
docker run --rm -v /bdc/cloud-manager/agent:/src -w /src \
  -e GOPROXY=https://goproxy.cn,direct \
  golang:1.23-alpine \
  sh -c 'GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build -o cloud-agent-amd64 .'
```

### 8.2 部署到节点

```bash
# 方式 1: 通过 Nomad (推荐)
nomad job stop cloud-agent
# 将新二进制复制到每个节点 /opt/cloud-agent/cloud-agent
nomad job run /bdc/cloud-manager/deploy/cloud-agent.nomad

# 方式 2: 手动逐节点更新
for node in 203 204 205; do
  sshpass -p '<your-ssh-password>' scp cloud-agent-amd64 root@10.0.0.$node:/tmp/cloud-agent-new
  sshpass -p '<your-ssh-password>' ssh root@10.0.0.$node \
    "pkill cloud-agent; sleep 1; mv /tmp/cloud-agent-new /opt/cloud-agent/cloud-agent; chmod +x /opt/cloud-agent/cloud-agent"
done
nomad job run /bdc/cloud-manager/deploy/cloud-agent.nomad
```

### 8.3 重建后端

```bash
cd /bdc/cloud-manager
docker compose -f docker-compose.prod.yml build backend
docker compose -f docker-compose.prod.yml up -d backend
```

### 8.4 重建前端

```bash
cd /bdc/cloud-manager
docker compose -f docker-compose.prod.yml build frontend
docker compose -f docker-compose.prod.yml up -d frontend
```

### 8.5 数据库迁移

GORM AutoMigrate 自动处理。如遇索引冲突需手动:

```bash
docker exec cloud-manager-mysql mysql -uroot -p'<your-mysql-password>' cloud_manager
ALTER TABLE cloud_networks DROP INDEX idx_cloud_networks_name;
ALTER TABLE cloud_networks DROP INDEX idx_name_node, ADD UNIQUE INDEX idx_name_node (name, node_name);
```

---

## 九、204 节点 Docker 环境

| 项目 | 值 |
|------|-----|
| Docker | 29.3.1 |
| Compose | v5.1.1 |
| Registry Mirror | `https://10.0.0.1:5000` |
| 证书 | 已部署至 `/etc/docker/certs.d/10.0.0.1:5000/` |
| 登录状态 | admin 已登录 |

---

## 十、重要注意事项

1. **VM 状态管理**: Agent sync 只同步 VM 信息 (IP/CPU/内存/节点), **不覆盖 VM 状态**。状态由用户操作 (start/stop/force-stop) 管理。
2. **网络同步**: 所有 3 个 Agent 每 5 秒同步网络数据到后端。
3. **证书**: Agent mTLS 证书位于各节点 `/opt/certs/`，后端证书位于容器 `/app/certs/`。
4. **Locale**: Agent 启动时强制 `LANG=C` 确保 virsh 输出为英文。
5. **前端 API 路径**: 网络接口为 `/api/v1/networks` (非 `/api/v1/cloud/networks`)。
