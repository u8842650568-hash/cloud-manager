<template>
  <div class="vm-list">
    <div class="page-header">
      <h2>虚拟机管理</h2>
      <div class="header-actions">
        <el-select v-model="filters.project_id" placeholder="选择项目" clearable @change="fetchData" style="width: 200px; margin-right: 10px">
          <el-option v-for="p in projects" :key="p.id" :label="p.display_name" :value="p.id"></el-option>
        </el-select>
        <el-select v-model="filters.status" placeholder="状态筛选" clearable @change="fetchData" style="width: 120px; margin-right: 10px">
          <el-option label="调度中" value="scheduling"></el-option>
          <el-option label="运行中" value="running"></el-option>
          <el-option label="已停止" value="stopped"></el-option>
        </el-select>
        <el-button @click="handleSyncLibvirt" :loading="syncing" v-if="hasPermission('vm:create:write')">
          <i class="el-icon-refresh"></i> 同步 Libvirt
        </el-button>
        <el-button type="primary" @click="handleCreate" v-if="hasPermission('vm:create:write')">
          <i class="el-icon-plus"></i> 创建虚拟机
        </el-button>
        <el-button type="success" @click="handleBatchCreate" v-if="hasPermission('vm:create:write')">
          <i class="el-icon-upload2"></i> 批量创建
        </el-button>
        <el-button @click="handleExport" :loading="exporting">
          <i class="el-icon-download"></i> 导出
        </el-button>
      </div>
    </div>

    <el-alert
      v-if="vms.length === 0 && !loading"
      type="info"
      :closable="false"
      show-icon
      style="margin-bottom: 16px"
    >
      <template #title>
        暂无虚拟机数据
      </template>
      点击「同步 Libvirt」按钮从 libvirt 导入现有虚拟机，或点击「创建虚拟机」新建虚拟机。
    </el-alert>

    <!-- Batch toolbar -->
    <div v-if="selectedVMs.length > 0" class="batch-toolbar">
      <span class="batch-info">已选择 <strong>{{ selectedVMs.length }}</strong> 台虚拟机</span>
      <el-button size="small" type="success" @click="handleBatchAction('start')" v-if="hasPermission('vm:start:write')">批量启动</el-button>
      <el-button size="small" type="warning" @click="handleBatchAction('stop')" v-if="hasPermission('vm:stop:write')">批量停止</el-button>
      <el-button size="small" type="warning" @click="handleBatchAction('force-stop')" v-if="hasPermission('vm:stop:write')">批量强制停止</el-button>
      <el-button size="small" @click="handleBatchAction('restart')" v-if="hasPermission('vm:restart:write')">批量重启</el-button>
      <el-button size="small" type="danger" @click="handleBatchAction('delete')" v-if="hasPermission('vm:delete:write')">批量删除</el-button>
    </div>

    <el-table :data="vms" v-loading="loading" style="width: 100%" @selection-change="handleSelectionChange">
      <el-table-column type="selection" width="45"></el-table-column>
      <el-table-column type="index" label="#" width="50"></el-table-column>
      <el-table-column prop="name" label="名称" min-width="150"></el-table-column>
      <el-table-column prop="project_name" label="项目" width="120"></el-table-column>
      <el-table-column label="状态" width="100">
        <template slot-scope="scope">
          <el-tag :type="getStatusType(scope.row.status)" size="small">
            {{ getStatusText(scope.row.status) }}
          </el-tag>
        </template>
      </el-table-column>
      <el-table-column label="配置" width="200">
        <template slot-scope="scope">
          {{ scope.row.cpu }}核 / {{ formatMemory(scope.row.memory) }} / {{ formatDisk(scope.row.disk_size) }}
        </template>
      </el-table-column>
      <el-table-column label="镜像来源" width="150">
        <template slot-scope="scope">
          <span v-if="scope.row.template_name">{{ scope.row.template_name }}</span>
          <span v-else-if="scope.row.image_name">{{ scope.row.image_name }}</span>
          <span v-else style="color: #909399">-</span>
        </template>
      </el-table-column>
      <el-table-column prop="ip_address" label="IP地址" width="130"></el-table-column>
      <el-table-column prop="node_name" label="运行节点" width="120"></el-table-column>
      <el-table-column label="操作" width="280" fixed="right">
        <template slot-scope="scope">
          <el-button type="text" size="small" @click="handleView(scope.row)">详情</el-button>
          <el-button type="text" size="small" @click="handleConsole(scope.row)" v-if="scope.row.status === 'running'">控制台</el-button>
          <template v-if="scope.row.status !== 'pending_delete'">
            <el-button type="text" size="small" @click="handleStart(scope.row)" v-if="scope.row.status !== 'running'" :loading="scope.row._starting">启动</el-button>
            <el-button type="text" size="small" @click="handleStop(scope.row)" v-if="scope.row.status === 'running'" :loading="scope.row._stopping">停止</el-button>
            <el-button type="text" size="small" style="color: #E6A23C" @click="handleForceStop(scope.row)" v-if="scope.row.status === 'running'" :loading="scope.row._forceStopping">强制停止</el-button>
            <el-button type="text" size="small" @click="handleRestart(scope.row)" v-if="scope.row.status === 'running'" :loading="scope.row._restarting">重启</el-button>
            <el-button type="text" size="small" @click="handleDelete(scope.row)" v-if="hasPermission('vm:delete:write')">删除</el-button>
          </template>
        </template>
      </el-table-column>
    </el-table>

    <el-pagination
      @size-change="handleSizeChange"
      @current-change="handleCurrentChange"
      :current-page="pagination.page"
      :page-sizes="[10, 20, 50, 100]"
      :page-size="pagination.pageSize"
      layout="total, sizes, prev, pager, next, jumper"
      :total="pagination.total"
      class="pagination"
    >
    </el-pagination>
  </div>
