# CloudManager 虚拟机创建流程文档

> 通过提交 Nomad Job 创建虚拟机的完整流程、参数、逻辑说明

## 总览

```
前端表单 → API Controller → VMService.Create() → BuildVMJob() → NomadService.RegisterJob()
                                                                            ↓
                                                              Nomad 调度到计算节点执行
                                                                            ↓
                                                    prepare-vm → start-vm → vm-health-check
                                                         ↓           ↓
                                                    创建磁盘/ISO   virsh define & start
```

---

## 1. 前端表单参数

**来源文件:** `frontend/src/views/cloud/VM/Create.vue`

### 表单字段

| 字段 | 类型 | 必填 | 默认值 | 说明 |
|------|------|------|--------|------|
| `name` | string | 是 | - | VM 名称，2-64 字符 |
| `project_id` | number | 是 | - | 所属项目空间 |
| `hostname` | string | 否 | 自动生成 | VM 主机名 |
| `node_name` | string | 否 | 自动调度 | 指定目标节点 |
| `template_id` | number | 三选一 | - | 使用模板创建 |
| `image_id` | number | 三选一 | - | 使用基础镜像创建 |
| `cpu` | number | 是 | 2 | CPU 核数 (1-128) |
| `memory` | number | 是 | 2048 | 内存 (MB)，前端可切换单位为 GB |
| `disk_size` | number | 是 | 50 | 系统盘大小 (GB，10-1000) |
| `network_mode` | string | 是 | bridge | 网络模式: bridge/nat/isolated |
| `bridge` | string | 条件 | virbr0 | 桥接设备名（bridge 模式必填） |
| `uefi_enabled` | boolean | 是 | true | UEFI 启用（ARM64 必须开启） |
| `root_password` | string | 是 | - | Root 密码 (6-64 字符) |
| `user_name` | string | 否 | - | 额外用户名 |
| `user_password` | string | 条件 | - | 额外用户密码（有 user_name 时必填） |

### 数据盘参数

最多支持 **3 块**数据盘：

| 字段 | 类型 | 说明 |
|------|------|------|
| `data_disks[].size_gb` | number | 数据盘大小 (GB，10-4000) |
| `data_disks[].auto_mount` | boolean | 是否自动挂载到 /mnt/data{N} |

### 前端 API 调用

```javascript
POST /api/v1/vms
Content-Type: application/json

{
  "name": "my-vm",
  "project_id": 1,
  "hostname": "my-host",
  "node_name": "nomad-server-88-3",    // 可选
  "image_id": 1,                        // 三选一
  "cpu": 4,
  "memory": 4096,                       // MB
  "disk_size": 100,                     // GB
  "network_mode": "bridge",
  "bridge": "virbr0",
  "uefi_enabled": true,
  "root_password": "MyP@ss123",
  "data_disks": [
    { "size_gb": 200, "auto_mount": true },
    { "size_gb": 500, "auto_mount": false }
  ]
}
```

---

## 2. API Controller 层

**来源文件:** `backend/app/cloud/apis/vm.go`

```go
func (c *VMController) Create(ctx *gin.Context)
```

处理流程：
1. 绑定 JSON 到 `dto.VMCreateRequest`
2. 从 JWT 上下文提取 `user_id`
3. DTO 转换为 `service.VMCreateRequest`
4. 调用 `vmService.Create(serviceReq, userID)`
5. 转换结果为 `dto.VMResponse` 返回

### DTO 定义

**来源文件:** `backend/app/cloud/dto/vm.go`

