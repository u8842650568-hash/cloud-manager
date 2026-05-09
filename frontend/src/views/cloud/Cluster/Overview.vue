<template>
  <div class="cluster-overview">
    <!-- Nomad 集群概览 -->
    <el-row :gutter="20" class="stats">
      <el-col :span="6">
        <el-card class="stat-card">
          <div class="stat-content">
            <div class="stat-icon" style="background: #409EFF">
              <i class="el-icon-s-platform"></i>
            </div>
            <div class="stat-info">
              <div class="stat-value">{{ overview.node_count || 0 }}</div>
              <div class="stat-label">集群节点</div>
            </div>
          </div>
        </el-card>
      </el-col>
      <el-col :span="6">
        <el-card class="stat-card">
          <div class="stat-content">
            <div class="stat-icon" style="background: #67C23A">
              <i class="el-icon-cpu"></i>
            </div>
            <div class="stat-info">
              <div class="stat-value">{{ overview.total_cores || 0 }} 核</div>
              <div class="stat-label">总 CPU ({{ formatCPUShares(overview.used_cpu) }} / {{ formatCPUShares(overview.total_cpu) }})</div>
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
              <div class="stat-value">{{ formatMemoryMB(overview.total_memory) }}</div>
              <div class="stat-label">总内存 ({{ formatMemoryMB(overview.used_memory) }} 已用)</div>
            </div>
          </div>
        </el-card>
      </el-col>
      <el-col :span="6">
        <el-card class="stat-card">
          <div class="stat-content">
            <div class="stat-icon" style="background: #F56C6C">
              <i class="el-icon-s-grid"></i>
            </div>
            <div class="stat-info">
              <div class="stat-value">{{ overview.job_count || 0 }}</div>
              <div class="stat-label">运行作业</div>
            </div>
          </div>
        </el-card>
      </el-col>
    </el-row>

    <el-row :gutter="20" class="charts">
      <el-col :span="12">
        <el-card class="chart-card">
          <div slot="header" class="card-header">
            <span>资源使用率</span>
          </div>
          <div class="usage-grid">
            <div class="usage-item">
              <div class="usage-label">CPU</div>
              <el-progress type="dashboard" :percentage="cpuPercent" :width="120" :color="progressColor(cpuPercent)">
                <template slot="default">{{ cpuPercent }}%</template>
              </el-progress>
            </div>
            <div class="usage-item">
              <div class="usage-label">内存</div>
              <el-progress type="dashboard" :percentage="memPercent" :width="120" :color="progressColor(memPercent)">
                <template slot="default">{{ memPercent }}%</template>
              </el-progress>
            </div>
          </div>
        </el-card>
      </el-col>
      <el-col :span="12">
        <el-card class="chart-card">
          <div slot="header" class="card-header">
            <span>节点状态分布</span>
          </div>
          <div class="node-status-grid">
            <div class="status-item">
              <div class="status-count healthy">{{ overview.healthy_nodes || 0 }}</div>
              <div class="status-label">健康</div>
            </div>
            <div class="status-item">
              <div class="status-count" :class="{ warning: overview.node_count - overview.healthy_nodes > 0 }">
                {{ (overview.node_count || 0) - (overview.healthy_nodes || 0) }}
              </div>
              <div class="status-label">异常</div>
            </div>
            <div class="status-item">
              <div class="status-count eligible">{{ overview.eligible_nodes || 0 }}</div>
              <div class="status-label">可调度</div>
            </div>
          </div>
          <div style="margin-top:20px">
            <div class="disk-info">
              <span>磁盘总量</span>
              <span style="float:right;font-weight:600">{{ formatDiskMB(overview.total_disk) }}</span>
            </div>
          </div>
        </el-card>
      </el-col>
    </el-row>

    <el-card class="table-card">
      <div slot="header" class="card-header">
        <span>集群信息</span>
        <el-button type="primary" size="small" @click="fetchData">刷新</el-button>
      </div>
      <el-descriptions :column="3" border>
        <el-descriptions-item label="区域">{{ overview.region || '-' }}</el-descriptions-item>
        <el-descriptions-item label="数据中心">
          <el-tag v-for="dc in (overview.datacenters || [])" :key="dc" size="mini" style="margin-right:4px">{{ dc }}</el-tag>
        </el-descriptions-item>
        <el-descriptions-item label="节点数">
          {{ overview.healthy_nodes || 0 }} / {{ overview.node_count || 0 }} 健康
        </el-descriptions-item>
      </el-descriptions>
    </el-card>

    <!-- Ceph 存储集群 -->
    <el-divider content-position="left" style="margin: 30px 0 20px">
      <i class="el-icon-coin"></i> Ceph 存储集群
    </el-divider>

    <el-row :gutter="20" class="stats" v-loading="cephLoading">
      <el-col :span="6">
        <el-card class="stat-card">
          <div class="stat-content">
            <div class="stat-icon" :style="{ background: cephHealthColor }">
              <i class="el-icon-circle-check"></i>
            </div>
            <div class="stat-info">
              <div class="stat-value">{{ cephInfo.health_status || '-' }}</div>
              <div class="stat-label">Ceph 健康状态</div>
            </div>
          </div>
        </el-card>
      </el-col>
      <el-col :span="6">
        <el-card class="stat-card">
          <div class="stat-content">
            <div class="stat-icon" style="background: #409EFF">
              <i class="el-icon-coin"></i>
            </div>
            <div class="stat-info">
              <div class="stat-value">{{ cephInfo.total_capacity || '-' }}</div>
              <div class="stat-label">总存储容量</div>
            </div>
          </div>
        </el-card>
      </el-col>
      <el-col :span="6">
        <el-card class="stat-card">
          <div class="stat-content">
            <div class="stat-icon" style="background: #E6A23C">
              <i class="el-icon-data-board"></i>
            </div>
            <div class="stat-info">
              <div class="stat-value">{{ cephInfo.used_capacity || '-' }}</div>
              <div class="stat-label">已使用 ({{ cephInfo.used_percent ? cephInfo.used_percent.toFixed(1) : 0 }}%)</div>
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
              <div class="stat-value">{{ (cephInfo.osd_summary && cephInfo.osd_summary.up) || 0 }} / {{ (cephInfo.osd_summary && cephInfo.osd_summary.total) || 0 }}</div>
              <div class="stat-label">OSD 在线</div>
            </div>
          </div>
        </el-card>
      </el-col>
    </el-row>

    <!-- Ceph 存储使用率 -->
    <el-row :gutter="20" style="margin-bottom: 20px">
      <el-col :span="12">
        <el-card>
          <div slot="header" class="card-header">
            <span>Ceph 存储使用率</span>
          </div>
          <div class="usage-grid">
            <div class="usage-item">
              <div class="usage-label">存储使用</div>
              <el-progress type="dashboard" :percentage="parseFloat((cephInfo.used_percent || 0).toFixed(1))" :width="120" :color="progressColor(cephInfo.used_percent || 0)">
                <template slot="default">{{ (cephInfo.used_percent || 0).toFixed(1) }}%</template>
              </el-progress>
            </div>
            <div class="usage-item">
              <div class="usage-label">OSD 状态</div>
              <div style="padding-top: 10px">
                <div style="margin-bottom: 8px">
                  <el-tag type="success" size="small">在线 {{ (cephInfo.osd_summary && cephInfo.osd_summary.up) || 0 }}</el-tag>
                  <el-tag type="danger" size="small" v-if="(cephInfo.osd_summary && cephInfo.osd_summary.down) > 0" style="margin-left: 6px">
                    离线 {{ (cephInfo.osd_summary && cephInfo.osd_summary.down) || 0 }}
                  </el-tag>
                </div>
                <div style="color: #909399; font-size: 12px">
                  可用 {{ cephInfo.available_capacity || '-' }}
                </div>
              </div>
            </div>
          </div>
          <div v-if="cephInfo.health_detail" class="health-detail">
            <el-alert type="warning" :closable="false" v-if="cephInfo.health_status !== 'HEALTH_OK'">
              {{ cephInfo.health_detail }}
            </el-alert>
            <el-alert type="success" :closable="false" v-else>
              集群运行正常
            </el-alert>
          </div>
        </el-card>
      </el-col>
      <el-col :span="12">
        <el-card>
          <div slot="header" class="card-header">
            <span>Ceph Monitor 节点</span>
          </div>
          <el-table :data="cephInfo.mon_nodes || []" size="small" style="width: 100%">
            <el-table-column prop="name" label="名称" width="140"></el-table-column>
            <el-table-column prop="ip" label="IP 地址"></el-table-column>
            <el-table-column prop="rank" label="Rank" width="80"></el-table-column>
            <el-table-column label="状态" width="80">
              <template slot-scope="scope">
                <el-tag type="success" size="mini">在线</el-tag>
              </template>
            </el-table-column>
          </el-table>
        </el-card>
      </el-col>
    </el-row>

    <!-- Ceph 存储池 -->
    <el-card style="margin-bottom: 20px">
      <div slot="header" class="card-header">
        <span>存储池</span>
      </div>
      <el-table :data="cephInfo.pools || []" size="small" style="width: 100%">
        <el-table-column prop="name" label="名称" width="200">
          <template slot-scope="scope">
            <span style="font-weight: 500">{{ scope.row.name }}</span>
          </template>
        </el-table-column>
        <el-table-column prop="id" label="ID" width="60"></el-table-column>
        <el-table-column prop="application" label="类型" width="80">
          <template slot-scope="scope">
            <el-tag size="mini" :type="scope.row.application === 'rbd' ? 'primary' : 'info'">
              {{ scope.row.application || '-' }}
            </el-tag>
          </template>
        </el-table-column>
        <el-table-column prop="pg_num" label="PG 数" width="80"></el-table-column>
        <el-table-column prop="objects" label="对象数" width="100"></el-table-column>
        <el-table-column prop="stored" label="已存储" width="100"></el-table-column>
        <el-table-column prop="used" label="已使用" width="100"></el-table-column>
        <el-table-column label="使用率" width="200">
          <template slot-scope="scope">
            <el-progress
              :percentage="parseFloat((scope.row.used_percent || 0).toFixed(2))"
              :color="progressColor(scope.row.used_percent || 0)"
              :stroke-width="14"
              :text-inside="true"
              :format="p => p.toFixed(1) + '%'"
            />
          </template>
        </el-table-column>
        <el-table-column prop="max_avail" label="最大可用" width="120"></el-table-column>
      </el-table>
    </el-card>

    <!-- Ceph OSD 节点列表 -->
    <el-card>
      <div slot="header" class="card-header">
        <span>Ceph OSD 节点</span>
      </div>
      <el-table :data="cephHostNodes" size="small" style="width: 100%">
        <el-table-column prop="name" label="主机名" width="160">
          <template slot-scope="scope">
            <span style="font-weight: 500">{{ scope.row.name }}</span>
          </template>
        </el-table-column>
        <el-table-column label="类型" width="80">
          <template slot-scope="scope">
            <el-tag size="mini">host</el-tag>
          </template>
        </el-table-column>
        <el-table-column prop="osd_count" label="OSD 数量" width="100">
          <template slot-scope="scope">
            <span>{{ scope.row.osd_count }} 个</span>
          </template>
        </el-table-column>
        <el-table-column prop="weight" label="权重" width="100">
          <template slot-scope="scope">
            {{ (scope.row.weight || 0).toFixed(2) }}
          </template>
        </el-table-column>
        <el-table-column label="容量估算" width="120">
          <template slot-scope="scope">
            {{ (scope.row.weight * 1000 / 1024).toFixed(1) }} TiB
          </template>
        </el-table-column>
        <el-table-column label="OSD 详情">
          <template slot-scope="scope">
            <span v-for="osd in getOSDsForHost(scope.row.name)" :key="osd.id" style="margin-right: 4px">
              <el-tag
                :type="osd.status === 'up' ? 'success' : 'danger'"
                size="mini"
              >{{ osd.name }}</el-tag>
            </span>
          </template>
        </el-table-column>
      </el-table>
    </el-card>
  </div>
