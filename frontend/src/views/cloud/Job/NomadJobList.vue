<template>
  <div class="nomad-job-list">
    <div class="page-header">
      <h2>Nomad 集群作业</h2>
      <div class="header-actions">
        <el-input
          v-model="filters.keyword"
          placeholder="搜索作业名称/描述"
          prefix-icon="el-icon-search"
          clearable
          @clear="fetchData"
          @keyup.enter.native="fetchData"
          style="width: 220px; margin-right: 10px"
        ></el-input>
        <el-select v-model="filters.type" placeholder="作业类型" clearable @change="fetchData" style="width: 140px; margin-right: 10px">
          <el-option label="Service" value="service"></el-option>
          <el-option label="Batch" value="batch"></el-option>
          <el-option label="System" value="system"></el-option>
        </el-select>
        <el-select v-model="filters.status" placeholder="状态筛选" clearable @change="fetchData" style="width: 140px; margin-right: 10px">
          <el-option label="Running" value="running"></el-option>
          <el-option label="Pending" value="pending"></el-option>
          <el-option label="Dead" value="dead"></el-option>
        </el-select>
        <el-button type="primary" @click="handleSync" :loading="syncing" v-if="hasPermission('job:create:write')">
          <i class="el-icon-refresh"></i> 同步到数据库
        </el-button>
        <el-button @click="fetchData" :loading="loading">
          <i class="el-icon-refresh"></i> 刷新
        </el-button>
      </div>
    </div>

    <el-table :data="filteredJobs" v-loading="loading" style="width: 100%">
      <el-table-column prop="name" label="作业名称" min-width="200" show-overflow-tooltip>
        <template slot-scope="scope">
          <el-link type="primary" @click="handleView(scope.row)">{{ scope.row.name }}</el-link>
        </template>
      </el-table-column>
      <el-table-column prop="type" label="类型" width="100">
        <template slot-scope="scope">
          <el-tag :type="getTypeTagType(scope.row.type)" size="small">{{ scope.row.type }}</el-tag>
        </template>
      </el-table-column>
      <el-table-column label="状态" width="100">
        <template slot-scope="scope">
          <el-tag :type="getStatusType(scope.row.status)" size="small">{{ scope.row.status }}</el-tag>
        </template>
      </el-table-column>
      <el-table-column label="描述" min-width="250">
        <template slot-scope="scope">
          <span v-if="!scope.row._editing" class="desc-text" @click="startEdit(scope.row)">
            <template v-if="scope.row.description">
              {{ scope.row.description }}
            </template>
            <template v-else>
              <span class="desc-placeholder">点击添加描述</span>
            </template>
            <i class="el-icon-edit desc-edit-icon"></i>
          </span>
          <div v-else class="desc-editor">
            <el-input
              v-model="scope.row._descInput"
              size="small"
              placeholder="输入作业描述..."
              maxlength="200"
              @keyup.enter.native="saveDesc(scope.row)"
              @keyup.esc.native="cancelEdit(scope.row)"
              style="flex: 1"
            ></el-input>
            <el-button size="mini" type="primary" @click="saveDesc(scope.row)" :loading="scope.row._saving">保存</el-button>
            <el-button size="mini" @click="cancelEdit(scope.row)">取消</el-button>
          </div>
        </template>
      </el-table-column>
      <el-table-column label="数据中心" width="100">
        <template slot-scope="scope">
          {{ (scope.row.datacenters || []).join(', ') || '-' }}
        </template>
      </el-table-column>
      <el-table-column label="操作" width="180" fixed="right">
        <template slot-scope="scope">
          <el-button type="text" size="small" @click="handleView(scope.row)">详情</el-button>
          <el-button type="text" size="small" @click="handleViewAllocs(scope.row)">分配</el-button>
          <el-button type="text" size="small" @click="handleStop(scope.row)" v-if="scope.row.status !== 'dead' && hasPermission('job:stop:write')" :loading="scope.row._stopping" style="color: #E6A23C">停止</el-button>
          <el-button type="text" size="small" @click="handlePurge(scope.row)" v-if="hasPermission('job:delete:write')" :loading="scope.row._purging" style="color: #F56C6C">清除</el-button>
        </template>
      </el-table-column>
    </el-table>

    <!-- Job Detail Dialog -->
    <el-dialog :title="'作业详情 - ' + (detailJob && detailJob.Name)" :visible.sync="detailDialogVisible" width="700px">
      <div v-if="detailLoading" v-loading="true" style="min-height: 200px"></div>
      <div v-else-if="detailJob">
        <el-descriptions :column="2" border>
          <el-descriptions-item label="ID">{{ detailJob.ID }}</el-descriptions-item>
          <el-descriptions-item label="名称">{{ detailJob.Name }}</el-descriptions-item>
          <el-descriptions-item label="类型">{{ detailJob.Type }}</el-descriptions-item>
          <el-descriptions-item label="状态">
            <el-tag :type="getStatusType(detailJob.Status)" size="small">{{ detailJob.Status }}</el-tag>
          </el-descriptions-item>
          <el-descriptions-item label="优先级">{{ detailJob.Priority }}</el-descriptions-item>
          <el-descriptions-item label="命名空间">{{ detailJob.Namespace || 'default' }}</el-descriptions-item>
          <el-descriptions-item label="数据中心">{{ (detailJob.Datacenters || []).join(', ') || '-' }}</el-descriptions-item>
          <el-descriptions-item label="区域">{{ detailJob.Region || 'global' }}</el-descriptions-item>
        </el-descriptions>
      </div>
    </el-dialog>

    <!-- Allocations Dialog -->
    <el-dialog :title="'分配列表 - ' + allocJobName" :visible.sync="allocDialogVisible" width="800px">
      <div v-if="allocLoading" v-loading="true" style="min-height: 200px"></div>
      <el-table v-else :data="allocations" border size="small">
        <el-table-column prop="id" label="ID" width="100" show-overflow-tooltip></el-table-column>
        <el-table-column prop="name" label="名称" min-width="150" show-overflow-tooltip></el-table-column>
        <el-table-column prop="task_group" label="任务组" width="120"></el-table-column>
        <el-table-column label="状态" width="120">
          <template slot-scope="scope">
            <el-tag :type="getStatusType(scope.row.client_status)" size="small">{{ scope.row.client_status }}</el-tag>
          </template>
        </el-table-column>
        <el-table-column prop="node_id" label="节点" width="120" show-overflow-tooltip></el-table-column>
        <el-table-column prop="desired_status" label="期望状态" width="100"></el-table-column>
      </el-table>
    </el-dialog>
  </div>
