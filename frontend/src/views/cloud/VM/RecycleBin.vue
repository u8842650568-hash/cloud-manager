<template>
  <div class="recycle-bin">
    <div class="page-header">
      <h2>回收站</h2>
      <div class="header-actions">
        <el-button @click="fetchData" :loading="loading">
          <i class="el-icon-refresh"></i> 刷新
        </el-button>
        <el-button type="danger" @click="handleClearAll" :disabled="vms.length === 0" v-if="hasPermission('vm:delete:write')">
          <i class="el-icon-delete"></i> 清空回收站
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
      <template #title>回收站为空</template>
    </el-alert>

    <!-- Batch toolbar -->
    <div v-if="selectedVMs.length > 0" class="batch-toolbar">
      <span class="batch-info">已选择 <strong>{{ selectedVMs.length }}</strong> 台虚拟机</span>
      <el-button size="small" type="success" @click="handleBatchRestore">批量恢复</el-button>
      <el-button size="small" type="danger" @click="handleBatchForceDelete">批量彻底删除</el-button>
    </div>

    <el-table :data="vms" v-loading="loading" style="width: 100%" @selection-change="handleSelectionChange">
      <el-table-column type="selection" width="45"></el-table-column>
      <el-table-column type="index" label="#" width="50"></el-table-column>
      <el-table-column prop="name" label="名称" min-width="150"></el-table-column>
      <el-table-column prop="project_name" label="项目" width="120"></el-table-column>
      <el-table-column label="配置" width="180">
        <template slot-scope="scope">
          {{ scope.row.cpu }}核 / {{ formatMemory(scope.row.memory) }} / {{ formatDisk(scope.row.disk_size) }}
        </template>
      </el-table-column>
      <el-table-column label="镜像" width="150">
        <template slot-scope="scope">
          <span v-if="scope.row.template_name">{{ scope.row.template_name }}</span>
          <span v-else-if="scope.row.image_name">{{ scope.row.image_name }}</span>
          <span v-else style="color: #909399">-</span>
        </template>
      </el-table-column>
      <el-table-column prop="node_name" label="运行节点" width="120"></el-table-column>
      <el-table-column label="删除时间" width="160">
        <template slot-scope="scope">
          {{ formatTime(scope.row.deleted_at_zero) }}
        </template>
      </el-table-column>
      <el-table-column label="删除原因" min-width="150">
        <template slot-scope="scope">
          {{ scope.row.delete_reason || '-' }}
        </template>
      </el-table-column>
      <el-table-column label="操作" width="160" fixed="right">
        <template slot-scope="scope">
          <el-button type="text" size="small" @click="handleView(scope.row)">详情</el-button>
          <el-button type="text" size="small" style="color: #67C23A" @click="handleRestore(scope.row)" :loading="scope.row._restoring">恢复</el-button>
          <el-button type="text" size="small" style="color: #F56C6C" @click="handleForceDelete(scope.row)" v-if="hasPermission('vm:delete:write')" :loading="scope.row._deleting">彻底删除</el-button>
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
import { getVMList, forceDeleteVM, restoreVM, batchRestoreVMs, batchForceDeleteVMs } from '@/api/cloud'
import { mapGetters } from 'vuex'

