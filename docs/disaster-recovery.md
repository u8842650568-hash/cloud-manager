# 故障恢复（冷迁移）

## 概述

故障恢复功能将已停止的虚拟机从源节点迁移到目标节点，实现跨节点的容灾切换。支持两种存储类型，处理逻辑不同。

**前置条件**：
- VM 状态为 `stopped` / `error` / `created`
- 目标节点必须与源节点不同
- 目标节点资源充足（CPU、内存）

## 数据安全

| 存储类型 | 恢复后数据 | 说明 |
|----------|-----------|------|
| Ceph RBD | **不丢失** | 同一块 RBD 磁盘在另一个节点启动，磁盘内容不做任何修改或回滚 |
| 本地存储 | **快照之后的数据会丢失** | 恢复的是快照时刻的磁盘状态，快照创建之后到停机之间产生的数据变更不会被保留 |

```
本地存储时间线：
────────────────────────────────────────────────→
  创建VM     创建快照      写入新文件     停机    恢复
     │           │            │           │       │
     │    数据A    │    数据A+B   │    数据A+B  │  数据A ✓
     │           │            │           │     数据B ✗
     │           │←── 恢复到这个时刻 ──→│       │
```

这也是为什么本地存储要求**先创建快照**才能恢复——没有快照就没有可恢复的数据，直接报错拒绝。

## 两种分支

| | Ceph RBD 虚机 | 本地存储虚机 |
|---|---|---|
| 本质 | 冷迁移（共享存储直接切换节点） | 快照恢复 + 冷迁移（通过 Ceph 备份中转） |
| 快照 | 不需要 | **必须**有 |
| 存储类型 | 恢复后不变（ceph-rbd） | 恢复后变更（local → ceph-rbd） |
| libvirtName | 保持不变 | 重新生成 |

---

## 分支一：Ceph RBD 虚机

### 输入

| 参数 | 必选 | 说明 |
|------|------|------|
| 目标节点 | 是 | 不同于源节点 |
| 目标网络 | 否 | 不选则沿用原网络 |
| 快照 | 不适用 | Ceph 共享存储无需快照 |

### 流程

```
用户发起故障恢复
  │
  ├─ 状态检查（stopped/error/created）
  ├─ 节点检查（不能同节点）
  ├─ 资源检查（CPU/内存）
  │
  ├─ 复用原有 RBD 磁盘（rbdpool/libvirt-xxx）
  │  └─ libvirtName 不变
  │  └─ isRestart = true（跳过磁盘创建）
  │
  ├─ 确定目标网络
  │  ├─ 用户指定 → 查 DB 获取 bridge/subnet/gateway
  │  └─ 未指定 → 沿用 VM 原网络
  │
  ├─ 跨网络检测
  │  ├─ 同网络 → 无额外操作
  │  └─ 跨网络 → 见「跨网络 cloud-init 重配」章节
  │
  ├─ 构建 Nomad Job（SkipDiskCreate=true）
  │  ├─ prepare-vm task：跳过磁盘创建
  │  ├─ [跨网络] 清理磁盘内 cloud-init 状态 + 生成 cloud-init ISO
  │  └─ start-vm task：virsh define + start
  │
  ├─ 清理源节点旧 VM 定义
  └─ 更新 DB（node_name）
```

### 恢复后状态

- `storage_type`: ceph-rbd（不变）
- `disk_path`: rbdpool/libvirt-xxx（不变）
- `node_name`: 目标节点
- `libvirt_name`: 不变

---

## 分支二：本地存储虚机

### 输入

| 参数 | 必选 | 说明 |
|------|------|------|
| 目标节点 | 是 | 不同于源节点 |
| 目标网络 | 否 | 不选则沿用原网络 |
| 快照 | **是** | 必须先创建快照 |

### 流程

```
用户发起故障恢复
  │
  ├─ 状态检查（stopped/error/created）
  ├─ 节点检查（不能同节点）
  ├─ 资源检查（CPU/内存）
  ├─ 快照检查（本地存储必须有快照）
  │
  ├─ 生成新 libvirtName（cm-xxx-{timestamp}）
  │
  ├─ 快照恢复：rbd mv 将 Ceph 快照转为新 RBD 镜像
  │  ├─ 系统盘：rbdpool/snap-xxx → rbdpool/libvirt-cm-xxx-{timestamp}
  │  └─ 数据盘：rbdpool/snap-xxx-vdb → rbdpool/libvirt-cm-xxx-{timestamp}-vdb
  │
  ├─ 确定目标网络（同分支一）
  ├─ 跨网络检测（同分支一）
  │
  ├─ 构建 Nomad Job（SkipDiskCreate=true）
  │  ├─ prepare-vm task：跳过磁盘创建
  │  ├─ [跨网络] 清理磁盘内 cloud-init 状态 + 生成 cloud-init ISO
  │  └─ start-vm task：virsh define + start
  │
  ├─ 清理源节点
  │  ├─ undefine 旧 VM 定义
  │  └─ 异步删除旧 .img 磁盘文件（系统盘 + 数据盘）
  └─ 更新 DB（node_name, libvirt_name, disk_path, storage_type=ceph-rbd）
```