</template>

<script>
import { getVMList, startVM, stopVM, forceStopVM, restartVM, deleteVM, syncLibvirtVMs,
  batchStartVMs, batchStopVMs, batchForceStopVMs, batchRestartVMs, batchDeleteVMs, batchForceDeleteVMs } from '@/api/cloud'
import { getProjectList } from '@/api/cloud'
import { mapGetters } from 'vuex'
import * as XLSX from 'xlsx'

export default {
  name: 'VMList',
  data() {
    return {
      vms: [],
      projects: [],
      loading: false,
      syncing: false,
      exporting: false,
      filters: {
        project_id: null,
        status: ''
      },
      selectedVMs: [],
      pagination: {
        page: 1,
        pageSize: 10,
        total: 0
      }
    }
  },
  computed: {
    ...mapGetters(['hasPermission'])
  },
  mounted() {
    this.fetchData()
    this.fetchProjects()
  },
  methods: {
    formatMemory(mb) {
      if (!mb) return '0 MB'
      if (mb >= 1024) return `${(mb / 1024).toFixed(0)}GB`
      return `${mb}MB`
    },
    formatDisk(sizeInMB) {
      if (!sizeInMB) return '0 GB'
      const gb = sizeInMB / 1024
      if (gb >= 1024) return `${(gb / 1024).toFixed(1).replace(/\.0$/, '')}TB`
      return `${Math.round(gb)}GB`
    },
    async fetchData() {
      this.loading = true
      try {
        const { items, total } = await getVMList({
          page: this.pagination.page,
          pageSize: this.pagination.pageSize,
          ...this.filters
        })
        this.vms = items.map(vm => ({ ...vm, _starting: false, _stopping: false, _restarting: false }))
        this.pagination.total = total
      } catch (error) {
        this.$message.error('获取虚拟机列表失败')
      } finally {
        this.loading = false
      }
    },
    async fetchProjects() {
      try {
        const { items } = await getProjectList({ page: 1, pageSize: 1000 })
        this.projects = items
      } catch (error) {
        console.error('Failed to fetch projects:', error)
      }
    },
    async handleSyncLibvirt() {
      this.syncing = true
      try {
        const result = await syncLibvirtVMs(this.filters.project_id || 1)
        this.$message.success(result.message || '同步完成')
        this.fetchData()
      } catch (error) {
        const msg = error.response?.data?.message || error.message || '同步失败'
        this.$message.error(msg)
      } finally {
        this.syncing = false
      }
    },
    handleCreate() {
      this.$router.push('/cloud/vms/create')
    },
    handleBatchCreate() {
      this.$router.push('/cloud/vms/batch-create')
    },
    handleView(row) {
      this.$router.push(`/cloud/vms/${row.id}`)
    },
    handleConsole(row) {
      this.$router.push(`/cloud/vms/${row.id}/console`)
    },
    async handleStart(row) {
      try {
        await this.$confirm(`确定要启动虚拟机 "${row.name}" 吗？`, '启动确认', {
          type: 'info'
        })
        this.$set(row, '_starting', true)
        await startVM(row.id)
        this.$message.success('启动成功')
        this.fetchData()
      } catch (error) {
        if (error !== 'cancel') {
          const msg = error.response?.data?.message || error.message || '启动失败'
          this.$message.error(msg)
        }
      } finally {
        this.$set(row, '_starting', false)
      }
    },
    async handleStop(row) {
      try {
        await this.$confirm(`确定要停止虚拟机 "${row.name}" 吗？停止后虚拟机内的服务将不可用。`, '停止确认', {
          type: 'warning'
        })
        this.$set(row, '_stopping', true)
        await stopVM(row.id)
        this.$message.success('停止成功')
        this.fetchData()
      } catch (error) {
        if (error !== 'cancel') {
          const msg = error.response?.data?.message || error.message || '停止失败'
          this.$message.error(msg)
        }
      } finally {
        this.$set(row, '_stopping', false)
      }
    },
    async handleForceStop(row) {
      try {
        await this.$confirm(`确定要强制停止虚拟机 "${row.name}" 吗？强制停止等同于断电，可能导致数据丢失！`, '强制停止确认', {
          type: 'warning',
          confirmButtonText: '强制停止',
          confirmButtonClass: 'el-button--warning'
        })
        this.$set(row, '_forceStopping', true)
        await forceStopVM(row.id)
        this.$message.success('强制停止成功')
        this.fetchData()
      } catch (error) {
        if (error !== 'cancel') {
          const msg = error.response?.data?.message || error.message || '强制停止失败'
          this.$message.error(msg)
        }
      } finally {
        this.$set(row, '_forceStopping', false)
      }
    },
    async handleRestart(row) {
      try {
        await this.$confirm(`确定要重启虚拟机 "${row.name}" 吗？重启过程中服务将短暂中断。`, '重启确认', {
          type: 'warning'
        })
        this.$set(row, '_restarting', true)
        await restartVM(row.id)
        this.$message.success('重启成功')
        this.fetchData()
      } catch (error) {
        if (error !== 'cancel') {
          const msg = error.response?.data?.message || error.message || '重启失败'
          this.$message.error(msg)
        }
      } finally {
        this.$set(row, '_restarting', false)
      }
    },
    async handleDelete(row) {
      if (row.status === 'running') {
        this.$message.warning('请先停止虚拟机再进行删除操作')
        return
      }
      try {
        await this.$confirm(
          `确定要删除虚拟机 "${row.name}" 吗？删除后将进入3小时冷静期，期间可以恢复。`,
          '删除确认',
          { type: 'warning' }
        )
        await deleteVM(row.id)
        this.$message.success('虚拟机已进入删除冷静期')
        this.fetchData()
      } catch (error) {
        if (error !== 'cancel') {
          const msg = error.response?.data?.message || error.message || '删除失败'
          this.$message.error(msg)
        }
      }
    },
    handleSizeChange(size) {
      this.pagination.pageSize = size
      this.fetchData()
    },
    handleCurrentChange(page) {
      this.pagination.page = page
      this.fetchData()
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
    async handleExport() {
      this.exporting = true
      try {
        const { items } = await getVMList({ page: 1, pageSize: 1000, ...this.filters })
        if (!items || items.length === 0) {
          this.$message.warning('没有可导出的数据')
          return
        }
        const statusTexts = { scheduling: '调度中', running: '运行中', stopped: '已停止', created: '已创建', pending_delete: '待删除', error: '错误' }
        const rows = items.map(vm => {
          const dataDisks = (vm.data_disks || []).filter(d => d.disk_type === 'data')
          const dataDisk1 = dataDisks.find(d => d.device === 'vdb')
          const dataDisk2 = dataDisks.find(d => d.device === 'vdc')
          const dataDisk3 = dataDisks.find(d => d.device === 'vdd')
          return {
            '名称': vm.name,
            '项目': vm.project_name || '',
            '状态': statusTexts[vm.status] || vm.status,
            'CPU(核)': vm.cpu || 0,
            '内存(GB)': vm.memory >= 1024 ? (vm.memory / 1024) + 'GB' : (vm.memory || 0) + 'MB',
            '系统盘(GB)': vm.disk_size_gb ? vm.disk_size_gb + 'GB' : '-',
            '数据盘1(GB)': dataDisk1 ? dataDisk1.size_gb + 'GB' : '',
            '数据盘2(GB)': dataDisk2 ? dataDisk2.size_gb + 'GB' : '',
            '数据盘3(GB)': dataDisk3 ? dataDisk3.size_gb + 'GB' : '',
            'IP地址': vm.ip_address || '',
            '所在节点': vm.node_name || '',
            '存储类型': vm.storage_type || '',
            '创建者': vm.creator_name || '',
            '创建时间': (vm.created_at || '').replace('T', ' ').substring(0, 19)
          }
        })
        const ws = XLSX.utils.json_to_sheet(rows)
        ws['!cols'] = Object.keys(rows[0]).map(key => ({
          wch: Math.max(key.length * 2 + 2, 14)
        }))
        const wb = XLSX.utils.book_new()
        XLSX.utils.book_append_sheet(wb, ws, '虚拟机列表')
        XLSX.writeFile(wb, `虚拟机列表_${new Date().toISOString().slice(0, 10)}.xlsx`)
        this.$message.success(`已导出 ${items.length} 台虚拟机信息`)
      } catch (error) {
        console.error('Export failed:', error)
        this.$message.error('导出失败')
      } finally {
        this.exporting = false
      }
    },
    handleSelectionChange(selection) {
      this.selectedVMs = selection
    },
    async handleBatchAction(action) {
      const actionLabels = {
        'start': '启动',
        'stop': '停止',
        'force-stop': '强制停止',
        'restart': '重启',
        'delete': '删除',
        'force-delete': '彻底删除'
      }
      const label = actionLabels[action]

      // Batch delete: only allow stopped/created VMs
      if (action === 'delete') {
        const cannotDelete = this.selectedVMs.filter(v => v.status === 'running' || v.status === 'scheduling')
        if (cannotDelete.length > 0) {
          this.$message.warning(`请先停止虚拟机再进行删除操作，有 ${cannotDelete.length} 台虚拟机正在运行或调度中`)
          return
        }
      }

      // Filter VMs by allowed status for each action
      let targetVMs = this.selectedVMs
      if (action === 'start') {
        targetVMs = this.selectedVMs.filter(v => v.status !== 'running')
      } else if (action === 'stop' || action === 'force-stop' || action === 'restart') {
        targetVMs = this.selectedVMs.filter(v => v.status === 'running')
      }

      if (targetVMs.length === 0) {
        this.$message.info('没有符合操作条件的虚拟机')
        return
      }

      const ids = targetVMs.map(v => v.id)
      const count = ids.length
      const warningText = (action === 'force-stop' || action === 'force-delete') ? '此操作不可逆，请谨慎操作！' : ''

      try {
        await this.$confirm(`确定要批量${label} ${count} 台虚拟机吗？${warningText}`, `批量${label}`, {
          type: (action === 'force-stop' || action === 'force-delete' || action === 'delete') ? 'warning' : 'info'
        })
      } catch {
        return
      }

      // Show info if some VMs were skipped
      const skipped = this.selectedVMs.length - targetVMs.length
      if (skipped > 0) {
        this.$message.info(`已跳过 ${skipped} 台不符合条件的虚拟机`)
      }

      try {
        let result
        const apiMap = {
          'start': batchStartVMs,
          'stop': batchStopVMs,
          'force-stop': batchForceStopVMs,
          'restart': batchRestartVMs,
          'delete': batchDeleteVMs,
          'force-delete': batchForceDeleteVMs
        }
        if (action === 'delete') {
          result = await apiMap[action](ids, '')
        } else {
          result = await apiMap[action](ids)
        }
        const data = result.data || result
        if (data.failed > 0) {
          this.$message.warning(`批量${label}完成：成功 ${data.success} 台，失败 ${data.failed} 台`)
        } else {
          this.$message.success(`批量${label}成功：${data.success} 台`)
        }
        this.selectedVMs = []
        this.fetchData()
      } catch (error) {
        const msg = error.response?.data?.message || error.message || `批量${label}失败`
        this.$message.error(msg)
      }
    }
  }
}
</script>

<style scoped>
.vm-list {
  padding: 20px;
}

.page-header {
  display: flex;
  justify-content: space-between;
  align-items: center;
  margin-bottom: 20px;
}

.page-header h2 {
  margin: 0;
}

.header-actions {
  display: flex;
  align-items: center;
}

.pagination {
  margin-top: 20px;
  text-align: right;
}

.batch-toolbar {
  display: flex;
  align-items: center;
  padding: 10px 16px;
  margin-bottom: 12px;
  background: #ecf5ff;
  border: 1px solid #b3d8ff;
  border-radius: 4px;
}

.batch-info {
  margin-right: 16px;
  font-size: 14px;
  color: #409EFF;
}
</style>