</template>

<script>
import * as cluster from '@/api/cloud'

export default {
  name: 'ClusterOverview',
  data() {
    return {
      overview: {},
      loading: false,
      cephInfo: {},
      cephLoading: false
    }
  },
  computed: {
    cpuPercent() {
      if (!this.overview.total_cpu) return 0
      return Math.round((this.overview.used_cpu || 0) / this.overview.total_cpu * 100)
    },
    memPercent() {
      if (!this.overview.total_memory) return 0
      return Math.round((this.overview.used_memory || 0) / this.overview.total_memory * 100)
    },
    cephHealthColor() {
      switch (this.cephInfo.health_status) {
        case 'HEALTH_OK': return '#67C23A'
        case 'HEALTH_WARN': return '#E6A23C'
        case 'HEALTH_ERR': return '#F56C6C'
        default: return '#909399'
      }
    },
    cephHostNodes() {
      if (!this.cephInfo.osd_tree) return []
      return this.cephInfo.osd_tree.filter(n => n.type === 'host')
    }
  },
  mounted() {
    this.fetchData()
    this.fetchCephData()
  },
  methods: {
    async fetchData() {
      this.loading = true
      try {
        this.overview = await cluster.getClusterOverview()
      } catch (error) {
        console.error('Failed to fetch cluster overview:', error)
      } finally {
        this.loading = false
      }
    },
    async fetchCephData() {
      this.cephLoading = true
      try {
        this.cephInfo = await cluster.getCephOverview()
      } catch (error) {
        console.error('Failed to fetch Ceph overview:', error)
      } finally {
        this.cephLoading = false
      }
    },
    getOSDsForHost(hostName) {
      if (!this.cephInfo.osd_tree) return []
      const host = this.cephInfo.osd_tree.find(n => n.type === 'host' && n.name === hostName)
      if (!host) return []
      // Find child OSDs (simplified: match by name pattern or use tree structure)
      // OSD tree entries are in order, OSDs follow their host
      const hostIdx = this.cephInfo.osd_tree.findIndex(n => n.type === 'host' && n.name === hostName)
      const osds = []
      for (let i = hostIdx + 1; i < this.cephInfo.osd_tree.length; i++) {
        const node = this.cephInfo.osd_tree[i]
        if (node.type === 'host') break
        if (node.type === 'osd') osds.push(node)
      }
      return osds
    },
    formatCPUShares(shares) {
      if (!shares) return '0'
      return (shares / 1000).toFixed(0) + 'G'
    },
    formatMemoryMB(mb) {
      if (!mb) return '0 MB'
      if (mb >= 1024 * 1024) return (mb / 1024 / 1024).toFixed(1).replace(/\.0$/, '') + ' TB'
      if (mb >= 1024) return (mb / 1024).toFixed(0) + ' GB'
      return mb + ' MB'
    },
    formatDiskMB(mb) {
      if (!mb) return '-'
      if (mb >= 1024 * 1024) return (mb / 1024 / 1024).toFixed(1).replace(/\.0$/, '') + ' TB'
      if (mb >= 1024) return (mb / 1024).toFixed(0) + ' GB'
      return mb + ' MB'
    },
    progressColor(pct) {
      if (pct >= 90) return '#F56C6C'
      if (pct >= 70) return '#E6A23C'
      return '#409EFF'
    }
  }
}
</script>

