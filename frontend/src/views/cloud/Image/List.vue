<template>
  <div class="image-list">
    <div class="page-header">
      <h2>镜像管理</h2>
      <el-button type="primary" @click="handleSync" v-if="hasPermission('image:sync:write')" :loading="syncing">
        <i class="el-icon-refresh"></i> 从磁盘同步
      </el-button>
      <el-button type="success" @click="handleSyncAllRBD" :loading="rbdSyncing">
        <i class="el-icon-upload2"></i> 同步到 Ceph
      </el-button>
    </div>

    <!-- 筛选器 -->
    <div class="filter-bar">
      <el-input
        v-model="filters.keyword"
        placeholder="搜索镜像名称"
        style="width: 250px"
        clearable
        @keyup.enter.native="handleFilter"
      >
        <el-button slot="append" icon="el-icon-search" @click="handleFilter"></el-button>
      </el-input>
      <span class="filter-hint">仅显示基础镜像，ISO镜像和VM磁盘请通过磁盘管理查看</span>
    </div>

    <el-table :data="images" v-loading="loading" style="width: 100%">
      <el-table-column prop="id" label="ID" width="60"></el-table-column>
      <el-table-column prop="name" label="镜像名称" min-width="250" show-overflow-tooltip></el-table-column>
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
      <el-table-column prop="usage_count" label="使用数" width="80">
        <template slot-scope="scope">
          <el-button type="text" size="small" @click="handleShowUsage(scope.row)" v-if="scope.row.usage_count > 0">
            {{ scope.row.usage_count }}
          </el-button>
          <span v-else>0</span>
        </template>
      </el-table-column>
      <el-table-column prop="status" label="状态" width="80">
        <template slot-scope="scope">
          <el-tag :type="getStatusType(scope.row.status)" size="small">
            {{ getStatusLabel(scope.row.status) }}
          </el-tag>
        </template>
      </el-table-column>
      <el-table-column label="Ceph RBD" width="110">
        <template slot-scope="scope">
          <el-tag v-if="scope.row.rbd_synced" type="success" size="small" effect="plain">已同步</el-tag>
          <el-tag v-else-if="scope.row.status === 'syncing'" type="warning" size="small" effect="plain">同步中</el-tag>
          <el-tag v-else type="info" size="small" effect="plain">未同步</el-tag>
        </template>
      </el-table-column>
      <el-table-column label="操作" width="220" fixed="right">
        <template slot-scope="scope">
          <el-button type="text" size="small" @click="handleShowUsage(scope.row)">
            查看
          </el-button>
          <el-button
            type="text"
            size="small"
            @click="handleSyncRBD(scope.row)"
            :loading="scope.row._syncing"
            v-if="!scope.row.rbd_synced && scope.row.status !== 'syncing'"
            style="color: #67C23A"
          >
            同步到Ceph
          </el-button>
          <el-button
            type="text"
            size="small"
            @click="handleDelete(scope.row)"
            v-if="hasPermission('image:delete:write')"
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
    <el-dialog title="镜像使用情况" :visible.sync="usageDialogVisible" width="600px">
      <div v-if="currentUsage">
        <div v-if="currentUsage.vms && currentUsage.vms.length > 0">
          <h4>虚拟机 ({{ currentUsage.vms.length }})</h4>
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
          <el-empty description="该镜像暂无使用" :image-size="100"></el-empty>
        </div>
      </div>
    </el-dialog>
  </div>
</template>

<script>
import { getImages, syncImages, deleteImage, getImageUsage, syncImageToRBD, syncAllImagesToRBD } from '@/api/cloud/image'
import { mapGetters } from 'vuex'

export default {
  name: 'ImageList',
  data() {
    return {
      images: [],
      loading: false,
      syncing: false,
      rbdSyncing: false,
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

        const res = await getImages(params)
        this.images = res.items || []
        this.pagination.total = res.total || 0
      } catch (error) {
        this.$message.error('获取镜像列表失败')
      } finally {
        this.loading = false
      }
    },
    handleFilter() {
      this.pagination.page = 1
      this.fetchData()
    },
    async handleSync() {
      this.syncing = true
      try {
        const result = await syncImages()
        this.$message.success(`同步完成: 新增 ${result.added}, 更新 ${result.updated}`)
        this.fetchData()
      } catch (error) {
        this.$message.error('同步镜像失败')
      } finally {
        this.syncing = false
      }
    },
    async handleSyncAllRBD() {
      this.rbdSyncing = true
      try {
        const result = await syncAllImagesToRBD()
        this.$message.success(result.message || '同步完成')
        this.fetchData()
      } catch (error) {
        this.$message.error('同步到Ceph失败')
      } finally {
        this.rbdSyncing = false
      }
    },
    async handleSyncRBD(row) {
      this.$set(row, '_syncing', true)
      try {
        const result = await syncImageToRBD(row.id)
        this.$message.success('同步成功: ' + (result.rbd_path || ''))
        this.fetchData()
      } catch (error) {
        this.$message.error(error.message || '同步到Ceph失败')
      } finally {
        this.$set(row, '_syncing', false)
      }
    },
    async handleDelete(row) {
      try {
        await this.$confirm(`确定要删除镜像 "${row.name}" 吗？`, '警告', { type: 'warning' })
        await deleteImage(row.id)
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
        const usage = await getImageUsage(row.id)
        this.currentUsage = usage
        this.usageDialogVisible = true
      } catch (error) {
        this.$message.error('获取使用信息失败')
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
.image-list {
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

.filter-hint {
  margin-left: 16px;
  color: #909399;
  font-size: 13px;
}

.pagination {
  margin-top: 20px;
  text-align: right;
}

h4 {
  margin: 0 0 8px 0;
  color: #606266;
}
</style>
