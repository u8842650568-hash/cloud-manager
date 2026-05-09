<template>
  <div class="disk-list">
    <div class="page-header">
      <h2>磁盘列表</h2>
    </div>

    <!-- 筛选器 -->
    <div class="filter-bar">
      <el-input
        v-model="filters.keyword"
        placeholder="搜索磁盘名称"
        style="width: 250px"
        clearable
        @keyup.enter.native="handleFilter"
      >
        <el-button slot="append" icon="el-icon-search" @click="handleFilter"></el-button>
      </el-input>
    </div>

    <el-table :data="disks" v-loading="loading" style="width: 100%">
      <el-table-column prop="id" label="ID" width="60"></el-table-column>
      <el-table-column prop="name" label="磁盘名称" min-width="250" show-overflow-tooltip></el-table-column>
      <el-table-column prop="format" label="格式" width="80">
        <template slot-scope="scope">
          <el-tag size="small" type="primary">{{ scope.row.format }}</el-tag>
        </template>
      </el-table-column>
      <el-table-column label="虚拟大小" width="100">
        <template slot-scope="scope">
          {{ formatSize(scope.row.virtual_size_gb) }}
        </template>
      </el-table-column>
      <el-table-column label="实际大小" width="100">
        <template slot-scope="scope">
          {{ formatSize(scope.row.actual_size_gb) }}
        </template>
      </el-table-column>
      <el-table-column prop="usage_count" label="关联VM" width="100">
        <template slot-scope="scope">
          <el-button type="text" size="small" @click="handleShowUsage(scope.row)" v-if="scope.row.usage_count > 0">
            {{ scope.row.usage_count }} 个
          </el-button>
          <span v-else class="text-muted">无</span>
        </template>
      </el-table-column>
      <el-table-column prop="status" label="状态" width="80">
        <template slot-scope="scope">
          <el-tag :type="getStatusType(scope.row.status)" size="small">
            {{ getStatusLabel(scope.row.status) }}
          </el-tag>
        </template>
      </el-table-column>
      <el-table-column prop="path" label="路径" min-width="200" show-overflow-tooltip></el-table-column>
      <el-table-column label="操作" width="120" fixed="right">
        <template slot-scope="scope">
          <el-button type="text" size="small" @click="handleShowUsage(scope.row)">
            查看引用
          </el-button>
          <el-button
            type="text"
            size="small"
            @click="handleDelete(scope.row)"
            v-if="hasPermission('disk:delete:write')"
            :disabled="scope.row.usage_count > 0"
            style="color: #F56C6C"
          >
            删除
          </el-button>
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

    <!-- Usage Dialog -->
    <el-dialog title="磁盘引用情况" :visible.sync="usageDialogVisible" width="600px">
      <div v-if="currentUsage">
        <div v-if="currentUsage.vms && currentUsage.vms.length > 0">
          <h4>关联虚拟机 ({{ currentUsage.vms.length }})</h4>
          <el-table :data="currentUsage.vms" size="small">
            <el-table-column prop="id" label="ID" width="80"></el-table-column>
            <el-table-column prop="name" label="名称"></el-table-column>
            <el-table-column prop="type" label="状态" width="100">
              <template slot-scope="scope">
                <el-tag :type="scope.row.type === 'running' ? 'success' : 'info'" size="small">
                  {{ scope.row.type === 'running' ? '运行中' : '已停止' }}
                </el-tag>
              </template>
            </el-table-column>
            <el-table-column label="操作" width="80">
              <template slot-scope="scope">
                <el-button type="text" size="small" @click="goToVM(scope.row.id)">
                  查看
                </el-button>
              </template>
            </el-table-column>
          </el-table>
        </div>
        <div v-if="currentUsage.templates && currentUsage.templates.length > 0" style="margin-top: 16px">
          <h4>模板 ({{ currentUsage.templates.length }})</h4>
          <el-table :data="currentUsage.templates" size="small">
            <el-table-column prop="id" label="ID" width="80"></el-table-column>
            <el-table-column prop="name" label="名称"></el-table-column>
            <el-table-column prop="type" label="类型" width="120"></el-table-column>
          </el-table>
        </div>
        <div v-if="(!currentUsage.vms || currentUsage.vms.length === 0) && (!currentUsage.templates || currentUsage.templates.length === 0)">
          <el-empty description="该磁盘未被使用" :image-size="100"></el-empty>
        </div>
      </div>
    </el-dialog>
  </div>
</template>

<script>
import { getDisks, deleteDisk, getDiskUsage } from '@/api/cloud/disk'
import { mapGetters } from 'vuex'

export default {
  name: 'DiskList',
  data() {
    return {
      disks: [],
      loading: false,
      filters: {
        keyword: ''
      },
      pagination: {
        page: 1,
        pageSize: 20,
        total: 0
      },
      usageDialogVisible: false,
      currentUsage: null
    }
  },
  computed: {
    ...mapGetters(['hasPermission'])
  },
  mounted() {
    this.fetchData()
  },
  methods: {
    async fetchData() {
      this.loading = true
      try {
        const params = {
          page: this.pagination.page,
          pageSize: this.pagination.pageSize
        }
        if (this.filters.keyword) {
          params.keyword = this.filters.keyword
        }

        const res = await getDisks(params)
        this.disks = res.items || []
        this.pagination.total = res.total || 0
      } catch (error) {
        this.$message.error('获取磁盘列表失败')
      } finally {
        this.loading = false
      }
    },
    handleFilter() {
      this.pagination.page = 1
      this.fetchData()
    },
    async handleDelete(row) {
      try {
        await this.$confirm(`确定要删除磁盘 "${row.name}" 吗？此操作不可恢复。`, '警告', { type: 'warning' })
        await deleteDisk(row.id)
        this.$message.success('删除成功')
        this.fetchData()
      } catch (error) {
        if (error !== 'cancel') {
          this.$message.error(error.message || '删除失败')
        }
      }
    },
    async handleShowUsage(row) {
      try {
        const usage = await getDiskUsage(row.id)
        this.currentUsage = usage
        this.usageDialogVisible = true
      } catch (error) {
        this.$message.error('获取引用信息失败')
      }
    },
    goToVM(id) {
      this.usageDialogVisible = false
      this.$router.push(`/cloud/vms/${id}`)
    },
    handleSizeChange(size) {
      this.pagination.pageSize = size
      this.fetchData()
    },
    handleCurrentChange(page) {
      this.pagination.page = page
      this.fetchData()
    },
    formatSize(sizeGB) {
      if (!sizeGB || sizeGB === 0) return '0 B'
      if (sizeGB < 1) return (sizeGB * 1024).toFixed(0) + ' MB'
      if (sizeGB < 1024) return sizeGB.toFixed(1) + ' GB'
      return (sizeGB / 1024).toFixed(1) + ' TB'
    },
    getStatusType(status) {
      const types = { 'active': 'success', 'syncing': 'warning', 'error': 'danger' }
      return types[status] || 'info'
    },
    getStatusLabel(status) {
      const labels = { 'active': '正常', 'syncing': '同步中', 'error': '异常' }
      return labels[status] || status
    }
  }
}
</script>

<style scoped>
.disk-list {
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

.filter-bar {
  display: flex;
  align-items: center;
  margin-bottom: 16px;
}

.pagination {
  margin-top: 20px;
  text-align: right;
}

h4 {
  margin: 0 0 8px 0;
  color: #606266;
}

.text-muted {
  color: #909399;
}
</style>
