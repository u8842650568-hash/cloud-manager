<template>
  <div class="job-list">
    <div class="page-header">
      <h2>作业管理</h2>
      <div class="header-actions">
        <el-select v-model="filters.project_id" placeholder="选择项目" clearable @change="fetchData" style="width: 200px; margin-right: 10px">
          <el-option v-for="p in projects" :key="p.id" :label="p.display_name" :value="p.id"></el-option>
        </el-select>
        <el-select v-model="filters.status" placeholder="状态筛选" clearable @change="fetchData" style="width: 120px; margin-right: 10px">
          <el-option label="运行中" value="running"></el-option>
          <el-option label="已停止" value="stopped"></el-option>
          <el-option label="已完成" value="complete"></el-option>
        </el-select>
        <el-button type="primary" @click="handleCreate" v-if="hasPermission('job:create:write')">
          <i class="el-icon-plus"></i> 创建作业
        </el-button>
      </div>
    </div>

    <el-table :data="jobs" v-loading="loading" style="width: 100%">
      <el-table-column prop="id" label="ID" width="60"></el-table-column>
      <el-table-column prop="name" label="作业名称" min-width="180"></el-table-column>
      <el-table-column prop="type" label="类型" width="100">
        <template slot-scope="scope">
          <el-tag size="small">{{ scope.row.type }}</el-tag>
        </template>
      </el-table-column>
      <el-table-column prop="project_name" label="项目" width="120"></el-table-column>
      <el-table-column prop="datacenters" label="数据中心" width="120"></el-table-column>
      <el-table-column label="状态" width="100">
        <template slot-scope="scope">
          <el-tag :type="getStatusType(scope.row.status)" size="small">
            {{ scope.row.status }}
          </el-tag>
        </template>
      </el-table-column>
      <el-table-column prop="priority" label="优先级" width="80"></el-table-column>
      <el-table-column prop="created_at" label="创建时间" width="180">
        <template slot-scope="scope">
          {{ formatDate(scope.row.created_at) }}
        </template>
      </el-table-column>
      <el-table-column label="操作" width="280" fixed="right">
        <template slot-scope="scope">
          <el-button type="text" size="small" @click="handleView(scope.row)">详情</el-button>
          <el-button type="text" size="small" @click="handleDeploy(scope.row)" v-if="scope.row.status !== 'running'" :loading="scope.row._deploying">部署</el-button>
          <template v-if="scope.row.status === 'running'">
            <el-button type="text" size="small" @click="handleStop(scope.row)" :loading="scope.row._stopping">停止</el-button>
            <el-button type="text" size="small" @click="handleLogs(scope.row)">日志</el-button>
          </template>
          <el-button type="text" size="small" @click="handleDelete(scope.row)" v-if="hasPermission('job:delete:write')">删除</el-button>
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
import { getJobList, deployJob, stopJob, deleteJob } from '@/api/cloud'
import { getProjectList } from '@/api/cloud'
import { mapGetters } from 'vuex'
import dayjs from 'dayjs'

export default {
  name: 'JobList',
  data() {
    return {
      jobs: [],
      projects: [],
      loading: false,
      filters: {
        project_id: null,
        status: ''
      },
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
    async fetchData() {
      this.loading = true
      try {
        const { items, total } = await getJobList({
          page: this.pagination.page,
          pageSize: this.pagination.pageSize,
          ...this.filters
        })
        this.jobs = items.map(job => ({ ...job, _deploying: false, _stopping: false }))
        this.pagination.total = total
      } catch (error) {
        this.$message.error('获取作业列表失败')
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
    handleCreate() {
      this.$router.push('/cloud/jobs/create')
    },
    handleView(row) {
      this.$router.push(`/cloud/jobs/${row.id}`)
    },
    async handleDeploy(row) {
      this.$set(row, '_deploying', true)
      try {
        await deployJob(row.id)
        this.$message.success('部署成功')
        this.fetchData()
      } catch (error) {
        this.$message.error('部署失败')
      } finally {
        this.$set(row, '_deploying', false)
      }
    },
    async handleStop(row) {
      this.$set(row, '_stopping', true)
      try {
        await stopJob(row.id)
        this.$message.success('停止成功')
        this.fetchData()
      } catch (error) {
        this.$message.error('停止失败')
      } finally {
        this.$set(row, '_stopping', false)
      }
    },
    handleLogs(row) {
      this.$router.push(`/cloud/jobs/${row.id}/logs`)
    },
    async handleDelete(row) {
      try {
        await this.$confirm(`确定要删除作业 "${row.name}" 吗？`, '提示', {
          type: 'warning'
        })
        await deleteJob(row.id)
        this.$message.success('删除成功')
        this.fetchData()
      } catch (error) {
        if (error !== 'cancel') {
          this.$message.error('删除失败')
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
    formatDate(date) {
      return dayjs(date).format('YYYY-MM-DD HH:mm:ss')
    },
    getStatusType(status) {
      const types = {
        running: 'success',
        stopped: 'info',
        complete: 'success',
        failed: 'danger',
        pending: 'warning'
      }
      return types[status] || 'info'
    }
  }
}
</script>

<style scoped>
.job-list {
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