```go
type VMCreateRequest struct {
    Name         string        `json:"name"`
    ProjectID    uint          `json:"project_id"`
    Hostname     string        `json:"hostname"`
    NodeName     string        `json:"node_name"`
    TemplateID   uint          `json:"template_id"`
    ImageID      uint          `json:"image_id"`
    ISOID        uint          `json:"iso_id"`
    CPU          int           `json:"cpu"`
    Memory       int           `json:"memory"`       // MB
    DiskSize     int           `json:"disk_size"`    // GB
    DataDisks    []DataDiskReq `json:"data_disks"`
    NetworkMode  string        `json:"network_mode"`
    Bridge       string        `json:"bridge"`
    UEFIEnabled  bool          `json:"uefi_enabled"`
    RootPassword string        `json:"root_password"`
    UserName     string        `json:"user_name"`
    UserPassword string        `json:"user_password"`
}

type DataDiskReq struct {
    SizeGB    int  `json:"size_gb"`
    AutoMount bool `json:"auto_mount"`
}
```

---

## 3. Service 层 - VM 创建核心逻辑

**来源文件:** `backend/app/cloud/service/vm.go`

```go
func (s *VMService) Create(req *VMCreateRequest, creatorID uint) (*models.VM, error)
```

### Step 1: 验证 Nomad 服务可用

```go
if s.nomadService == nil {
    return nil, errors.New("Nomad 服务不可用，无法创建虚拟机")
}
```

### Step 2: 验证源选择（互斥，必须且只能选一个）

```
template_id / image_id / iso_id → 三选一，sourceCount 必须为 1
```

### Step 3: 解析源（获取 backing file 或 ISO 路径）

| 源类型 | 验证逻辑 | 获取内容 |
|--------|----------|----------|
| 模板 | 存在性 + 状态为 active | `backingFile = template.DiskPath`，继承 CPU/Memory/DiskSize/Network/Bridge 默认值 |
| 基础镜像 | 存在性 + 状态为 active + category == base | `backingFile = image.Path` |
| ISO | 存在性 + 状态为 active + category == iso | `isoPath = iso.Path` |

### Step 4: 生成唯一名称

```go
sanitizedName := sanitizeName(req.Name)                         // 清理特殊字符
libvirtName   := fmt.Sprintf("cm-%s-%d", sanitizedName, time.Now().Unix())  // cm-myvm-1743234567
uuid          := generateUUID()                                 // 时间戳+随机字符串
jobID         := fmt.Sprintf("cm-vm-%s-%d", sanitizedName, time.Now().Unix())

hostname := req.Hostname
if hostname == "" {
    hostname = libvirtName   // 默认使用 libvirtName 作为主机名
}
```

### Step 5: 生成 Cloud-Init 数据

**条件:** `req.RootPassword != ""`

生成 `user-data` 和 `meta-data` 两个文件内容。

#### user-data 格式

```yaml
#cloud-config
hostname: {hostname}
manage_etc_hosts: true
disable_root: false

users:
  - name: root
    lock_passwd: false
    hashed_passwd: {SHA-512 哈希值}
    shell: /bin/bash
  - name: {user_name}          # 可选
    sudo: ALL=(ALL) NOPASSWD:ALL
    shell: /bin/bash
    lock_passwd: false
    hashed_passwd: {SHA-512 哈希值}

ssh_pwauth: true

network:
  version: 2
  ethernets:
    enp1s0:
      dhcp4: true
      dhcp6: false

package_update: true
package_upgrade: true
packages:
  - qemu-guest-agent
  - cloud-init
  - net-tools
  - curl
  - wget
  - vim
  - htop

runcmd:
  - systemctl enable qemu-guest-agent
  - systemctl start qemu-guest-agent
  - sed -i 's/#PermitRootLogin.*/PermitRootLogin yes/' /etc/ssh/sshd_config
  - systemctl restart sshd
  # 自动挂载数据盘（每块 auto_mount=true 的盘）
  - mkdir -p /mnt/data{N}
  - mkfs.ext4 /dev/vd{b,c,d}
  - mount /dev/vd{b,c,d} /mnt/data{N}
  - echo '/dev/vd{b,c,d} /mnt/data{N} ext4 defaults 0 0' >> /etc/fstab

power_state:
  mode: reboot

final_message: "Cloud-init completed at $TIMESTAMP"
```