### 恢复后状态

- `storage_type`: **ceph-rbd**（从 local 变更）
- `disk_path`: rbdpool/libvirt-cm-xxx-{timestamp}（从本地路径变更为 RBD 路径）
- `node_name`: 目标节点
- `libvirt_name`: 新值 cm-xxx-{timestamp}

### 旧磁盘清理

源节点上的本地磁盘文件（系统盘 `.img` + 数据盘 `.img`）会在恢复成功后**异步删除**，不会阻塞恢复流程。如果删除失败仅打印 Warning 日志，不影响 VM 运行。

---

## 跨网络 cloud-init 重配

当目标网络与源网络不同时（如 subnet-02 → default），需要通过 cloud-init 重新配置 VM 内部网络。

### 触发条件

```
目标网络 ≠ 源网络
且 MAC 地址不为空
```

### 实现方式

通过 NoCloud datasource 的 cloud-init ISO（3 个文件）：

**meta-data**：
```yaml
instance-id: recovery-cm-xxx-{timestamp}   # 新 ID 触发 cloud-init 重跑
local-hostname: cm-xxx-xxx
```

**user-data**（仅 hostname，不改密码、不装软件、不重启）：
```yaml
#cloud-config
hostname: cm-xxx-xxx
final_message: "Cloud-init completed at $TIMESTAMP"
```

**network-config**（v2 netplan，按 MAC 地址匹配 DHCP）：
```yaml
network:
  version: 2
  ethernets:
    match:
      macaddress: '52:54:00:xx:xx:xx'
    dhcp4: true
    dhcp6: false
```

### cloud-init 状态清理

快照保留了完整磁盘状态（包括 `/var/lib/cloud/instances/` 中的旧实例标记），需要清理后 cloud-init 才会重新运行。

在 Nomad prepare-vm task 中，VM 启动前执行：

```bash
RBD_DEV=$(rbd map "$DISK_PATH") && {
    virt-customize -a "$RBD_DEV" --run-command 'rm -rf /var/lib/cloud/instances/*'
    rbd unmap "$RBD_DEV"
}
```

- 仅删除 `/var/lib/cloud/instances/`（cloud-init 实例缓存）
- 不影响用户数据、密码、SSH 密钥
- `virt-customize` 失败不阻塞恢复流程（打印 Warning 继续）

### DHCP 静态绑定

如果目标网络不是 `virbr0`（default），会在目标节点通过 agent 添加 DHCP 静态绑定（MAC → 原始 IP），确保 VM 获取到与恢复前相同的 IP。

---

## 两种分支对比

| 对比项 | Ceph RBD 虚机 | 本地存储虚机 |
|--------|---------------|-------------|
| 快照要求 | 不需要 | 必须有 |
| 磁盘操作 | 无（复用原 RBD） | rbd mv 快照→新 RBD |
| libvirtName | 不变 | 重新生成 |
| 存储类型 | 不变（ceph-rbd） | 变更（local → ceph-rbd） |
| 数据盘 | 复用原 RBD 路径 | 从快照恢复为新 RBD |
| 旧节点清理 | 仅 undefine VM | undefine VM + 删除旧 .img |
| 跨网络支持 | 支持 | 支持 |
| cloud-init 状态清理 | 支持（通过 rbd map） | 支持（通过 rbd map） |

---

## API

### 获取恢复选项

```
GET /api/v1/vms/:id/recovery-options
```

返回：
- `eligible`: 是否可恢复
- `snapshots`: 可用快照列表（仅本地存储）
- `original_network`: 原始网络名称（用于前端跨网络提示）
- `nodes`: 可用目标节点及其网络列表

### 执行故障恢复

```
POST /api/v1/vms/:id/disaster-recover
```

请求体：
```json
{
  "target_node": "nomad-205",
  "target_network": "subnet-02",   // 可选
  "snapshot_id": 42,               // 本地存储必选
  "root_password": "xxx"            // 可选
}
```

---

## 相关代码

| 文件 | 说明 |
|------|------|
| `backend/app/cloud/service/vm.go` | `DisasterRecover()` 主逻辑（~L2532-2840） |
| `backend/app/cloud/service/vm_nomad.go` | `buildPrepareVMTask()` prepare task 脚本生成 |
| `backend/app/cloud/service/vm_nomad.go` | `buildStartVMTask()` start task 脚本生成 |
| `backend/app/cloud/dto/vm.go` | `DisasterRecoverRequest` / `RecoveryOptionsResponse` |
| `frontend/src/views/cloud/VM/Detail.vue` | 恢复对话框 UI（快照选择、节点选择、网络选择、跨网络提示） |
