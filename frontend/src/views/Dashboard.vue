<template>
  <div class="dashboard-container">
    <h1>欢迎使用 CloudManager</h1>
    <p>统一云管理平台</p>

    <el-row :gutter="20" class="stats">
      <el-col :span="6">
        <el-card class="stat-card">
          <div class="stat-content">
            <div class="stat-icon" style="background: #409EFF">
              <i class="el-icon-folder-opened"></i>
            </div>
            <div class="stat-info">
              <div class="stat-value">{{ stats.projects }}</div>
              <div class="stat-label">项目空间</div>
            </div>
          </div>
        </el-card>
      </el-col>
      <el-col :span="6">
        <el-card class="stat-card">
          <div class="stat-content">
            <div class="stat-icon" style="background: #67C23A">
              <i class="el-icon-monitor"></i>
            </div>
            <div class="stat-info">
              <div class="stat-value">{{ stats.vms }}</div>
              <div class="stat-label">虚拟机</div>
            </div>
          </div>
        </el-card>
      </el-col>
      <el-col :span="6">
        <el-card class="stat-card">
          <div class="stat-content">
            <div class="stat-icon" style="background: #E6A23C">
              <i class="el-icon-s-data"></i>
            </div>
            <div class="stat-info">
              <div class="stat-value">{{ stats.jobs }}</div>
              <div class="stat-label">作业</div>
            </div>
          </div>
        </el-card>
      </el-col>
      <el-col :span="6">
        <el-card class="stat-card">
          <div class="stat-content">
            <div class="stat-icon" style="background: #F56C6C">
              <i class="el-icon-s-platform"></i>
            </div>
            <div class="stat-info">
              <div class="stat-value">{{ stats.nodes }}</div>
              <div class="stat-label">集群节点</div>
            </div>
          </div>
        </el-card>
      </el-col>
    </el-row>

    <el-row :gutter="20" class="charts">
      <el-col :span="12">
        <el-card class="chart-card">
          <div slot="header" class="card-header">
            <span>最近活动</span>
          </div>
          <el-timeline>
            <el-timeline-item
              v-for="(activity, index) in activities"
              :key="index"
              :timestamp="activity.time"
              :type="activity.type"
            >
              {{ activity.content }}
            </el-timeline-item>
          </el-timeline>
        </el-card>
      </el-col>
      <el-col :span="12">
        <el-card class="chart-card">
          <div slot="header" class="card-header">
            <span>快捷操作</span>
          </div>
          <div class="quick-actions">
            <el-button type="primary" icon="el-icon-plus" @click="$router.push('/cloud/vms/create')">创建虚拟机</el-button>
            <el-button type="success" icon="el-icon-document-add" @click="$router.push('/cloud/jobs/create')">创建作业</el-button>
            <el-button type="warning" icon="el-icon-folder-add" @click="$router.push('/cloud/projects/create')">创建项目</el-button>
            <el-button type="info" icon="el-icon-s-grid" @click="$router.push('/cloud/services')">查看服务</el-button>
          </div>
        </el-card>
      </el-col>
    </el-row>
  </div>
</template>

<script>
import * as cluster from '@/api/cloud'

export default {
  name: 'Dashboard',
  data() {
    return {
      stats: {
        projects: 0,
        vms: 0,
        jobs: 0,
        nodes: 0
      },
      activities: [
        { content: '系统初始化完成', time: '刚刚', type: 'primary' },
        { content: '欢迎使用 CloudManager', time: '1分钟前', type: 'success' },
        { content: '请先创建项目空间', time: '2分钟前', type: 'warning' }
      ]
    }
  },
  async mounted() {
    await this.fetchStats()
  },
  methods: {
    async fetchStats() {
      try {
        const overview = await cluster.getClusterOverview()
        this.stats = {
          projects: overview.projects || 0,
          vms: overview.vms || 0,
          jobs: overview.jobs || 0,
          nodes: overview.nodes || 0
        }
      } catch (error) {
        console.error('Failed to fetch stats:', error)
      }
    }
  }
}
</script>

<style scoped>
.dashboard-container {
  padding: 20px;
}

h1 {
  margin-bottom: 10px;
}

p {
  color: #909399;
  margin-bottom: 30px;
}

.stats {
  margin-bottom: 20px;
}

.stat-card {
  height: 100px;
}

.stat-content {
  display: flex;
  align-items: center;
}

.stat-icon {
  width: 60px;
  height: 60px;
  border-radius: 8px;
  display: flex;
  align-items: center;
  justify-content: center;
  margin-right: 15px;
}

.stat-icon i {
  font-size: 28px;
  color: #fff;
}

.stat-info {
  flex: 1;
}

.stat-value {
  font-size: 24px;
  font-weight: bold;
  color: #303133;
}

.stat-label {
  font-size: 14px;
  color: #909399;
  margin-top: 5px;
}

.charts {
  margin-top: 20px;
}

.chart-card {
  margin-bottom: 20px;
  height: 300px;
}

.card-header {
  display: flex;
  justify-content: space-between;
  align-items: center;
}

.quick-actions {
  display: flex;
  flex-direction: column;
  gap: 15px;
  padding: 20px 0;
}

.quick-actions .el-button {
  width: 200px;
}
</style>
