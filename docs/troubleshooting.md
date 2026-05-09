# CloudManager 故障排查经验库

> 维护说明：每次遇到并解决问题后，将问题现象、根因、解决方案追加到对应分类下。
> 格式：`### [日期] 标题` + `**现象**` / `**根因**` / `**解决**` / `**教训**`

---

## 目录

- [一、构建与部署](#一构建与部署)
- [二、前端问题](#二前端问题)
- [三、后端 API 问题](#三后端-api-问题)
- [四、Nomad / 调度问题](#四nomad--调度问题)
- [五、虚拟机 / libvirt 问题](#五虚拟机--libvirt-问题)
- [六、Ceph RBD 问题](#六ceph-rbd-问题)
- [七、Agent / 远程节点问题](#七agent--远程节点问题)
- [八、网络 / 端口转发问题](#八网络--端口转发问题)
- [九、数据库问题](#九数据库问题)
- [十、SSH / 环境问题](#十ssh--环境问题)
- [附录：常用排查命令](#附录常用排查命令)

---

## 一、构建与部署

### [2026-04-05] 前端 Docker 多阶段构建 OOM / 网络错误

**现象**：`docker compose build frontend` 在 `npm install` 阶段反复失败，错误包括：
- `exit code 146` / `exit code 152`
- `ECONNRESET` 网络超时
- 容器被 OOM Kill

**根因**：Docker 构建环境资源受限（默认 Docker BuildKit 内存限制），npm install 下载大量依赖时触发。

**解决**：改用本地构建 + Docker 只负责托管静态文件：
```bash
# 1. 本地构建（利用宿主机资源）
cd /bdc/cloud-manager/frontend
npm run build

# 2. Dockerfile 简化为直接 COPY dist
FROM nginx:alpine
COPY nginx.conf /etc/nginx/nginx.conf
COPY dist /usr/share/nginx/html

# 3. 部署
docker cp dist/. cloud-manager-frontend:/usr/share/nginx/html/
```

**教训**：前端构建不要在 Docker 多阶段中执行 npm install，改为本地构建后 COPY 进容器。

---

### [2026-04-05] Agent 二进制替换报 "text file busy"

**现象**：`cp /tmp/cloud-agent-new /opt/cloud-agent/cloud-agent` 报 `Text file busy`。

**根因**：正在运行的进程占用了该文件，Linux 不允许覆盖正在执行的二进制。

**解决**：先 kill 进程，再替换：
```bash
pkill cloud-agent 2>/dev/null
sleep 1
cp /tmp/cloud-agent-new /opt/cloud-agent/cloud-agent
chmod +x /opt/cloud-agent/cloud-agent
```
分两步：先 scp 到 `/tmp/`，再 kill + cp。

**教训**：Agent 更新流程必须用 `/tmp` 中转，不能直接覆盖运行中的二进制。

---

### [2026-04-05] Docker Compose build 后端未包含最新代码

**现象**：修改了后端代码并 `docker compose build backend`，但新容器行为与旧代码一致。

**根因**：Docker 构建缓存未失效（某些 layer 被 CACHED）。

**解决**：使用 `--no-cache` 参数强制全量重建：
```bash
docker compose -f docker-compose.prod.yml build backend --no-cache
docker compose -f docker-compose.prod.yml up -d backend
```

**教训**：代码变更后始终用 `--no-cache` 构建，不要依赖缓存。

---

## 二、前端问题

### [2026-04-05] Vite 构建报 "Cannot use import statement outside a module"

**现象**：`npm run build` 时 Vite 5 报 ESM import 错误。

**根因**：`package.json` 缺少 `"type": "module"` 字段，Vite 5 要求 ESM 模式。

**解决**：在 `package.json` 中添加：
```json
{
  "type": "module"
}
```

**教训**：Vite 5 起必须显式声明 `"type": "module"`。

---

### [2026-04-05] 创建 VM 时镜像下拉框为空

**现象**：前端 "选择镜像" 下拉框无选项，但镜像管理页面能看到镜像。

**根因**：数据库 `cloud_images` 表中镜像的 `status` 字段为 `error`，而 `GetBaseImages` API 只查 `status='active'`。

**解决**：
```sql
UPDATE cloud_images SET status='active' WHERE id=1;
```

**教训**：镜像上传失败或中断后 status 会停留在 error，需要手动修复。后续可考虑在前端加 "重新激活" 按钮。

---

### [2026-04-05] Element UI 组件库中 ElDescriptions.Item 字段名不一致

**现象**：Vue 模板中使用 `<el-descriptions-item label="xxx">` 但实际组件名为 `ElDescriptionsItem`。

**根因**：Element UI 2.x 组件注册方式与使用方式不一致，必须确保全局注册或局部引入。

**解决**：确认 `main.js` 中 `Vue.use(ElementUI)` 已全局注册所有组件。

---

## 三、后端 API 问题

### [2026-04-05] 快照删除/回滚 API 是 TODO 存根

**现象**：`DELETE /vms/:id/snapshots/:snapshot_id` 和 `POST /vms/:id/snapshots/:snapshot_id/revert` 始终返回成功但实际未执行任何操作。

**根因**：`apis/vm.go` 中 `DeleteSnapshot` 和 `RevertSnapshot` 方法是占位存根，只有 `// TODO` 注释，没有调用 service 层。

**解决**：
1. 在 `dto/vm.go` 中新增 `VMSnapshotURIRequest` 结构体（含 `ID` + `SnapshotID`）：
```go
type VMSnapshotURIRequest struct {
    ID         uint `uri:"id"`
    SnapshotID uint `uri:"snapshot_id"`
}
```
2. 在 `apis/vm.go` 中替换存根，调用 `c.vmService.DeleteSnapshot(uriReq.ID, uriReq.SnapshotID)` 等。

**教训**：新功能开发时，先确认 API 层是否真正连接了 service 层，避免写空壳接口。

---

### [2026-04-05] 后端响应字段与前端不匹配

**现象**：前端 `error.response.data.message` 取不到错误信息。

**根因**：后端错误响应格式为 `{"code":400,"message":"xxx","error":"detail"}`，但 axios 拦截器中 `response.data` 外面还包了一层。

**解决**：统一错误响应格式，前端拦截器中用：
```js
const msg = error.response?.data?.message || error.message || '操作失败'
```

**教训**：前后端对齐响应格式，API 层与前端 request.js 拦截器需配合。

---

## 四、Nomad / 调度问题

### [2026-04-05] VM 创建后状态始终为 "scheduling"

**现象**：VM 创建请求成功，但状态一直停在 "调度中"。

**根因**：后端 `CheckSchedulingVMs()` 未被定时调用，或 Nomad allocation 未进入 running 状态。

**排查**：
```bash
# 检查 job 的 allocation 状态
nomad job allocs <job-id>
# 检查 allocation 详情
nomad alloc status <alloc-id>
```

**解决**：确保后台 cron 任务每分钟执行 `CheckSchedulingVMs`。

---

### [2026-04-05] Nomad 节点名不匹配（consul-204 vs nomad-204）

**现象**：前端选择节点名 `nomad-204`，但 Nomad 实际节点名可能是 `consul-204`。

**根因**：集群中 Nomad 和 Consul 节点命名不一致。

**解决**：`NomadService.ResolveNodeName()` 方法已实现模糊匹配（通过数字后缀），`AgentClient.ResolveNodeName()` 同理。

**教训**：多系统节点名不一致时，统一通过后缀数字做模糊匹配。

---

## 五、虚拟机 / libvirt 问题

### [2026-04-05] 快照操作在远程节点失败

**现象**：VM 在 204/205 节点上，快照创建/删除/回滚报错，提示找不到 domain。

**根因**：快照方法直接调用 `s.libvirt.CreateSnapshot()` 执行本地 `virsh` 命令，但 VM 在远程节点上。

**解决**：所有快照方法添加 `isLocalNode` 判断：
```go
if !s.isLocalNode(vm.NodeName) {
    return s.getAgent().CreateSnapshot(vm.NodeName, vm.LibvirtName, ...)
}
return s.libvirt.CreateSnapshot(vm.LibvirtName, ...)
```

**教训**：所有 libvirt 操作都必须区分本地/远程节点。检查清单：Start, Stop, Restart, Snapshot(4个), VNC, Delete。

---

### [2026-04-05] libvirt 内部快照不支持 Ceph RBD（raw 格式）

**现象**：`virsh snapshot-create-as` 对 RBD 存储的 VM 报错：`不支持的配置：存储类型 vda 不支持磁盘 raw 的内部快照`。

**根因**：libvirt 内部快照依赖 qcow2 格式的 COW 机制，而 Ceph RBD 使用 raw 格式。

**解决**：对 `storage_type == "ceph-rbd"` 的 VM 改用 `rbd snap` 命令：
```bash
# 创建
rbd snap create rbdpool/libvirt-{name}@{snap_name}
rbd snap protect rbdpool/libvirt-{name}@{snap_name}

# 删除
rbd snap unprotect rbdpool/libvirt-{name}@{snap_name}
rbd snap rm rbdpool/libvirt/{name}@{snap_name}

# 回滚（需先停止 VM）
rbd snap rollback rbdpool/libvirt-{name}@{snap_name}

# 列表
rbd snap ls rbdpool/libvirt-{name}
```

**教训**：RBD 快照和 virsh 快照是完全不同的机制，代码中必须在 service 层根据 `storage_type` 分支处理。

---

### [2026-04-05] VM 的 RBD 磁盘路径不确定

**现象**：VM 的 `disk_path` 字段存储的是 cloud-init ISO 路径而非 RBD 路径，无法直接用于 `rbd snap` 命令。

**根因**：Nomad 创建 VM 时，RBD 磁盘通过 libvirt XML 的 `<source>` 配置（`protocol='rbd'`），`disk_path` 字段未存储实际 RBD 镜像名。

**解决**：在 service 层构建 RBD 路径，而不是依赖 `disk_path` 字段：
```go
func (s *VMService) getRBDPath(vm *models.VM) string {
    poolName := config.C.Ceph.PoolName  // "rbdpool"
    return fmt.Sprintf("%s/libvirt-%s", poolName, vm.LibvirtName)
}
```

**教训**：不要假设 `disk_path` 字段存储的是 RBD 路径。RBD 路径需要根据 pool + libvirt_name 规则生成。同时检查 `cloud_vm_disks` 表中是否有正确的 RBD 路径记录。

---

## 六、Ceph RBD 问题

### [2026-04-05] RBD 镜像名含连字符（cm-vm01 vs cm-v-m-01）

**现象**：VM 名称为 `v m01`（含空格），经 `sanitizeName` 处理后变成 `cm-v-m-01-17753164416`，但 RBD 镜像名实际为 `libvirt-cm-v-m-01-1775312416`。

**根因**：VM 名称中的空格被转为连字符，导致 libvirt name 与预期不一致。RBD 镜像名由 Nomad virt driver 创建，格式为 `libvirt-{libvirtName}`。

**排查**：
```bash
# 在 Ceph 节点列出所有 RBD 镜像
rbd ls rbdpool
# 查看具体镜像信息
rbd info rbdpool/libvirt-cm-v-m-01-1775312416
```

**解决**：确保 `getRBDPath()` 使用与 Nomad 创建时一致的命名规则。

**教训**：VM 命名会影响多层路径（libvirt name、RBD image name、Nomad job ID）。命名规则变更需要全链路验证。

---

## 七、Agent / 远程节点问题

### [2026-04-05] Agent 新增端点后未分发

**现象**：后端调用新增的 agent 端点（如 `/vm/rbd-snapshot/create`）报 404。

**根因**：Agent 二进制已编译但未分发到所有节点，或分发后未重启。

**解决**：标准 Agent 部署流程：
```bash
# 1. 编译
cd /bdc/cloud-manager/agent
docker run --rm -v $(pwd):/src -w /src \
  -e GOPROXY=https://goproxy.cn,direct golang:1.23 \
  go build -o cloud-agent .

# 2. 分发到所有节点（通过 /tmp 中转避免 text file busy）
for node in 10.0.0.1 10.0.0.2 10.0.0.3; do
  SSHPASS='<your-ssh-password>' sshpass -e scp -o StrictHostKeyChecking=no \
    cloud-agent root@$node:/tmp/cloud-agent-new
  SSHPASS='<your-ssh-password>' sshpass -e ssh -o StrictHostKeyChecking=no root@$node \
    'pkill cloud-agent 2>/dev/null; sleep 1; \
     cp /tmp/cloud-agent-new /opt/cloud-agent/cloud-agent; \
     chmod +x /opt/cloud-agent/cloud-agent; \
     rm /tmp/cloud-agent-new'
done

# 3. 重启 Nomad job 使 agent 重新加载
curl -sk -H "X-Nomad-Token: $NOMAD_TOKEN" \
  "$NOMAD_ADDR/v1/job/cloud-agent" > /tmp/agent-job.json
curl -sk -X POST -H "X-Nomad-Token: $NOMAD_TOKEN" \
  -H "Content-Type: application/json" \
  "$NOMAD_ADDR/v1/jobs" -d "{\"Job\": $(cat /tmp/agent-job.json)}"
```

**教训**：Agent 变更后必须完成 编译 → 分发 → 重启 三步。验证时逐节点检查 `ps -ef | grep cloud-agent`。

---

## 八、网络 / 端口转发问题

### [2026-04-05] 本地测试端口转发不生效

**现象**：在节点本机 curl 端口转发规则的目标端口不通。

**根因**：iptables DNAT 规则挂在 `PREROUTING` 链上，从本机发起的请求走 `OUTPUT` 链，不经过 `PREROUTING`。

**解决**：从另一台节点测试端口转发：
```bash
# 从 204 节点测试 203 上的端口转发
curl -v telnet://10.0.0.1:10022
```

**教训**：端口转发测试必须跨节点进行，本机测试不走 PREROUTING。

---

## 九、数据库问题

### [2026-04-05] 镜像状态 error 导致前端不可见

**现象**：镜像管理页有镜像记录，但创建 VM 时下拉框为空。

**根因**：`cloud_images` 表中 `status='error'`，前端只查 `status='active'` 的镜像。

**解决**：
```sql
-- 检查镜像状态
SELECT id, name, status FROM cloud_images;
-- 修复状态
UPDATE cloud_images SET status='active' WHERE id=1;
```

**教训**：关键实体的 status 字段需要定期检查。可在前端加 "异常状态" 过滤器。

---

### [2026-04-05] VM 快照表缺少外键关联

**现象**：删除 VM 后快照记录残留。

**根因**：`cloud_vm_snapshots` 表未设置级联删除。

**解决**：在 `ForceDelete` 方法中手动清理：
```go
// 删除关联快照
s.db.Where("vm_id = ?", vm.ID).Delete(&models.VMSnapshot{})
```

---

## 十、SSH / 环境问题

### [2026-04-05] SSHPASS 密码含 $ 符号导致 Shell 解析异常

**现象**：`export SSHPASS='<your-ssh-password>'` 后执行 `sshpass -e ssh ...` 时 Shell 报错 `unexpected token` 或 `EOF`。

**根因**：密码中的 `$` 被 Shell 解释为变量引用。单引号内 `$` 不会被展开，但如果命令中混用了双引号或 heredoc，`$` 会被解释。

**解决**：
```bash
# 正确方式 1：单引号 + export
export SSHPASS='<your-ssh-password>'
sshpass -e ssh -o StrictHostKeyChecking=no root@node 'command'

# 正确方式 2：使用 -p 参数
sshpass -p '<your-ssh-password>' ssh -o StrictHostKeyChecking=no root@node 'command'

# 错误方式：双引号内 $ 会被解释
SSHPASS="<your-ssh-password>"   # 避免在双引号中使用含特殊字符的密码
```

**教训**：
1. 含特殊字符（`$`, `!`, `\`）的密码始终用单引号包裹
2. 避免在双引号字符串或 heredoc 中使用含 `$` 的密码
3. 远程命令始终用单引号包裹（避免本地 Shell 展开远程变量）
4. Python `subprocess` 中直接传 `password` 字符串可避免 Shell 转义问题

---

### [2026-04-05] Bash heredoc 内嵌 SSH 命令导致引号冲突

**现象**：`cat > /tmp/script.sh << 'EOF'` 内嵌套 SSH 命令时引号配对混乱。

**根因**：heredoc 的 `<< 'EOF'` 虽然阻止了变量展开，但 Shell 仍需解析内层引号配对。

**解决**：复杂脚本直接用 `Write` 工具写文件，再 `bash /tmp/script.sh` 执行。或用 Python `subprocess` 替代：
```python
import subprocess
subprocess.run(["sshpass", "-p", "<your-ssh-password>", "ssh",
    "-o", "StrictHostKeyChecking=no",
    "root@10.0.0.2", "rbd snap ls rbdpool/image"])
```

**教训**：当 Shell 命令包含多层引号/变量/特殊字符时，改用 Python 脚本避免转义地狱。

---

## 附录：常用排查命令

### 后端日志
```bash
docker logs cloud-manager-backend --tail 50
docker logs cloud-manager-backend -f  # 实时跟踪
```

### Agent 状态
```bash
# 检查 Agent 进程
SSHPASS='<your-ssh-password>' sshpass -e ssh root@NODE 'ps -ef | grep cloud-agent'
# 检查 Agent 健康状态
SSHPASS='<your-ssh-password>' sshpass -e ssh root@NODE 'curl -k https://127.0.0.1:9190/health'
```

### Nomad 排查
```bash
# 列出 jobs
nomad job status
# 查看 VM job 状态
nomad job status cm-vm-xxx
# 查看 allocation 详情
nomad alloc status <alloc-id>
# 查看 allocation 日志
nomad alloc logs <alloc-id>
```

### libvirt 排查
```bash
# 列出所有 VM
virsh list --all
# 查看 VM XML（检查磁盘配置）
virsh dumpxml <vm-name>
# 快照列表
virsh snapshot-list <vm-name>
```

### Ceph RBD 排查
```bash
# 列出所有 RBD 镜像
rbd ls rbdpool
# 查看镜像详情
rbd info rbdpool/<image-name>
# 列出快照
rbd snap ls rbdpool/<image-name>
# 查看快照保护状态
rbd info rbdpool/<image-name>@<snap-name>
# 列出本地快照备份（localsnap-* 格式）
rbd ls rbdpool | grep localsnap
# 删除本地快照备份
rbd rm rbdpool/localsnap-<vmID>-<snapName>
# 导出本地快照备份到 raw
rbd export rbdpool/localsnap-<vmID>-<snapName> /tmp/snap.raw
```

### 数据库排查
```bash
docker exec -it cloud-manager-mysql mysql -uroot -p'<your-mysql-password>' cloud_manager
# 常用查询
SELECT id, name, status, storage_type, node_name FROM cloud_vms;
SELECT id, name, status FROM cloud_images;
SELECT * FROM cloud_vm_snapshots WHERE vm_id = <id>;
```

### API 测试（Python）
```python
import requests
base = "http://10.0.0.1:57001"
r = requests.post(f"{base}/api/v1/auth/login",
    json={"username": "admin", "password": "<your-admin-password>"})
token = r.json()["data"]["token"]
headers = {"Authorization": f"Bearer {token}"}
# 示例：获取 VM 列表
r = requests.get(f"{base}/api/v1/vms", headers=headers)
print(r.json())
```

---

> 最后更新：2026-04-05
> 维护者：Claude Code
