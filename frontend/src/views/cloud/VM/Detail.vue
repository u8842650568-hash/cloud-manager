<template>
  <div class="vm-detail">
    <div class="page-header">
      <div class="header-left">
        <el-button @click="$router.back()" icon="el-icon-arrow-left" circle></el-button>
        <h2>{{ vm.name }}</h2>
        <el-tag :type="getStatusType(vm.status)" size="medium" style="margin-left: 12px">
          {{ getStatusText(vm.status) }}
        </el-tag>
      </div>
      <div class="header-actions">
        <!-- 调度中状态 -->
        <template v-if="vm.status === 'scheduling'">
          <el-button disabled>
            <i class="el-icon-loading"></i> Nomad 调度中...
          </el-button>
          <el-button type="danger" @click="handleDelete" :loading="deleting" v-if="hasPermission('vm:delete:write')">
            <i class="el-icon-delete"></i> 取消
          </el-button>
        </template>

        <!-- 运行状态操作 -->
        <template v-if="vm.status === 'running'">
          <el-button type="primary" @click="handleConsole">
            <i class="el-icon-monitor"></i> 控制台
          </el-button>
          <el-button @click="handleStop" :loading="stopping">
            <i class="el-icon-video-pause"></i> 停止
          </el-button>
          <el-button @click="handleRestart" :loading="restarting">
            <i class="el-icon-refresh"></i> 重启
          </el-button>
        </template>

        <!-- 停止状态操作 -->
        <template v-if="vm.status === 'stopped' || vm.status === 'created'">
          <el-button type="success" @click="handleStart" :loading="starting">
            <i class="el-icon-video-play"></i> 启动
          </el-button>
          <el-button @click="showSpecDialog" v-if="hasPermission('vm:update:write')">
            <i class="el-icon-setting"></i> 规格变更
          </el-button>
          <el-button @click="showMakeImageDialog" v-if="hasPermission('vm:update:write')">
            <i class="el-icon-picture-outline"></i> 制作镜像
          </el-button>
          <el-tooltip placement="top" effect="dark">
            <div slot="content" style="max-width: 280px; line-height: 1.6">
              <div style="font-weight: bold; margin-bottom: 4px">故障恢复 / 冷迁移</div>
              <div>当宿主机故障导致 VM 停止时，可将 VM 重建到其他节点恢复运行。</div>
              <div style="margin-top: 4px">Ceph RBD VM 数据保留；本地存储 VM 需有快照备份才能恢复，无快照则不可恢复。</div>
            </div>
            <el-button type="warning" @click="showRecoveryDialog" v-if="hasPermission('vm:update:write')">
              <i class="el-icon-sort"></i> 故障恢复
            </el-button>
          </el-tooltip>
        </template>

        <!-- error 状态操作 -->
        <template v-if="vm.status === 'error'">
          <el-tooltip placement="top" effect="dark">
            <div slot="content" style="max-width: 280px; line-height: 1.6">
              <div style="font-weight: bold; margin-bottom: 4px">故障恢复 / 冷迁移</div>
              <div>当 VM 处于错误状态时，可将 VM 重建到其他节点恢复运行。</div>
              <div style="margin-top: 4px">Ceph RBD VM 数据保留；本地存储 VM 需有快照备份才能恢复，无快照则不可恢复。</div>
            </div>
            <el-button type="warning" @click="showRecoveryDialog" v-if="hasPermission('vm:update:write')">
              <i class="el-icon-sort"></i> 故障恢复
            </el-button>
          </el-tooltip>
        </template>

        <!-- 待删除状态操作 -->
        <template v-if="vm.status === 'pending_delete'">
          <el-button type="success" @click="handleRestore" :loading="restoring">
            <i class="el-icon-refresh-left"></i> 恢复
          </el-button>
          <el-button type="danger" @click="handleForceDelete" :loading="forceDeleting" v-if="hasPermission('vm:delete:write')">
            <i class="el-icon-delete"></i> 彻底删除
          </el-button>
        </template>

        <!-- 删除操作 -->
        <el-button
          type="danger"
          @click="handleDelete"
          :loading="deleting"
          v-if="vm.status !== 'pending_delete' && vm.status !== 'scheduling' && hasPermission('vm:delete:write')"
        >
          <i class="el-icon-delete"></i> 删除
        </el-button>

        <el-button @click="handleSync" :loading="syncing">
          <i class="el-icon-refresh"></i> 同步状态
        </el-button>
      </div>
    </div>

    <!-- Tab 页签 -->
    <el-tabs v-model="activeTab">
      <!-- 概览 Tab -->
      <el-tab-pane label="概览" name="overview">
        <el-row :gutter="20">
          <el-col :span="16">
            <!-- 基本信息 -->
            <el-card class="info-card">
              <div slot="header">
                <span>基本信息</span>
              </div>
              <el-descriptions :column="2" border>
                <el-descriptions-item label="ID">{{ vm.id }}</el-descriptions-item>
                <el-descriptions-item label="UUID">{{ vm.uuid || '-' }}</el-descriptions-item>
                <el-descriptions-item label="名称">{{ vm.name }}</el-descriptions-item>
                <el-descriptions-item label="所属项目">{{ vm.project_name || '-' }}</el-descriptions-item>
                <el-descriptions-item label="镜像来源">
                  <span v-if="vm.template_name">{{ vm.template_name }}</span>
                  <span v-else-if="vm.image_name">{{ vm.image_name }}</span>
                  <span v-else style="color: #909399">-</span>
                </el-descriptions-item>
                <el-descriptions-item label="创建者">{{ vm.creator_name || '-' }}</el-descriptions-item>
                <el-descriptions-item label="主机名">{{ vm.hostname || vm.libvirt_name || '-' }}</el-descriptions-item>
                <el-descriptions-item label="运行节点">{{ vm.node_name || '-' }}</el-descriptions-item>
                <el-descriptions-item label="Nomad Job" v-if="vm.nomad_job_id">
                  <el-link type="primary" :href="'/cloud/jobs/' + vm.nomad_job_id">{{ vm.nomad_job_id }}</el-link>
                </el-descriptions-item>
                <el-descriptions-item label="创建时间">{{ formatDate(vm.created_at) }}</el-descriptions-item>
                <el-descriptions-item label="更新时间">{{ formatDate(vm.updated_at) }}</el-descriptions-item>
              </el-descriptions>
            </el-card>

            <!-- 硬件配置 -->
            <el-card class="info-card">
              <div slot="header">
                <span>硬件配置</span>
              </div>
              <el-descriptions :column="2" border>
                <el-descriptions-item label="CPU">{{ vm.cpu }} 核</el-descriptions-item>
                <el-descriptions-item label="内存">{{ formatMemory(vm.memory) }}</el-descriptions-item>
                <el-descriptions-item label="系统盘">{{ formatDiskSizeGB(vm.disk_size) }}</el-descriptions-item>
                <el-descriptions-item label="存储类型">
                  <el-tag v-if="vm.storage_type === 'ceph-rbd'" size="mini" type="warning">Ceph RBD</el-tag>
                  <el-tag v-else size="mini" type="success">本地存储</el-tag>
                </el-descriptions-item>
              </el-descriptions>
            </el-card>

            <!-- 备注 -->
            <el-card class="info-card">
              <div slot="header" class="card-header-with-action">
                <span>备注</span>
                <el-button type="text" size="small" @click="showDescriptionDialog">
                  编辑
                </el-button>
              </div>
              <div v-if="vm.description" class="description-content" style="white-space: pre-wrap; word-break: break-all;">
                {{ vm.description }}
              </div>
              <div v-else class="empty-text">
                暂无备注
              </div>
            </el-card>
          </el-col>

          <el-col :span="8">
            <!-- 状态说明 -->
            <el-card class="info-card">
              <div slot="header">
                <span>状态说明</span>
              </div>
              <el-alert
                v-if="vm.status === 'scheduling'"
                title="虚拟机正在调度中"
                type="info"
                :closable="false"
                show-icon
              >
                <template #default>
                  <div>Nomad 正在为虚拟机选择最佳节点并创建资源。</div>
                  <div v-if="vm.nomad_job_id" style="margin-top: 5px; font-size: 12px; color: #909399">
                    Job ID: {{ vm.nomad_job_id }}
                  </div>
                </template>
              </el-alert>
              <el-alert
                v-if="vm.status === 'pending_delete'"
                title="虚拟机处于待删除状态"
                type="warning"
                :closable="false"
                show-icon
              >
                <template #default>
                  虚拟机将在冷静期（3小时）后永久删除。如需保留，请点击「恢复」按钮。
                </template>
              </el-alert>
              <el-alert
                v-else-if="vm.status === 'running'"
                title="虚拟机运行中"
                type="success"
                :closable="false"
                show-icon
              >
                <template #default>
                  虚拟机正在运行，可以通过VNC控制台访问。
                </template>
              </el-alert>
              <el-alert
                v-else-if="vm.status === 'stopped'"
                title="虚拟机已停止"
                type="info"
                :closable="false"
                show-icon
              >
                <template #default>
                  虚拟机已停止，可以启动或修改配置。
                </template>
              </el-alert>
              <el-alert
                v-else
                :title="`虚拟机状态: ${getStatusText(vm.status)}`"
                type="info"
                :closable="false"
                show-icon
              />
            </el-card>

            <!-- 快速操作 -->
            <el-card class="info-card">
              <div slot="header">
                <span>快速操作</span>
              </div>
              <div class="quick-actions">
                <el-button
                  class="action-btn"
                  @click="handleConsole"
                  :disabled="vm.status !== 'running'"
                >
                  <i class="el-icon-monitor"></i>
                  <span>VNC控制台</span>
                </el-button>
                <el-button
                  class="action-btn"
                  @click="handleSync"
                >
                  <i class="el-icon-refresh"></i>
                  <span>同步状态</span>
                </el-button>
                <el-button
                  class="action-btn"
                  @click="showMakeImageDialog"
                  :disabled="vm.status !== 'stopped' && vm.status !== 'created'"
                  v-if="hasPermission('vm:update:write')"
                >
                  <i class="el-icon-picture-outline"></i>
                  <span>制作镜像</span>
                </el-button>
              </div>
            </el-card>
          </el-col>
        </el-row>
      </el-tab-pane>

      <!-- 磁盘 Tab -->
      <el-tab-pane label="磁盘" name="disk">
        <el-card class="info-card">
          <div slot="header" class="card-header-with-action">
            <span>磁盘管理</span>
            <el-button
              v-if="vm.status === 'running' && dataDisks.length < 3"
              type="primary"
              size="mini"
              icon="el-icon-plus"
              @click="showAddDiskDialog"
            >添加数据盘</el-button>
          </div>
          <el-table :data="allDisks" border size="small" style="width: 100%">
            <el-table-column prop="device" label="设备" width="80">
              <template slot-scope="scope">
                <el-tag size="mini" :type="scope.row.disk_type === 'system' ? '' : 'success'">
                  {{ scope.row.device || (scope.row.disk_type === 'system' ? 'vda' : '-') }}
                </el-tag>
              </template>
            </el-table-column>
            <el-table-column prop="disk_type" label="类型" width="80">
              <template slot-scope="scope">
                {{ scope.row.disk_type === 'system' ? '系统盘' : '数据盘' }}
              </template>
            </el-table-column>
            <el-table-column prop="size_gb" label="大小" width="100">
              <template slot-scope="scope">
                {{ scope.row.size_gb }} GB
              </template>
            </el-table-column>
            <el-table-column prop="storage_type" label="存储" width="100">
              <template slot-scope="scope">
                <el-tag v-if="scope.row.storage_type === 'ceph-rbd'" size="mini" type="warning">Ceph RBD</el-tag>
                <el-tag v-else size="mini" type="success">本地</el-tag>
              </template>
            </el-table-column>
            <el-table-column prop="format" label="格式" width="80">
              <template slot-scope="scope">
                {{ scope.row.format || 'qcow2' }}
              </template>
            </el-table-column>
            <el-table-column prop="auto_mount" label="挂载" width="80">
              <template slot-scope="scope">
                <el-tag v-if="scope.row.disk_type === 'system'" size="mini" type="info">系统</el-tag>
                <el-tag v-else-if="scope.row.auto_mount" size="mini" type="success">自动</el-tag>
                <el-tag v-else size="mini" type="warning">手动</el-tag>
              </template>
            </el-table-column>
            <el-table-column prop="mount_path" label="挂载点" width="130">
              <template slot-scope="scope">
                <span v-if="scope.row.disk_type === 'system'">/</span>
                <span v-else-if="scope.row.auto_mount && scope.row.mount_path">{{ scope.row.mount_path }}</span>
                <span v-else style="color: #909399">未挂载</span>
              </template>
            </el-table-column>
            <el-table-column label="操作" width="100">
              <template slot-scope="scope">
                <el-button type="text" size="mini" @click="showResizeDiskDialog(scope.row)">扩容</el-button>
              </template>
            </el-table-column>
            <el-table-column prop="disk_path" label="磁盘路径" show-overflow-tooltip />
          </el-table>
          <div v-if="autoMountDisks.length > 0" style="margin-top: 10px; color: #67C23A; font-size: 12px">
            <i class="el-icon-check"></i>
            已自动挂载的磁盘：首次启动时 cloud-init 自动格式化(ext4) 并挂载，已写入 /etc/fstab 实现开机自动挂载
          </div>
          <div v-if="manualMountDisks.length > 0" style="margin-top: 10px; color: #E6A23C; font-size: 12px">
            <i class="el-icon-warning"></i>
            需手动挂载的磁盘，请在虚拟机内执行：
            <div v-for="disk in manualMountDisks" :key="disk.device" style="margin-top: 4px; padding-left: 10px">
              <code>mkfs.ext4 /dev/{{ disk.device }} &amp;&amp; mkdir -p /mnt/data{{ disk.diskIndex }} &amp;&amp; mount /dev/{{ disk.device }} /mnt/data{{ disk.diskIndex }}</code>
            </div>
          </div>
        </el-card>

        <!-- 添加数据盘弹窗 -->
        <el-dialog title="添加数据盘" :visible.sync="addDiskDialogVisible" width="480px">
          <el-form :model="addDiskForm" label-width="100px">
            <el-form-item label="大小">
              <el-input-number v-model="addDiskForm.size_gb" :min="10" :max="4000" :step="10" />
              <span style="margin-left: 8px">GB</span>
            </el-form-item>
            <el-form-item label="自动挂载">
              <el-switch v-model="addDiskForm.auto_mount" />
            </el-form-item>
            <el-form-item v-if="addDiskForm.auto_mount" label="挂载路径">
              <el-input v-model="addDiskForm.mount_path" :placeholder="'/mnt/data' + (dataDisks.length + 1)" />
            </el-form-item>
            <el-alert type="info" :closable="false" style="margin-top: 10px">
              <template slot="title">存储类型跟随VM设置：{{ vm.storage_type === 'ceph-rbd' ? 'Ceph RBD' : '本地存储' }}</template>
            </el-alert>
          </el-form>
          <span slot="footer">
            <el-button @click="addDiskDialogVisible = false">取消</el-button>
            <el-button type="primary" :loading="addDiskLoading" @click="handleAddDisk">确定</el-button>
          </span>
        </el-dialog>

        <!-- 磁盘扩容弹窗 -->
        <el-dialog title="磁盘扩容" :visible.sync="resizeDiskDialogVisible" width="480px">
          <el-form :model="resizeDiskForm" label-width="100px">
            <el-form-item label="设备">
              <el-tag size="small">{{ resizeDiskForm.device }}</el-tag>
              <span style="margin-left: 8px; color: #909399">{{ resizeDiskForm.disk_type === 'system' ? '系统盘' : '数据盘' }}</span>
            </el-form-item>
            <el-form-item label="当前大小">
              <span>{{ resizeDiskForm.current_size_gb }} GB</span>
            </el-form-item>
            <el-form-item label="新大小">
              <el-input-number v-model="resizeDiskForm.new_size_gb" :min="resizeDiskForm.current_size_gb + 1" :max="4000" :step="10" />
              <span style="margin-left: 8px">GB</span>
            </el-form-item>
            <el-alert type="warning" :closable="false" style="margin-top: 10px">
              <template slot="title">扩容操作不可逆，请确认新大小。VM内文件系统将自动扩展。</template>
            </el-alert>
          </el-form>
          <span slot="footer">
            <el-button @click="resizeDiskDialogVisible = false">取消</el-button>
            <el-button type="primary" :loading="resizeDiskLoading" @click="handleResizeDisk">确认扩容</el-button>
          </span>
        </el-dialog>
      </el-tab-pane>

      <!-- 快照 Tab -->
      <el-tab-pane label="快照" name="snapshot">
        <el-card class="info-card">
          <div slot="header" class="card-header-with-action">
            <span>快照管理</span>
            <el-tooltip placement="top" effect="dark">
              <div slot="content" style="max-width: 320px; line-height: 1.6">
                <div style="font-weight: bold; margin-bottom: 4px">创建快照</div>
                <div>为当前虚拟机制作磁盘快照，用于数据备份与故障恢复。</div>
                <div style="margin-top: 6px; font-weight: bold">Ceph RBD 存储：</div>
                <div>COW 写时复制，毫秒级完成，无需停机，支持无限增量快照。</div>
                <div style="margin-top: 6px; font-weight: bold">本地存储：</div>
                <div>全量导出到 Ceph，需冻结 VM（Suspend），冻结时间与磁盘大小相关：</div>
                <div style="margin-left: 8px">20GB → ~10-15秒 | 50GB → ~20-30秒 | 100GB+ → 1分钟以上</div>
                <div style="margin-top: 4px; color: #E6A23C">建议：生产 VM 优先使用 Ceph RBD 存储。</div>
              </div>
              <el-button
                type="primary"
                size="small"
                icon="el-icon-plus"
                @click="showSnapshotDialog"
                :disabled="vm.status !== 'running' && vm.status !== 'stopped'"
              >
                创建快照
              </el-button>
            </el-tooltip>
          </div>

          <el-alert
            v-if="vm.storage_type === 'ceph-rbd'"
            type="info"
            :closable="false"
            show-icon
            style="margin-bottom: 15px"
          >
            <template #default>
              Ceph RBD 存储的虚拟机使用 RBD 快照（支持创建、回滚、删除）。
            </template>
          </el-alert>

          <el-table v-if="snapshots.length > 0" :data="snapshots" border size="small" style="width: 100%">
            <el-table-column prop="name" label="名称" min-width="150">
              <template slot-scope="scope">
                <span style="font-weight: 500">{{ scope.row.name }}</span>
              </template>
            </el-table-column>
            <el-table-column prop="description" label="描述" min-width="200">
              <template slot-scope="scope">
                {{ scope.row.description || '-' }}
              </template>
            </el-table-column>
            <el-table-column prop="created_at" label="创建时间" width="180">
              <template slot-scope="scope">
                {{ formatDate(scope.row.created_at) }}
              </template>
            </el-table-column>
            <el-table-column label="操作" width="150" align="center">
              <template slot-scope="scope">
                <el-button
                  type="text"
                  size="mini"
                  @click="handleRevertSnapshot(scope.row)"
                  :disabled="vm.status !== 'stopped'"
                >
                  回滚
                </el-button>
                <el-button
                  type="text"
                  size="mini"
                  style="color: #F56C6C"
                  @click="handleDeleteSnapshot(scope.row)"
                >
                  删除
                </el-button>
              </template>
            </el-table-column>
          </el-table>

          <div v-if="snapshots.length === 0" class="empty-text">
            暂无快照
          </div>
        </el-card>
      </el-tab-pane>

      <!-- 网络 Tab -->
      <el-tab-pane label="网络" name="network">
        <el-card class="info-card">
          <div slot="header">
            <span>网络配置</span>
          </div>
          <el-descriptions :column="2" border>
            <el-descriptions-item label="网络模式">{{ getNetworkModeText(vm.network_mode) }}</el-descriptions-item>
            <el-descriptions-item label="桥接网络">{{ vm.bridge || '-' }}</el-descriptions-item>
            <el-descriptions-item label="IP地址">{{ vm.ip_address || '-' }}</el-descriptions-item>
            <el-descriptions-item label="MAC地址">{{ vm.mac_address || '-' }}</el-descriptions-item>
            <el-descriptions-item label="SSH端口">{{ vm.ssh_port || '-' }}</el-descriptions-item>
          </el-descriptions>
        </el-card>
      </el-tab-pane>
    </el-tabs>

    <!-- 创建快照对话框 -->
    <el-dialog
      title="创建快照"
      :visible.sync="snapshotDialogVisible"
      width="500px"
    >
      <el-form :model="snapshotForm" :rules="snapshotRules" ref="snapshotForm" label-width="100px">
        <el-form-item label="快照名称" prop="name">
          <el-input v-model="snapshotForm.name" placeholder="请输入快照名称" maxlength="64" />
        </el-form-item>
        <el-form-item label="描述" prop="description">
          <el-input
            v-model="snapshotForm.description"
            type="textarea"
            :rows="3"
            placeholder="请输入快照描述（可选）"
            maxlength="500"
          />
        </el-form-item>
      </el-form>
      <span slot="footer">
        <el-button @click="snapshotDialogVisible = false">取消</el-button>
        <el-button type="primary" @click="handleCreateSnapshotSubmit" :loading="creatingSnapshot">
          创建
        </el-button>
      </span>
    </el-dialog>

    <!-- 编辑备注对话框 -->
    <el-dialog
      title="编辑备注"
      :visible.sync="descriptionDialogVisible"
      width="500px"
    >
      <el-input
        v-model="descriptionForm"
        type="textarea"
        :rows="5"
        placeholder="请输入备注内容"
        maxlength="512"
        show-word-limit
      />
      <span slot="footer">
        <el-button @click="descriptionDialogVisible = false">取消</el-button>
        <el-button type="primary" @click="handleSaveDescription" :loading="savingDescription">
          保存
        </el-button>
      </span>
    </el-dialog>

    <!-- 制作镜像对话框 -->
    <el-dialog
      title="制作镜像"
      :visible.sync="makeImageDialogVisible"
      width="500px"
      :close-on-click-modal="!makingImage"
    >
      <el-alert
        type="warning"
        :closable="false"
        show-icon
        style="margin-bottom: 15px"
      >
        <template #default>
          将虚拟机 "{{ vm.name }}" 的磁盘制作为基础镜像，制作完成后可在创建虚拟机时选择该镜像。
        </template>
      </el-alert>
      <el-form :model="makeImageForm" :rules="makeImageRules" ref="makeImageForm" label-width="100px">
        <el-form-item label="镜像名称" prop="name">
          <el-input v-model="makeImageForm.name" placeholder="例如: my-app-base" maxlength="128" />
        </el-form-item>
        <el-form-item label="描述" prop="description">
          <el-input
            v-model="makeImageForm.description"
            type="textarea"
            :rows="3"
            placeholder="镜像描述（可选）"
            maxlength="500"
          />
        </el-form-item>
      </el-form>
      <div v-if="makingImage" style="text-align: center; padding: 10px 0; color: #E6A23C">
        <i class="el-icon-loading"></i> 正在制作镜像，请勿关闭页面（通常需要1-3分钟）...
      </div>
      <span slot="footer">
        <el-button @click="makeImageDialogVisible = false" :disabled="makingImage">取消</el-button>
        <el-button type="primary" @click="handleMakeImageSubmit" :loading="makingImage">
          确认制作
        </el-button>
      </span>
    </el-dialog>

    <!-- 规格变更对话框 -->
    <el-dialog title="规格变更" :visible.sync="specDialogVisible" width="500px" :close-on-click-modal="false">
      <div v-if="vm" style="margin-bottom: 15px">
        <el-descriptions :column="1" border size="small">
          <el-descriptions-item label="当前规格">
            {{ vm.cpu }} 核 / {{ formatMemory(vm.memory) }}
            <span v-if="vm.flavor_name">（{{ vm.flavor_name }}）</span>
          </el-descriptions-item>
        </el-descriptions>
      </div>
      <el-form :model="specForm" :rules="specRules" ref="specForm" label-width="100px">
        <el-form-item label="新规格" prop="flavor_id">
          <el-select v-model="specForm.flavor_id" placeholder="请选择新规格" style="width: 100%">
            <el-option
              v-for="f in specFlavors"
              :key="f.id"
              :label="f.display_name"
              :value="f.id"
            >
              <span>{{ f.display_name }}</span>
              <span style="float: right; color: #909399; font-size: 12px">
                {{ f.cpu }}核 / {{ formatMemory(f.memory) }}
              </span>
            </el-option>
          </el-select>
        </el-form-item>
      </el-form>
      <el-alert type="warning" :closable="false" show-icon style="margin-top: 10px">
        规格变更后需重新启动虚拟机才能生效。
      </el-alert>
      <span slot="footer">
        <el-button @click="specDialogVisible = false">取消</el-button>
        <el-button type="primary" @click="handleSpecChange" :loading="changingSpec">确认变更</el-button>
      </span>
    </el-dialog>

    <!-- 故障恢复对话框 -->
    <el-dialog title="故障恢复" :visible.sync="recoveryDialogVisible" width="560px" :close-on-click-modal="false">
      <div v-if="recoveryLoading" style="text-align: center; padding: 40px 0">
        <i class="el-icon-loading"></i> 加载恢复选项...
      </div>
      <template v-else-if="recoveryOptions">
        <!-- 存储提示 -->
        <el-alert
          v-if="recoveryOptions.storage_type === 'ceph-rbd'"
          type="success"
          :closable="false"
          show-icon
          style="margin-bottom: 15px"
        >
          <template #default>
            Ceph RBD 存储 — 磁盘数据安全，恢复后将保留所有数据。
          </template>
        </el-alert>
        <el-alert
          v-else-if="recoveryOptions.snapshots && recoveryOptions.snapshots.length > 0"
          type="success"
          :closable="false"
          show-icon
          style="margin-bottom: 15px"
        >
          <template #default>
            本地存储 — 将从所选快照恢复磁盘数据到目标节点，数据不会丢失。
          </template>
        </el-alert>
        <el-alert
          v-else
          type="error"
          :closable="false"
          show-icon
          style="margin-bottom: 15px"
        >
          <template #default>
            {{ recoveryOptions.data_loss_warning || '本地存储 — 恢复后磁盘数据将丢失。' }}
          </template>
        </el-alert>

        <!-- VM 资源信息 -->
        <el-descriptions :column="2" border size="small" style="margin-bottom: 15px">
          <el-descriptions-item label="虚拟机">{{ recoveryOptions.vm_name }}</el-descriptions-item>
          <el-descriptions-item label="CPU">{{ recoveryOptions.cpu_cores }} 核</el-descriptions-item>
          <el-descriptions-item label="内存">{{ formatMemory(recoveryOptions.memory_mb) }}</el-descriptions-item>
          <el-descriptions-item label="存储">{{ recoveryOptions.storage_type === 'ceph-rbd' ? 'Ceph RBD' : '本地存储' }}</el-descriptions-item>
        </el-descriptions>

        <!-- 目标节点选择 -->
        <el-form label-width="100px">
          <!-- 快照选择（本地存储有快照时显示） -->
          <el-form-item v-if="recoveryOptions.snapshots && recoveryOptions.snapshots.length > 0" label="恢复快照" required>
            <el-select
              v-model="recoveryForm.snapshot_id"
              placeholder="请选择快照"
              style="width: 100%"
            >
              <el-option
                v-for="snap in recoveryOptions.snapshots"
                :key="snap.snapshot_id"
                :label="snap.name + ' (' + snap.created_at + ')'"
                :value="snap.snapshot_id"
              >
                <span>{{ snap.name }}</span>
                <span style="float: right; color: #909399; font-size: 12px">{{ snap.created_at }}</span>
              </el-option>
            </el-select>
          </el-form-item>

          <el-form-item label="目标节点" required>
            <el-select
              v-model="recoveryForm.target_node"
              placeholder="请选择目标节点"
              style="width: 100%"
              filterable
              @change="recoveryForm.target_network = ''"
            >
              <el-option
                v-for="node in recoveryOptions.nodes"
                :key="node.node_name"
                :label="node.node_name"
                :value="node.node_name"
                :disabled="node.is_source_node || node.status !== 'ready'"
              >
                <span style="float: left">{{ node.node_name }}</span>
                <span v-if="node.is_source_node" style="float: right; color: #E6A23C; font-size: 12px">当前节点</span>
                <span v-else style="float: right; color: #909399; font-size: 12px">
                  {{ node.available_cores }}C / {{ (node.available_memory / 1024).toFixed(1) }}G
                </span>
              </el-option>
            </el-select>
          </el-form-item>

          <!-- 目标网络选择 -->
          <el-form-item v-if="selectedRecoveryNetworks.length > 0" label="目标网络" required>
            <el-select
              v-model="recoveryForm.target_network"
              placeholder="请选择目标网络"
              style="width: 100%"
            >
              <el-option
                v-for="net in selectedRecoveryNetworks"
                :key="net.network_name"
                :label="net.network_name + ' (' + net.bridge_name + ')'"
                :value="net.network_name"
              >
                <span>{{ net.network_name }}</span>
                <span style="float: right; color: #909399; font-size: 12px">{{ net.bridge_name }}</span>
              </el-option>
            </el-select>
          </el-form-item>

          <!-- 快照恢复提示 -->
          <el-alert
            v-if="recoveryOptions.snapshots && recoveryOptions.snapshots.length > 0 && recoveryForm.snapshot_id"
            type="warning"
            :closable="false"
            style="margin-bottom: 15px"
          >
            <template slot="title">
              基于当前快照恢复的虚拟机将以 Ceph RBD 存储类型在目标节点恢复。恢复完成后，该虚拟机的所有其他快照以及源节点上的旧虚拟机磁盘文件将被自动清理。
            </template>
          </el-alert>

          <!-- 跨网络恢复提示 -->
          <el-alert
            v-if="recoveryOptions.original_network && recoveryForm.target_network && recoveryForm.target_network !== recoveryOptions.original_network"
            type="info"
            :closable="false"
            style="margin-bottom: 15px"
          >
            <template slot="title">
              目标网络（{{ recoveryForm.target_network }}）与原网络（{{ recoveryOptions.original_network }}）不同，恢复后将自动通过 cloud-init 重新配置虚拟机网络（DHCP）。
            </template>
          </el-alert>

          <!-- 本地存储无快照时需要 root 密码 -->
          <el-form-item
            v-if="recoveryOptions.storage_type !== 'ceph-rbd' && !(recoveryOptions.snapshots && recoveryOptions.snapshots.length > 0 && recoveryForm.snapshot_id)"
            label="Root密码"
            required
          >
            <el-input
              v-model="recoveryForm.root_password"
              type="password"
              placeholder="请输入新的 root 密码"
              show-password
              minlength="6"
            />
          </el-form-item>
        </el-form>
      </template>
      <span slot="footer">
        <el-button @click="recoveryDialogVisible = false" :disabled="recoveryLoading">取消</el-button>
        <el-button
          type="primary"
          @click="handleDisasterRecover"
          :loading="recoveryLoading"
          :disabled="!recoveryForm.target_node"
        >确认恢复</el-button>
      </span>
    </el-dialog>

    <!-- 故障恢复进度对话框 -->
    <el-dialog
      title="故障恢复"
      :visible.sync="recoveryProgressDialogVisible"
      width="480px"
      :close-on-click-modal="false"
      :show-close="recoveryProgress.status === 'success' || recoveryProgress.status === 'error'"
      @close="stopRecoveryProgressPoll"
    >
      <div style="text-align: center; padding: 10px 0 20px">
        <el-progress
          :type="recoveryProgress.status === 'success' || recoveryProgress.status === 'error' ? 'circle' : 'line'"
          :percentage="recoveryProgress.percent"
          :status="recoveryProgress.status === 'success' ? 'success' : recoveryProgress.status === 'error' ? 'exception' : undefined"
          :stroke-width="recoveryProgress.status === 'success' || recoveryProgress.status === 'error' ? 6 : 18"
          style="margin: 0 auto"
        />
      </div>
      <el-descriptions :column="1" border size="small">
        <el-descriptions-item label="虚拟机">{{ vm.name }}</el-descriptions-item>
        <el-descriptions-item label="目标节点">{{ recoveryProgress.targetNode }}</el-descriptions-item>
        <el-descriptions-item label="当前状态">
          <el-tag :type="statusTagType(recoveryProgress.status)" size="small">{{ recoveryProgress.statusText }}</el-tag>
        </el-descriptions-item>
        <el-descriptions-item v-if="recoveryProgress.startTime" label="已耗时">
          {{ recoveryElapsedTime }}
        </el-descriptions-item>
      </el-descriptions>
      <span slot="footer">
        <el-button
          v-if="recoveryProgress.status === 'success' || recoveryProgress.status === 'error'"
          type="primary"
          @click="recoveryProgressDialogVisible = false; stopRecoveryProgressPoll(); fetchData()"
        >
          {{ recoveryProgress.status === 'success' ? '完成' : '关闭' }}
        </el-button>
      </span>
    </el-dialog>
  </div>