export default {
  name: 'VMRecycleBin',
  data() {
    return {
      vms: [],
      loading: false,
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
    formatTime(t) {
      if (!t) return '-'
      const d = new Date(t)
      if (isNaN(d.getTime())) return '-'
      const pad = n => String(n).padStart(2, '0')
      return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())} ${pad(d.getHours())}:${pad(d.getMinutes())}`
    },
    async fetchData() {
      this.loading = true
      try {
        const { items, total } = await getVMList({
          page: this.pagination.page,
          pageSize: this.pagination.pageSize,
          status: 'pending_delete'
        })
        this.vms = items.map(vm => ({ ...vm, _restoring: false, _deleting: false }))
        this.pagination.total = total
      } catch (error) {
        this.$message.error('获取回收站列表失败')
      } finally {
        this.loading = false
      }
    },
    handleView(row) {
      this.$router.push(`/cloud/vms/${row.id}`)
    },
    async handleRestore(row) {
      try {
        await this.$confirm(
          `确定要恢复虚拟机 "${row.name}" 吗？恢复后虚拟机将回到已停止状态。`,
          '恢复确认',
          { type: 'info' }
        )
        this.$set(row, '_restoring', true)
        await restoreVM(row.id)
        this.$message.success('恢复成功')
        this.fetchData()
      } catch (error) {
        if (error !== 'cancel') {
          const msg = error.response?.data?.message || error.message || '恢复失败'
          this.$message.error(msg)
        }
      } finally {
        this.$set(row, '_restoring', false)
      }
    },
    async handleForceDelete(row) {
      try {
        await this.$confirm(
          `确定要彻底删除虚拟机 "${row.name}" 吗？此操作不可恢复，虚拟机的所有数据将被永久删除。<br/><strong style="color:#E6A23C">该虚拟机关联的端口映射也将一并删除。</strong>`,
          '彻底删除确认',
          {
            dangerouslyUseHTMLString: true,
            type: 'error',
            confirmButtonText: '彻底删除',
            cancelButtonText: '取消'
          }
        )
        this.$set(row, '_deleting', true)
        const res = await forceDeleteVM(row.id)
        const msg = res.data?.data?.message || '虚拟机已彻底删除'
        this.$message.success(msg)
        this.fetchData()
      } catch (error) {
        if (error !== 'cancel') {
          const msg = error.response?.data?.message || error.message || '彻底删除失败'
          this.$message.error(msg)
        }
      } finally {
        this.$set(row, '_deleting', false)
      }
    },
    async handleClearAll() {
      try {
        await this.$confirm(
          `确定要清空回收站吗？将彻底删除所有 ${this.pagination.total} 台虚拟机，此操作不可恢复！`,
          '清空回收站',
          {
            type: 'error',
            confirmButtonText: '清空',
            cancelButtonText: '取消'
          }
        )
        for (const vm of this.vms) {
          await forceDeleteVM(vm.id)
        }
        this.$message.success('回收站已清空')
        this.fetchData()
      } catch (error) {
        if (error !== 'cancel') {
          this.$message.error('清空回收站失败')
        }
      }
    },
    handleSizeChange(size) {
      this.pagination.pageSize = size
      this.fetchData()
    },
    handleSelectionChange(selection) {
      this.selectedVMs = selection
    },
    async handleBatchRestore() {
      const ids = this.selectedVMs.map(v => v.id)
      const count = ids.length
      try {
        await this.$confirm(`确定要批量恢复 ${count} 台虚拟机吗？恢复后将回到已停止状态。`, '批量恢复', { type: 'info' })
      } catch { return }

      try {
        const result = await batchRestoreVMs(ids)
        const data = result.data || result
        if (data.failed > 0) {
          this.$message.warning(`批量恢复完成：成功 ${data.success} 台，失败 ${data.failed} 台`)
        } else {
          this.$message.success(`批量恢复成功：${data.success} 台`)
        }
        this.selectedVMs = []
        this.fetchData()
      } catch (error) {
        const msg = error.response?.data?.message || error.message || '批量恢复失败'
        this.$message.error(msg)
      }
    },
    async handleBatchForceDelete() {
      const ids = this.selectedVMs.map(v => v.id)
      const count = ids.length
      try {
        await this.$confirm(
          `确定要彻底删除 ${count} 台虚拟机吗？此操作不可恢复，所有数据将被永久删除。<br/><strong style="color:#E6A23C">关联的端口映射也将一并删除。</strong>`,
          '批量彻底删除',
          { dangerouslyUseHTMLString: true, type: 'error', confirmButtonText: '彻底删除' }
        )
      } catch { return }

      try {
        const result = await batchForceDeleteVMs(ids)
        const data = result.data || result
        if (data.failed > 0) {
          this.$message.warning(`批量删除完成：成功 ${data.success} 台，失败 ${data.failed} 台`)
        } else {
          this.$message.success(`批量删除成功：${data.success} 台`)
        }
        this.selectedVMs = []
        this.fetchData()
      } catch (error) {
        const msg = error.response?.data?.message || error.message || '批量删除失败'
        this.$message.error(msg)
      }
    },
    handleCurrentChange(page) {
      this.pagination.page = page
      this.fetchData()
    }
  }
}
</script>

<style scoped>
.recycle-bin {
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
</style>