</template>

<script>
import { getNomadJobs, getNomadJob, getNomadJobAllocations, syncNomadJobsToDB, stopNomadJob, purgeNomadJob, updateNomadJobDescription } from '@/api/cloud/job'
import { mapGetters } from 'vuex'

export default {
  name: 'NomadJobList',
  data() {
    return {
      jobs: [],
      loading: false,
      syncing: false,
      filters: {
        keyword: '',
        type: '',
        status: ''
      },
      detailDialogVisible: false,
      detailLoading: false,
      detailJob: null,
      allocDialogVisible: false,
      allocLoading: false,
      allocJobName: '',
      allocations: []
    }
  },
  computed: {
    ...mapGetters(['hasPermission']),
    filteredJobs() {
      let result = this.jobs
      if (this.filters.keyword) {
        const kw = this.filters.keyword.toLowerCase()
        result = result.filter(j =>
          (j.name || '').toLowerCase().includes(kw) ||
          (j.id || '').toLowerCase().includes(kw) ||
          (j.description || '').toLowerCase().includes(kw)
        )
      }
      if (this.filters.type) {
        result = result.filter(j => j.type === this.filters.type)
      }
      if (this.filters.status) {
        result = result.filter(j => j.status === this.filters.status)
      }
      return result
    }
  },
  mounted() {
    this.fetchData()
  },
  methods: {
    async fetchData() {
      this.loading = true
      try {
        const res = await getNomadJobs()
        const items = res.items || res.data?.items || []
        this.jobs = items.map(j => ({
          ...j,
          _editing: false,
          _descInput: j.description || '',
          _saving: false,
          _stopping: false,
          _purging: false
        }))
      } catch (error) {
        this.$message.error('获取Nomad作业列表失败: ' + (error.message || '未知错误'))
      } finally {
        this.loading = false
      }
    },
    startEdit(row) {
      this.$set(row, '_editing', true)
      this.$set(row, '_descInput', row.description || '')
    },
    cancelEdit(row) {
      this.$set(row, '_editing', false)
    },
    async saveDesc(row) {
      this.$set(row, '_saving', true)
      try {
        await updateNomadJobDescription(row.id, row._descInput)
        this.$set(row, 'description', row._descInput)
        this.$set(row, '_editing', false)
        this.$message.success('描述已保存')
      } catch (error) {
        this.$message.error('保存描述失败: ' + (error.message || '未知错误'))
      } finally {
        this.$set(row, '_saving', false)
      }
    },
    async handleSync() {
      this.syncing = true
      try {
        await syncNomadJobsToDB()
        this.$message.success('同步成功')
      } catch (error) {
        this.$message.error('同步失败: ' + (error.message || '未知错误'))
      } finally {
        this.syncing = false
      }
    },
    async handleView(row) {
      this.detailDialogVisible = true
      this.detailLoading = true
      this.detailJob = null
      try {
        const res = await getNomadJob(row.id)
        this.detailJob = res.data || res
      } catch (error) {
        this.$message.error('获取作业详情失败: ' + (error.message || '未知错误'))
      } finally {
        this.detailLoading = false
      }
    },
    async handleViewAllocs(row) {
      this.allocDialogVisible = true
      this.allocLoading = true
      this.allocJobName = row.name
      this.allocations = []
      try {
        const res = await getNomadJobAllocations(row.id)
        this.allocations = res.items || res.data?.items || []
      } catch (error) {
        this.$message.error('获取分配列表失败: ' + (error.message || '未知错误'))
      } finally {
        this.allocLoading = false
      }
    },
    async handleStop(row) {
      try {
        await this.$confirm(`确定要停止作业 "${row.name}" 吗？`, '停止作业', {
          type: 'warning',
          confirmButtonText: '确定停止',
          cancelButtonText: '取消'
        })
        this.$set(row, '_stopping', true)
        await stopNomadJob(row.id)
        this.$message.success('作业已停止')
        this.fetchData()
      } catch (error) {
        if (error !== 'cancel') {
          this.$message.error('停止失败: ' + (error.message || '未知错误'))
        }
      } finally {
        this.$set(row, '_stopping', false)
      }
    },
    async handlePurge(row) {
      try {
        await this.$confirm(`确定要清除作业 "${row.name}" 吗？此操作不可恢复！`, '清除作业', {
          type: 'error',
          confirmButtonText: '确定清除',
          cancelButtonText: '取消'
        })
        this.$set(row, '_purging', true)
        await purgeNomadJob(row.id)
        this.$message.success('作业已清除')
        this.fetchData()
      } catch (error) {
        if (error !== 'cancel') {
          this.$message.error('清除失败: ' + (error.message || '未知错误'))
        }
      } finally {
        this.$set(row, '_purging', false)
      }
    },
    getStatusType(status) {
      const types = {
        running: 'success',
        pending: 'warning',
        dead: 'danger',
        failed: 'danger',
        complete: 'success',
        lost: 'danger',
        unknown: 'info'
      }
      return types[(status || '').toLowerCase()] || 'info'
    },
    getTypeTagType(type) {
      const types = {
        service: '',
        batch: 'warning',
        system: 'danger'
      }
      return types[type] || 'info'
    }
  }
}
</script>

<style scoped>
.nomad-job-list {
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

.desc-text {
  cursor: pointer;
  display: inline-flex;
  align-items: center;
  width: 100%;
}

.desc-text:hover .desc-edit-icon {
  opacity: 1;
}

.desc-placeholder {
  color: #c0c4cc;
  font-style: italic;
}

.desc-edit-icon {
  margin-left: 4px;
  opacity: 0;
  transition: opacity 0.2s;
  color: #909399;
  flex-shrink: 0;
}

.desc-editor {
  display: flex;
  align-items: center;
  gap: 4px;
}
</style>