#### meta-data 格式

```
instance-id: {libvirtName}
local-hostname: {hostname}
```

#### 密码哈希方式

```bash
python3 -c "import crypt; print(crypt.crypt('密码', crypt.mksalt(crypt.METHOD_SHA512)))"
# 输出: $6$salt$hash (SHA-512)
```

#### 自动挂载盘映射

| 数据盘序号 | 设备名 | 挂载路径 | 文件系统 |
|-----------|--------|---------|---------|
| 1 | vdb | /mnt/data1 | ext4 |
| 2 | vdc | /mnt/data2 | ext4 |
| 3 | vdd | /mnt/data3 | ext4 |

### Step 6: 构建数据盘规格

```go
type DataDiskSpec struct {
    SizeGB    int
    AutoMount bool
    Device    string    // vdb, vdc, vdd
}
```

### Step 7: 构建 Nomad Job

```go
jobParams := &VMJobParams{
    JobID:             jobID,              // "cm-vm-myvm-1743234567"
    LibvirtName:       libvirtName,        // "cm-myvm-1743234567"
    Hostname:          hostname,
    CPU:               req.CPU,
    MemoryMB:          req.Memory,
    DiskSizeGB:        req.DiskSize,
    DataDisks:         dataDiskSpecs,
    BackingFile:       backingFile,        // 空=ISO安装
    ISOPath:           isoPath,            // 空=镜像/模板
    NetworkMode:       req.NetworkMode,
    Bridge:            req.Bridge,
    UEFIEnabled:       req.UEFIEnabled,
    CloudInitUserData: cloudInitUserData,
    CloudInitMetaData: cloudInitMetaData,
    PreferNode:        req.NodeName,       // 可选节点偏好
}

nomadJob, err := BuildVMJob(jobParams)
```

### Step 8: 提交 Nomad Job

```go
resp, err := s.nomadService.RegisterJob(nomadJob)
// resp.EvalID 用于追踪调度状态
```

底层调用：
```go
// NomadService.RegisterJob
resp, _, err := s.client.Jobs().Register(job, nil)
// 连接地址: http://172.17.0.1:4646
```

### Step 9: 保存数据库记录

```go
vm := &models.VM{
    Name:        req.Name,
    UUID:        uuid,
    LibvirtName: libvirtName,
    Hostname:    hostname,
    ProjectID:   req.ProjectID,
    CreatorID:   creatorID,
    CPU:         req.CPU,
    Memory:      req.Memory,
    DiskSize:    req.DiskSize * 1024,    // GB → MB 存储
    DiskPath:    "/var/lib/libvirt/images/{libvirtName}.qcow2",
    NetworkMode: req.NetworkMode,
    Bridge:      req.Bridge,
    Status:      "scheduling",            // 初始状态
    NodeName:    "",                      // 等 Nomad 调度后填充
    NomadJobID:  jobID,
}

// 保存失败时回滚: 停止 Nomad Job
if err := s.db.Create(vm).Error; err != nil {
    s.nomadService.StopJob(jobID, true)
    return nil, err
}
```

### Step 10: 保存磁盘记录

```
system disk: vda, qcow2, /var/lib/libvirt/images/{libvirtName}.qcow2
data disk 1: vdb, qcow2, /var/lib/libvirt/images/{libvirtName}-data1.qcow2
data disk 2: vdc, qcow2, /var/lib/libvirt/images/{libvirtName}-data2.qcow2
data disk 3: vdd, qcow2, /var/lib/libvirt/images/{libvirtName}-data3.qcow2
```

---

## 4. Nomad Job 构建

**来源文件:** `backend/app/cloud/service/vm_nomad.go`

```go
func BuildVMJob(params *VMJobParams) (*api.Job, error)
```

### Job 总体结构