</template>

<script>
import {
  getVM,
  startVM,
  stopVM,
  restartVM,
  deleteVM,
  forceDeleteVM,
  restoreVM,
  getVMSnapshots,
  createVMSnapshot,
  revertVMSnapshot,
  deleteVMSnapshot,
  updateVM,
  updateVMDescription,
  makeImageFromVM,
  addVMDataDisk,
  resizeVMDisk,
  getVMRecoveryOptions,
  disasterRecoverVM
} from '@/api/cloud/vm'
import { getEnabledFlavors } from '@/api/cloud/flavor'
import { mapGetters } from 'vuex'
import dayjs from 'dayjs'

export default {
  name: 'VMDetail',
  data() {
    return {
      activeTab: 'overview',
      vm: {},
      snapshots: [],
      loading: false,
      starting: false,
      stopping: false,
      restarting: false,
      deleting: false,
      forceDeleting: false,
      restoring: false,
      syncing: false,

      // 快照相关
      snapshotDialogVisible: false,
      creatingSnapshot: false,
      snapshotForm: {
        name: '',
        description: ''
      },
      snapshotRules: {
        name: [
          { required: true, message: '请输入快照名称', trigger: 'blur' },
          { min: 1, max: 64, message: '长度在 1 到 64 个字符', trigger: 'blur' }
        ]
      },

      // 备注相关
      descriptionDialogVisible: false,
      descriptionForm: '',
      savingDescription: false,

      // 规格变更相关
      specDialogVisible: false,
      changingSpec: false,
      specFlavors: [],
      specForm: {
        flavor_id: null
      },
      specRules: {
        flavor_id: [{ required: true, message: '请选择新规格', trigger: 'change' }]
      },

      // 制作镜像相关
      makeImageDialogVisible: false,
      makingImage: false,
      makeImageForm: {
        name: '',
        description: ''
      },
      makeImageRules: {
        name: [
          { required: true, message: '请输入镜像名称', trigger: 'blur' },
          { min: 2, max: 128, message: '长度在 2 到 128 个字符', trigger: 'blur' }
        ]
      },

      // 磁盘管理相关
      addDiskDialogVisible: false,
      addDiskForm: {
        size_gb: 50,
        auto_mount: true,
        mount_path: ''
      },
      addDiskLoading: false,
      resizeDiskDialogVisible: false,
      resizeDiskForm: {
        disk_id: null,
        device: '',
        disk_type: '',
        current_size_gb: 0,
        new_size_gb: 0
      },
      resizeDiskLoading: false,

      // 故障恢复相关
      recoveryDialogVisible: false,
      recoveryLoading: false,
      recoveryOptions: null,
      recoveryForm: {
        target_node: '',
        root_password: '',
        target_network: ''
      },

      // 故障恢复进度
      recoveryProgressDialogVisible: false,
      recoveryProgress: {
        percent: 0,
        status: 'scheduling', // scheduling / running / success / error
        statusText: '任务调度中...',
        targetNode: '',
        startTime: null
      },
      recoveryProgressTimer: null
    }
  },

  computed: {
    ...mapGetters(['hasPermission']),
    // 所有磁盘（系统盘 + 数据盘）- 完全来自 API 返回的 data_disks
    allDisks() {
      const disks = []
      if (this.vm.data_disks && this.vm.data_disks.length > 0) {
        let dataIdx = 0
        this.vm.data_disks.forEach(disk => {
          const isData = disk.disk_type === 'data'
          disks.push({
            id: disk.id,
            device: disk.device || (disk.disk_type === 'system' ? 'vda' : '-'),
            disk_type: disk.disk_type || 'data',
            size_gb: disk.size_gb,
            disk_path: disk.disk_path || '-',
            storage_type: disk.storage_type || this.vm.storage_type || 'local',
            format: disk.format || 'qcow2',
            auto_mount: disk.auto_mount || false,
            mount_path: disk.mount_path || (disk.disk_type === 'system' ? '/' : ''),
            diskIndex: isData ? ++dataIdx : 0
          })
        })
      } else {
        // 兼容旧数据：没有 data_disks 时从 VM 基本字段构建系统盘
        if (this.vm.disk_size) {
          disks.push({
            device: 'vda',
            disk_type: 'system',
            size_gb: Math.round(this.vm.disk_size / 1024),
            disk_path: this.vm.disk_path || '-',
            storage_type: this.vm.storage_type || 'local',
            format: 'qcow2',
            auto_mount: false,
            mount_path: '/'
          })
        }
      }
      return disks
    },
    // 仅数据盘
    dataDisks() {
      return this.allDisks.filter(d => d.disk_type === 'data')
    },
    // 自动挂载的数据盘
    autoMountDisks() {
      return this.dataDisks.filter(d => d.auto_mount)
    },
    // 需手动挂载的数据盘
    manualMountDisks() {
      return this.dataDisks.filter(d => !d.auto_mount)
    },
    recoveryElapsedTime() {
      if (!this.recoveryProgress.startTime) return ''
      const s = Math.floor((Date.now() - this.recoveryProgress.startTime) / 1000)
      if (s < 60) return `${s}秒`
      return `${Math.floor(s / 60)}分${s % 60}秒`
    },
    // 当前选中目标节点上的可用网络
    selectedRecoveryNetworks() {
      if (!this.recoveryOptions || !this.recoveryForm.target_node) return []
      const node = this.recoveryOptions.nodes.find(n => n.node_name === this.recoveryForm.target_node)
      return node ? (node.networks || []) : []
    }
  },

  mounted() {
    this.fetchData()
  },

  methods: {
    statusTagType(status) {
      const map = { scheduling: 'warning', running: '', success: 'success', error: 'danger' }
      return map[status] || 'info'
    },
    async fetchData() {
      this.loading = true
      try {
        const id = this.$route.params.id
        const vm = await getVM(id)
        this.vm = vm
        this.fetchSnapshots()
      } catch (error) {
        this.$message.error('获取虚拟机信息失败')
        console.error(error)
      } finally {
        this.loading = false
      }
    },

    async fetchSnapshots() {
      try {
        const id = this.$route.params.id
        const snapshots = await getVMSnapshots(id)
        this.snapshots = snapshots || []
      } catch (error) {
        console.error('Failed to fetch snapshots:', error)
      }
    },

    async handleStart() {
      try {
        await this.$confirm(`确定要启动虚拟机 "${this.vm.name}" 吗？`, '启动确认', {
          type: 'info'
        })
        this.starting = true
        await startVM(this.vm.id)
        this.$message.success('启动成功')
        this.fetchData()
      } catch (error) {
        if (error !== 'cancel') {
          const msg = error.response?.data?.message || error.message || '启动失败'
          this.$message.error(msg)
        }
      } finally {
        this.starting = false
      }
    },

    async handleStop() {
      try {
        await this.$confirm('确定要停止虚拟机吗？', '提示', { type: 'warning' })
        this.stopping = true
        await stopVM(this.vm.id)
        this.$message.success('停止成功')
        this.fetchData()
      } catch (error) {
        if (error !== 'cancel') {
          const msg = error.response?.data?.message || error.message || '停止失败'
          this.$message.error(msg)
        }
      } finally {
        this.stopping = false
      }
    },

    async handleRestart() {
      try {
        await this.$confirm('确定要重启虚拟机吗？', '提示', { type: 'warning' })
        this.restarting = true
        await restartVM(this.vm.id)
        this.$message.success('重启成功')
        this.fetchData()
      } catch (error) {
        if (error !== 'cancel') {
          const msg = error.response?.data?.message || error.message || '重启失败'
          this.$message.error(msg)
        }
      } finally {
        this.restarting = false
      }
    },

    async handleDelete() {
      if (this.vm.status === 'running') {
        this.$message.warning('请先停止虚拟机再进行删除操作')
        return
      }
      try {
        await this.$confirm(
          `删除后虚拟机 "${this.vm.name}" 将进入3小时冷静期，期间可以恢复。确定要删除吗？`,
          '删除确认',
          { type: 'warning' }
        )
        this.deleting = true
        await deleteVM(this.vm.id)
        this.$message.success('虚拟机已进入删除冷静期')
        this.fetchData()
      } catch (error) {
        if (error !== 'cancel') {
          const msg = error.response?.data?.message || error.message || '删除失败'
          this.$message.error(msg)
        }
      } finally {
        this.deleting = false
      }
    },

    async handleRestore() {
      this.restoring = true
      try {
        await restoreVM(this.vm.id)
        this.$message.success('恢复成功')
        this.fetchData()
      } catch (error) {
        const msg = error.response?.data?.message || error.message || '恢复失败'
        this.$message.error(msg)
      } finally {
        this.restoring = false
      }
    },

    async handleForceDelete() {
      try {
        await this.$confirm(
          `确定要彻底删除虚拟机 "${this.vm.name}" 吗？此操作不可恢复，虚拟机的所有数据将被永久删除。<br/><strong style="color:#E6A23C">该虚拟机关联的端口映射也将一并删除。</strong>`,
          '彻底删除确认',
          {
            dangerouslyUseHTMLString: true,
            type: 'error',
            confirmButtonText: '彻底删除',
            cancelButtonText: '取消'
          }
        )
        this.forceDeleting = true
        const res = await forceDeleteVM(this.vm.id)
        const msg = res.data?.data?.message || '虚拟机已彻底删除'
        this.$message.success(msg)
        this.$router.push('/cloud/vms')
      } catch (error) {
        if (error !== 'cancel') {
          const msg = error.response?.data?.message || error.message || '彻底删除失败'
          this.$message.error(msg)
        }
      } finally {
        this.forceDeleting = false
      }
    },

    // 故障恢复
    async showRecoveryDialog() {
      this.recoveryLoading = true
      this.recoveryDialogVisible = true
      this.recoveryForm = { target_node: '', root_password: '', target_network: '', snapshot_id: '' }
      this.recoveryOptions = null
      try {
        const res = await getVMRecoveryOptions(this.vm.id)
        this.recoveryOptions = res.data || res
        // 本地存储无快照时，不允许恢复
        if (this.recoveryOptions && !this.recoveryOptions.eligible) {
          this.recoveryDialogVisible = false
          this.$message.warning(this.recoveryOptions.no_snapshot_reason || '该虚拟机无法进行故障恢复')
        }
      } catch (error) {
        const msg = error.response?.data?.message || error.message || '获取恢复选项失败'
        this.$message.error(msg)
        this.recoveryDialogVisible = false
      } finally {
        this.recoveryLoading = false
      }
    },

    async handleDisasterRecover() {
      if (!this.recoveryForm.target_node) {
        this.$message.warning('请选择目标节点')
        return
      }
      // 本地存储有快照时必须选择快照
      const hasSnapshots = this.recoveryOptions && this.recoveryOptions.snapshots && this.recoveryOptions.snapshots.length > 0
      if (this.recoveryOptions && this.recoveryOptions.storage_type !== 'ceph-rbd') {
        if (hasSnapshots && !this.recoveryForm.snapshot_id) {
          this.$message.warning('请选择恢复快照')
          return
        }
        if (!hasSnapshots && !this.recoveryForm.root_password) {
          this.$message.warning('本地存储恢复必须提供 root 密码')
          return
        }
      }
      // 确认提示
      let confirmMsg = ''
      if (this.recoveryOptions.storage_type === 'ceph-rbd') {
        confirmMsg = `确定要将虚拟机 "${this.vm.name}" 恢复到节点 "${this.recoveryForm.target_node}" 吗？Ceph RBD 数据将保留。`
      } else if (hasSnapshots) {
        confirmMsg = `确定要从快照恢复虚拟机 "${this.vm.name}" 到节点 "${this.recoveryForm.target_node}" 吗？恢复后将以 Ceph RBD 存储，所有其他快照及源节点旧磁盘将自动清理。`
      } else {
        confirmMsg = `确定要将虚拟机 "${this.vm.name}" 恢复到节点 "${this.recoveryForm.target_node}" 吗？本地存储恢复后数据将丢失！`
      }
      try {
        await this.$confirm(confirmMsg, '故障恢复确认', { type: 'warning', confirmButtonText: '确认恢复', cancelButtonText: '取消' })
      } catch (e) {
        return // 用户取消
      }

      this.recoveryLoading = true
      try {
        await disasterRecoverVM(this.vm.id, this.recoveryForm)
        this.recoveryDialogVisible = false

        // 显示进度弹窗
        this.recoveryProgress = {
          percent: 10,
          status: 'scheduling',
          statusText: '任务调度中，等待Nomad分配节点...',
          targetNode: this.recoveryForm.target_node,
          startTime: Date.now()
        }
        this.recoveryProgressDialogVisible = true
        this.startRecoveryProgressPoll()
      } catch (error) {
        const msg = error.response?.data?.message || error.message || '故障恢复失败'
        this.$message.error(msg)
      } finally {
        this.recoveryLoading = false
      }
    },

    startRecoveryProgressPoll() {
      this.stopRecoveryProgressPoll()
      this.recoveryProgressTimer = setInterval(async () => {
        try {
          const vm = await getVM(this.vm.id)
          const status = vm.status
          const p = this.recoveryProgress
          const elapsed = (Date.now() - p.startTime) / 1000

          if (status === 'running') {
            p.percent = 100
            p.status = 'success'
            p.statusText = '虚拟机已成功启动'
            this.stopRecoveryProgressPoll()
            this.vm = vm
          } else if (status === 'error') {
            p.status = 'error'
            p.statusText = '恢复失败，请查看日志排查'
            this.stopRecoveryProgressPoll()
            this.vm = vm
          } else if (status === 'scheduling' || status === 'created') {
            p.percent = Math.min(10 + Math.floor(elapsed / 3), 70)
            p.statusText = status === 'scheduling'
              ? '任务调度中，等待Nomad分配节点...'
              : '磁盘创建中，正在准备虚拟机...'
          } else if (status === 'stopped') {
            p.percent = 85
            p.statusText = '虚拟机已创建，等待启动...'
          }
        } catch (e) {
          // 忽略轮询错误
        }
      }, 3000)
    },

    stopRecoveryProgressPoll() {
      if (this.recoveryProgressTimer) {
        clearInterval(this.recoveryProgressTimer)
        this.recoveryProgressTimer = null
      }
    },

    async handleSync() {
      this.syncing = true
      try {
        await this.fetchData()
        this.$message.success('状态已同步')
      } finally {
        this.syncing = false
      }
    },

    handleConsole() {
      this.$router.push(`/cloud/vms/${this.vm.id}/console`)
    },

    // 快照相关方法
    showSnapshotDialog() {
      this.snapshotForm = {
        name: `snapshot-${dayjs().format('YYYYMMDD-HHmmss')}`,
        description: ''
      }
      this.snapshotDialogVisible = true
    },

    handleCreateSnapshot() {
      this.showSnapshotDialog()
    },

    async handleCreateSnapshotSubmit() {
      try {
        await this.$refs.snapshotForm.validate()
      } catch (error) {
        return
      }

      this.creatingSnapshot = true
      try {
        await createVMSnapshot(this.vm.id, this.snapshotForm)
        this.$message.success('快照创建成功')
        this.snapshotDialogVisible = false
        this.fetchSnapshots()
      } catch (error) {
        const msg = error.response?.data?.message || error.message || '创建快照失败'
        this.$message.error(msg)
      } finally {
        this.creatingSnapshot = false
      }
    },

    async handleRevertSnapshot(snapshot) {
      try {
        await this.$confirm(
          `确定要回滚到快照 "${snapshot.name}" 吗？当前状态将丢失。`,
          '回滚快照',
          { type: 'warning' }
        )
        await revertVMSnapshot(this.vm.id, snapshot.id)
        this.$message.success('快照回滚成功')
        this.fetchData()
      } catch (error) {
        if (error !== 'cancel') {
          const msg = error.response?.data?.message || error.message || '恢复快照失败'
          this.$message.error(msg)
        }
      }
    },

    async handleDeleteSnapshot(snapshot) {
      try {
        await this.$confirm(`确定要删除快照 "${snapshot.name}" 吗？`, '删除快照', { type: 'warning' })
        await deleteVMSnapshot(this.vm.id, snapshot.id)
        this.$message.success('快照删除成功')
        this.fetchSnapshots()
      } catch (error) {
        if (error !== 'cancel') {
          const msg = error.response?.data?.message || error.message || '删除快照失败'
          this.$message.error(msg)
        }
      }
    },

    // 备注相关方法
    showDescriptionDialog() {
      this.descriptionForm = this.vm.description || ''
      this.descriptionDialogVisible = true
    },

    async handleSaveDescription() {
      this.savingDescription = true
      try {
        await updateVMDescription(this.vm.id, { description: this.descriptionForm })
        this.$message.success('备注更新成功')
        this.descriptionDialogVisible = false
        this.fetchData()
      } catch (error) {
        const msg = error.response?.data?.message || error.message || '更新备注失败'
        this.$message.error(msg)
      } finally {
        this.savingDescription = false
      }
    },

    // 规格变更相关方法
    async showSpecDialog() {
      try {
        const res = await getEnabledFlavors()
        this.specFlavors = res || []
        this.specForm.flavor_id = this.vm.flavor_id || null
        this.specDialogVisible = true
      } catch (error) {
        this.$message.error('获取规格列表失败')
      }
    },
    async handleSpecChange() {
      try {
        await this.$refs.specForm.validate()
      } catch { return }
      const flavor = this.specFlavors.find(f => f.id === this.specForm.flavor_id)
      if (!flavor) return
      try {
        await this.$confirm(
          `确定将规格变更为 ${flavor.display_name}（${flavor.cpu}核 / ${this.formatMemory(flavor.memory)}）？`,
          '规格变更确认',
          { type: 'warning' }
        )
      } catch { return }
      this.changingSpec = true
      try {
        await updateVM(this.vm.id, { flavor_id: this.specForm.flavor_id })
        this.$message.success('规格变更成功，启动后生效')
        this.specDialogVisible = false
        this.fetchData()
      } catch (error) {
        this.$message.error(error.response?.data?.message || '规格变更失败')
      } finally {
        this.changingSpec = false
      }
    },
    formatMemory(mb) {
      if (!mb) return '-'
      if (mb >= 1024) return (mb / 1024).toFixed(mb % 1024 === 0 ? 0 : 1) + ' GB'
      return mb + ' MB'
    },

    // 磁盘管理相关方法
    showAddDiskDialog() {
      this.addDiskForm = {
        size_gb: 50,
        auto_mount: true,
        mount_path: ''
      }
      this.addDiskDialogVisible = true
    },

    async handleAddDisk() {
      if (!this.addDiskForm.size_gb || this.addDiskForm.size_gb < 1) {
        this.$message.warning('请输入有效的磁盘大小')
        return
      }
      this.addDiskLoading = true
      try {
        await addVMDataDisk(this.vm.id, this.addDiskForm)
        this.$message.success('数据盘添加成功')
        this.addDiskDialogVisible = false
        this.fetchData()
      } catch (error) {
        const msg = error.response?.data?.message || error.message || '添加数据盘失败'
        this.$message.error(msg)
      } finally {
        this.addDiskLoading = false
      }
    },

    showResizeDiskDialog(disk) {
      this.resizeDiskForm = {
        disk_id: disk.id,
        device: disk.device,
        disk_type: disk.disk_type,
        current_size_gb: disk.size_gb,
        new_size_gb: disk.size_gb + 10
      }
      this.resizeDiskDialogVisible = true
    },

    async handleResizeDisk() {
      if (!this.resizeDiskForm.new_size_gb || this.resizeDiskForm.new_size_gb <= this.resizeDiskForm.current_size_gb) {
        this.$message.warning('新大小必须大于当前大小')
        return
      }
      this.resizeDiskLoading = true
      try {
        await resizeVMDisk(this.vm.id, this.resizeDiskForm.disk_id, {
          size_gb: this.resizeDiskForm.new_size_gb
        })
        this.$message.success('磁盘扩容成功')
        this.resizeDiskDialogVisible = false
        this.fetchData()
      } catch (error) {
        const msg = error.response?.data?.message || error.message || '磁盘扩容失败'
        this.$message.error(msg)
      } finally {
        this.resizeDiskLoading = false
      }
    },

    // 制作镜像相关方法
    showMakeImageDialog() {
      this.makeImageForm = {
        name: '',
        description: ''
      }
      this.makeImageDialogVisible = true
    },

    async handleMakeImageSubmit() {
      try {
        await this.$refs.makeImageForm.validate()
      } catch (error) {
        return
      }

      this.makingImage = true
      try {
        const res = await makeImageFromVM(this.vm.id, this.makeImageForm)
        const data = res.data || res
        this.$message.success(data.message || '镜像制作成功')
        this.makeImageDialogVisible = false
      } catch (error) {
        const msg = error.response?.data?.message || error.message || '制作镜像失败'
        this.$message.error(msg)
      } finally {
        this.makingImage = false
      }
    },

    // 格式化方法
    formatDate(date) {
      if (!date) return '-'
      return dayjs(date).format('YYYY-MM-DD HH:mm:ss')
    },

    formatMemory(mb) {
      if (!mb) return '-'
      if (mb >= 1024) {
        return `${(mb / 1024).toFixed(1)} GB`
      }
      return `${mb} MB`
    },

    formatDiskSizeGB(sizeInMB) {
      if (!sizeInMB) return '0 GB'
      const gb = sizeInMB / 1024
      if (gb >= 1024) {
        return `${(gb / 1024).toFixed(1).replace(/\.0$/, '')} TB`
      }
      return `${Math.round(gb)} GB`
    },

    getStatusType(status) {
      const types = {
        scheduling: '',
        running: 'success',
        stopped: 'info',
        created: 'info',
        pending_delete: 'danger',
        error: 'danger'
      }
      return types[status] || 'info'
    },

    getStatusText(status) {
      const texts = {
        scheduling: '调度中',
        running: '运行中',
        stopped: '已停止',
        created: '已创建',
        pending_delete: '待删除',
        error: '错误'
      }
      return texts[status] || status
    },

    getNetworkModeText(mode) {
      const texts = {
        bridge: '桥接模式',
        nat: 'NAT模式',
        isolated: '隔离模式'
      }
      return texts[mode] || mode
    }
  }
}
</script>

<style scoped>
.vm-detail {
  padding: 20px;
}

.page-header {
  display: flex;
  justify-content: space-between;
  align-items: center;
  margin-bottom: 20px;
}

.header-left {
  display: flex;
  align-items: center;
}

.header-left h2 {
  margin: 0 0 0 12px;
}

.header-actions {
  display: flex;
  gap: 10px;
}

.info-card {
  margin-bottom: 20px;
}

.card-header-with-action {
  display: flex;
  justify-content: space-between;
  align-items: center;
}

.empty-text {
  color: #909399;
  text-align: center;
  padding: 20px;
}

.quick-actions {
  display: flex;
  flex-direction: column;
  gap: 10px;
}

.action-btn {
  width: 100%;
  display: flex;
  align-items: center;
  justify-content: flex-start;
  padding: 12px 16px;
  text-align: left;
}

.action-btn i {
  margin-right: 10px;
  font-size: 18px;
}
</style>