<style scoped>
.cluster-overview {
  padding: 20px;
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
  font-size: 13px;
  color: #909399;
  margin-top: 4px;
}
.charts {
  margin-bottom: 20px;
}
.chart-card,
.table-card {
  margin-bottom: 20px;
}
.card-header {
  display: flex;
  justify-content: space-between;
  align-items: center;
}
.usage-grid {
  display: flex;
  justify-content: space-around;
  padding: 20px 0;
}
.usage-item {
  text-align: center;
}
.usage-label {
  font-size: 14px;
  color: #606266;
  margin-bottom: 10px;
}
.node-status-grid {
  display: flex;
  justify-content: space-around;
  padding: 30px 0;
}
.status-item {
  text-align: center;
}
.status-count {
  font-size: 36px;
  font-weight: bold;
  color: #909399;
}
.status-count.healthy {
  color: #67C23A;
}
.status-count.eligible {
  color: #409EFF;
}
.status-count.warning {
  color: #F56C6C;
}
.status-label {
  font-size: 14px;
  color: #909399;
  margin-top: 6px;
}
.disk-info {
  padding: 12px 16px;
  background: #f5f7fa;
  border-radius: 4px;
  color: #606266;
  font-size: 14px;
}
.health-detail {
  margin-top: 16px;
}
</style>