```
Job (type=service)
└── TaskGroup "vm-group" (count=1)
    ├── Constraint: ${attr.unique.hostname} = {PreferNode}     (可选)
    ├── Constraint: ${attr.virtualization} regexp kvm,qemu,libvirt
    ├── RestartPolicy: attempts=0, mode=fail                   (不自动重启)
    │
    ├── Task "prepare-vm"       [prestart hook, 运行后退出]
    ├── Task "start-vm"         [主 task, 常驻监控]
    └── Task "vm-health-check"  [poststart sidecar, 常驻]
```

### 约束条件 (Constraints)

```go
// 1. 节点偏好（可选）
{
    LTarget: "${attr.unique.hostname}",
    RTarget: "nomad-server-88-3",    // req.NodeName
    Operand: "=",
}

// 2. 虚拟化能力（必须）
{
    LTarget: "${attr.virtualization}",
    RTarget: "kvm,qemu,libvirt",
    Operand: "regexp",
}
```

### Task 1: prepare-vm (prestart hook)

**作用:** 创建磁盘、生成 cloud-init ISO、写入环境文件

**驱动:** `raw_exec`

**资源:** CPU 200 MHz / Memory 256 MB

**执行脚本逻辑:**

```bash
#!/bin/bash
set -euo pipefail

VM_DIR="/var/lib/libvirt/images"
VM_NAME="{libvirtName}"
DISK_PATH="${VM_DIR}/${VM_NAME}.qcow2"
DISK_SIZE="{DiskSizeGB}G"
ENV_FILE="${NOMAD_TASK_DIR}/vm.env"

# 1. 创建系统盘
## 有 backing file（模板/镜像）:
qemu-img create -f qcow2 -b '{backingFile}' -F qcow2 "${DISK_PATH}" "${DISK_SIZE}"
## 无 backing file（ISO 安装）:
qemu-img create -f qcow2 "${DISK_PATH}" "${DISK_SIZE}"

# 2. 创建数据盘（最多 3 块）
qemu-img create -f qcow2 "${VM_DIR}/${VM_NAME}-data1.qcow2" "{size1}G"
qemu-img create -f qcow2 "${VM_DIR}/${VM_NAME}-data2.qcow2" "{size2}G"
qemu-img create -f qcow2 "${VM_DIR}/${VM_NAME}-data3.qcow2" "{size3}G"

# 3. 生成 cloud-init ISO
CI_DIR=$(mktemp -d)
CI_ISO="${VM_DIR}/cloud-init-${VM_NAME}.iso"
cat > ${CI_DIR}/user-data <<'USERDATA_EOF'
{user-data 内容}
USERDATA_EOF
cat > ${CI_DIR}/meta-data <<'METADATA_EOF'
{meta-data 内容}
METADATA_EOF
genisoimage -output "${CI_ISO}" -volid cidata -joliet -rock \
    ${CI_DIR}/user-data ${CI_DIR}/meta-data
rm -rf ${CI_DIR}

# 4. 写入环境文件供 start-vm 使用
cat > "${ENV_FILE}" <<EOF
VM_NAME=${VM_NAME}
DISK_PATH=${DISK_PATH}
CPU={CPU}
MEMORY_KIB={MemoryMB * 1024}
NETWORK_MODE={NetworkMode}
BRIDGE={Bridge}
UEFI=1                                    # UEFI 启用时
ISO_PATH={ISOPath}                        # ISO 安装时
CLOUD_INIT_ISO=${VM_DIR}/cloud-init-{libvirtName}.iso  # 有 cloud-init 时
DATA_DISK_0=${VM_DIR}/${VM_NAME}-data1.qcow2
DATA_DISK_0_DEVICE=vdb
DATA_DISK_1=${VM_DIR}/${VM_NAME}-data2.qcow2
DATA_DISK_1_DEVICE=vdc
DATA_DISK_2=${VM_DIR}/${VM_NAME}-data3.qcow2
DATA_DISK_2_DEVICE=vdd
EOF
```

### Task 2: start-vm (主 task)

**作用:** 定义并启动虚拟机，常驻监控

**驱动:** `raw_exec`

**资源:** CPU = `{CPU} * 100 + 500` MHz / Memory = `{MemoryMB} + 1024` MB
> 例：4 核 4GB VM → CPU 900 MHz / Memory 5120 MB

**执行脚本逻辑:**

```bash
#!/bin/bash
set -euo pipefail

# 1. 读取环境变量
source "${NOMAD_TASK_DIR}/vm.env"

# 2. 生成 libvirt XML
XML_FILE=$(mktemp /tmp/vm-xml-XXXXXX.xml)
cat > ${XML_FILE} <<'XMLEOF'
{libvirt XML 内容}
XMLEOF

# 3. 定义 VM
virsh -c qemu:///system define ${XML_FILE}
rm -f ${XML_FILE}

# 4. 启动 VM
virsh -c qemu:///system start ${VM_NAME}

# 5. 常驻监控循环
while true; do
    STATE=$(virsh -c qemu:///system domstate ${VM_NAME} 2>/dev/null || echo 'error')
    if [ "$STATE" = "error" ]; then
        echo 'VM no longer exists, exiting'
        exit 0
    fi
    sleep 30
done
```

### Task 3: vm-health-check (poststart sidecar)

**作用:** 每 60 秒检查 VM 状态

**驱动:** `raw_exec`

**资源:** CPU 100 MHz / Memory 64 MB

**执行脚本逻辑:**

```bash
#!/bin/bash
set -euo pipefail

# 等待环境文件就绪（最多 60 秒）
for i in $(seq 1 60); do
    [ -f "${NOMAD_TASK_DIR}/vm.env" ] && break
    sleep 1
done
source "${NOMAD_TASK_DIR}/vm.env"

# 健康检查循环
while true; do
    STATE=$(virsh -c qemu:///system domstate ${VM_NAME} 2>/dev/null || echo 'not_found')
    echo "$(date): VM ${VM_NAME} state=${STATE}"
    sleep 60
done
```

---

## 5. Libvirt XML 模板

**来源文件:** `backend/app/cloud/service/vm_nomad.go` - `generateLibvirtXML()`

```xml
<domain type='kvm'>
  <name>{libvirtName}</name>
  <memory unit='KiB'>{MemoryMB * 1024}</memory>
  <currentMemory unit='KiB'>{MemoryMB * 1024}</currentMemory>
  <vcpu placement='static'>{CPU}</vcpu>

  <os>
    <type arch='aarch64' machine='virt'>hvm</type>
    <!-- UEFI 启用时 -->
    <loader readonly='yes' type='pflash'>/usr/share/qemu/edk2-aarch64-code.fd</loader>
    <nvram template='/usr/share/qemu/edk2-arm-vars.fd'/>
  </os>

  <features>
    <acpi/>
    <gic version='3'/>
  </features>

  <cpu mode='host-passthrough'/>
  <clock offset='utc'/>

  <on_poweroff>destroy</on_poweroff>
  <on_reboot>restart</on_reboot>
  <on_crash>destroy</on_crash>

  <devices>
    <emulator>/usr/bin/qemu-system-aarch64</emulator>

    <!-- 系统盘 vda -->
    <disk type='file' device='disk'>
      <driver name='qemu' type='qcow2' cache='writeback'/>
      <source file='/var/lib/libvirt/images/{libvirtName}.qcow2'/>
      <target dev='vda' bus='virtio'/>
      <boot order='1'/>
    </disk>

    <!-- 数据盘 vdb, vdc, vdd（可选，最多 3 块）-->
    <disk type='file' device='disk'>
      <driver name='qemu' type='qcow2' cache='writeback'/>
      <source file='/var/lib/libvirt/images/{libvirtName}-data1.qcow2'/>
      <target dev='vdb' bus='virtio'/>
    </disk>

    <!-- ISO 光驱（ISO 安装时）-->
    <disk type='file' device='cdrom'>
      <driver name='qemu' type='raw'/>
      <source file='{isoPath}'/>
      <target dev='sda' bus='scsi'/>
      <boot order='2'/>
      <readonly/>
    </disk>

    <!-- Cloud-Init 光驱 -->
    <disk type='file' device='cdrom'>
      <driver name='qemu' type='raw'/>
      <source file='/var/lib/libvirt/images/cloud-init-{libvirtName}.iso'/>
      <target dev='sdb' bus='scsi'/>
      <readonly/>
    </disk>

    <!-- 网络 -->
    <interface type='{networkMode}'>
      <source {networkSource}/>
      <model type='virtio'/>
    </interface>

    <!-- 串口控制台 -->
    <console type='pty'>
      <target type='serial' port='0'/>
    </console>

    <!-- 输入设备 -->
    <input type='keyboard' bus='virtio'/>
    <input type='tablet' bus='virtio'/>

    <!-- 显卡 -->
    <video>
      <model type='virtio'/>
    </video>

    <!-- VNC（自动分配端口）-->
    <graphics type='vnc' port='-1' autoport='yes' listen='0.0.0.0'/>

    <!-- QEMU Guest Agent -->
    <channel type='unix'>
      <source mode='bind' path='/var/lib/libvirt/qemu/channel/target/{libvirtName}.agent'/>
      <target type='virtio' name='org.qemu.guest_agent.0'/>
    </channel>
  </devices>
</domain>
```

### 关键 XML 参数说明

| 参数 | 值 | 说明 |
|------|-----|------|
| domain type | `kvm` | 硬件虚拟化 |
| arch | `aarch64` | ARM64 架构 |
| machine | `virt` | QEMU virt 机器类型 |
| UEFI loader | `/usr/share/qemu/edk2-aarch64-code.fd` | 64MB pflash 固件 |
| UEFI nvram | `/usr/share/qemu/edk2-arm-vars.fd` | UEFI 变量模板 |
| GIC version | `3` | ARM 中断控制器 v3 |
| cpu mode | `host-passthrough` | 直通宿主机 CPU 特性 |
| emulator | `/usr/bin/qemu-system-aarch64` | ARM64 模拟器 |
| disk bus | `virtio` | 高性能半虚拟化磁盘 |
| network model | `virtio` | 高性能半虚拟化网卡 |
| VNC port | `-1` (autoport) | 自动分配 VNC 端口 |

### 网络模式映射

| network_mode | XML 中的 source |
|-------------|----------------|
| bridge | `<source bridge='{bridgeName}'/>` |
| nat (默认) | `<source network='default'/>` |

---

## 6. 数据库模型

**来源文件:** `backend/app/cloud/models/models.go`

### VM 表

| 字段 | 类型 | 说明 |
|------|------|------|
| id | uint | 主键 |
| name | string(64) | VM 显示名称 |
| uuid | string(64) | 唯一标识 (unique index) |
| libvirt_name | string(128) | libvirt 中的名称 (unique index) |
| hostname | string(64) | VM 主机名 |
| project_id | uint | 所属项目 |
| creator_id | uint | 创建者 |
| template_id | uint* | 关联模板 (nullable) |
| image_id | uint* | 关联镜像 (nullable) |
| cpu | int | CPU 核数 |
| memory | int | 内存 (MB) |
| disk_size | int | 系统盘大小 (MB) |
| disk_path | string | 系统盘路径 |
| network_mode | string | 网络模式 |
| bridge | string | 桥接设备 |
| ip_address | string(64) | IP 地址 |
| mac_address | string(64) | MAC 地址 |
| status | string | VM 状态 |
| node_name | string | 运行节点 |
| ssh_port | int | SSH 端口 |
| nomad_job_id | string(128) | Nomad Job ID (indexed) |
| created_at | datetime | 创建时间 |
| updated_at | datetime | 更新时间 |
| deleted_at | datetime | 软删除时间 |

### VM 状态流转

```
                  ┌─────────────┐
                  │ scheduling  │  ← 初始状态（Nomad 调度中）
                  └──────┬──────┘
                         │
              ┌──────────┼──────────┐
              ▼                     ▼
        ┌──────────┐         ┌──────────┐
        │ created  │         │  error   │  ← 调度失败
        └────┬─────┘         └──────────┘
             │
             ▼
        ┌──────────┐
        │ running  │ ←──── VM 启动
        └────┬─────┘
             │
             ▼
        ┌──────────┐
        │ stopped  │ ←──── VM 停止
        └────┬─────┘
             │
             ▼
        ┌───────────────┐
        │pending_delete │ ←──── 用户删除（3 小时冷却期）
        └───────┬───────┘
                │
                ▼
             磁盘删除
```

### VMDisk 表

| 字段 | 类型 | 说明 |
|------|------|------|
| id | uint | 主键 |
| vm_id | uint | 关联 VM |
| disk_type | string | system / data |
| size_gb | int | 磁盘大小 (GB) |
| disk_path | string | 磁盘文件路径 |
| device | string | 设备名: vda, vdb, vdc, vdd |
| format | string | qcow2 / raw |
| auto_mount | bool | 是否自动挂载 |
| mount_path | string | 挂载路径: /mnt/data{N} |

---

## 7. 后台状态同步

**来源文件:** `backend/app/cloud/service/vm.go` - `CheckSchedulingVMs()`

后端定时（每分钟）检查 `status=scheduling` 的 VM，查询 Nomad 分配状态：

| Nomad ClientStatus | VM 状态变更 | 操作 |
|---------------------|------------|------|
| `running` | scheduling → created | 填充 node_name |
| `failed` | scheduling → error | 标记失败 |

---

## 8. 配置参数

**来源文件:** `backend/config/settings.yml`

```yaml
nomad:
  addr: "http://172.17.0.1:4646"
  region: "global"
  namespace: "default"
  token: ""

libvirt:
  node_name: "nomad-server-node1"
  vnc_host: "10.0.0.1"

vm:
  default_bridge: "virbr0"
  default_network_type: "bridge"
  external_port_range: "10000-19999"
  cooling_period_hours: 3
```

---

## 9. 关键常量与限制

| 项目 | 值 |
|------|-----|
| CPU 范围 | 1 - 128 核 |
| 内存范围 | 512 MB - 262144 MB (256 GB) |
| 系统盘范围 | 10 - 1000 GB |
| 数据盘上限 | 3 块，每块 10 - 4000 GB |
| 磁盘格式 | qcow2 (backing file) |
| UEFI 固件 | `/usr/share/qemu/edk2-aarch64-code.fd` |
| 磁盘存储路径 | `/var/lib/libvirt/images/` |
| Cloud-Init ISO 路径 | `/var/lib/libvirt/images/cloud-init-{libvirtName}.iso` |
| 系统盘命名 | `{libvirtName}.qcow2` |
| 数据盘命名 | `{libvirtName}-data{N}.qcow2` |
| Libvirt URI | `qemu:///system` |
| 外部端口范围 | 10000 - 19999 |
| 删除冷却期 | 3 小时 |
| Nomad Job 驱动 | `raw_exec` (当前) / `exec` (建议切换) |
| Nomad 重启策略 | fail (不自动重启) |

---

## 10. 当前已知问题

| 问题 | 说明 |
|------|------|
| raw_exec 已禁用 | 集群 `raw_exec` 驱动 disabled，Job 无法调度。建议改为 `exec` |
| raw_exec 配置名错误 | `nomad.hcl` 中写的是 `plugin "raw_exec"` 应为 `plugin "rawexec"` |
| iptables 模式 | 节点使用 nf_tables 而非 iptables-legacy |
| disk_size 单位 | 数据库存储 MB，前端发 GB，Service 层需 `* 1024` 转换 |
