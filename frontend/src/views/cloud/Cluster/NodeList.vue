<template>
  <div class="node-list">
    <div class="page-header">
      <h2>节点列表</h2>
      <el-button type="primary" icon="el-icon-refresh" @click="refreshCurrentTab" :loading="loading">刷新</el-button>
    </div>

    <el-tabs v-model="activeTab" @tab-click="onTabClick">
      <el-tab-pane label="Nomad 节点" name="nomad">
        <el-table :data="nodes" v-loading="loading" style="width: 100%" border>
      <el-table-column prop="name" label="节点名称" min-width="120" fixed>
        <template slot-scope="scope">
          <span style="font-weight:600">{{ scope.row.name }}</span>
        </template>
      </el-table-column>

      <el-table-column label="IP 地址" width="140">
        <template slot-scope="scope">
          <span>{{ scope.row.address }}</span>
        </template>
      </el-table-column>

      <el-table-column label="状态" width="90" align="center">
        <template slot-scope="scope">
          <el-tag :type="statusTag(scope.row.status)" size="mini" effect="dark">
            {{ statusText(scope.row.status) }}
          </el-tag>
        </template>
      </el-table-column>

      <el-table-column label="CPU" width="180">
        <template slot-scope="scope">
          <div v-if="scope.row.resources">
            <div style="font-size:12px;color:#606266;margin-bottom:4px">
              {{ scope.row.resources.cores }} 核
              <span style="color:#909399;margin-left:4px">
                ({{ formatCPUShares(scope.row.resources.cpu_allocated) }} / {{ formatCPUShares(scope.row.resources.cpu) }})
              </span>
            </div>
            <el-progress
              :percentage="cpuPercent(scope.row)"
              :stroke-width="10"
              :color="progressColor(cpuPercent(scope.row))"
            />
          </div>
          <span v-else style="color:#909399">-</span>
        </template>
      </el-table-column>

      <el-table-column label="内存" width="180">
        <template slot-scope="scope">
          <div v-if="scope.row.resources">
            <div style="font-size:12px;color:#606266;margin-bottom:4px">
              {{ formatMB(scope.row.resources.mem_allocated) }} / {{ formatMB(scope.row.resources.memory_mb) }}
            </div>
            <el-progress
              :percentage="memPercent(scope.row)"
              :stroke-width="10"
              :color="progressColor(memPercent(scope.row))"
            />
          </div>
          <span v-else style="color:#909399">-</span>
        </template>
      </el-table-column>

      <el-table-column label="磁盘" width="110">
        <template slot-scope="scope">
          <span v-if="scope.row.resources">{{ formatDisk(scope.row.resources.disk_mb) }}</span>
          <span v-else style="color:#909399">-</span>
        </template>
      </el-table-column>

      <el-table-column label="操作系统" width="140">
        <template slot-scope="scope">
          <span>{{ scope.row.os || '-' }}</span>
        </template>
      </el-table-column>

      <el-table-column label="驱动" min-width="180">
        <template slot-scope="scope">
          <template v-if="scope.row.drivers">
            <el-tag
              v-for="(healthy, name) in scope.row.drivers"
              :key="name"
              :type="healthy ? 'success' : 'danger'"
              size="mini"
              effect="plain"
              style="margin:2px"
            >{{ name }}</el-tag>
          </template>
          <span v-else style="color:#909399">-</span>
        </template>
      </el-table-column>
    </el-table>
      </el-tab-pane>

      <el-tab-pane label="Ceph 群集" name="ceph">
        <!-- Ceph 统计卡片 -->
        <el-row :gutter="20" class="ceph-stats" v-loading="cephLoading">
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
                  <div class="stat-value">{{ cephOsdUp }} / {{ cephOsdTotal }}</div>
                  <div class="stat-label">OSD 在线</div>
                </div>
              </div>
            </el-card>
          </el-col>
        </el-row>

        <!-- Ceph 存储使用率 + 健康告警 -->
        <el-row :gutter="20" style="margin-bottom: 20px">
          <el-col :span="12">
            <el-card>
              <div slot="header" class="card-header"><span>存储使用率</span></div>
              <div class="usage-grid">
                <div class="usage-item">
                  <div class="usage-label">存储使用</div>
                  <el-progress type="dashboard" :percentage="parseFloat((cephInfo.used_percent || 0).toFixed(1))" :width="120" :color="progressColor(cephInfo.used_percent || 0)">
                    <template slot="default">{{ (cephInfo.used_percent || 0).toFixed(1) }}%</template>
                  </el-progress>
                </div>
                <div class="usage-item">
                  <div class="usage-label">OSD 状态</div>
                  <div style="padding-top:10px">
                    <el-tag type="success" size="small">在线 {{ cephOsdUp }}</el-tag>
                    <el-tag type="danger" size="small" v-if="cephOsdDown > 0" style="margin-left:6px">离线 {{ cephOsdDown }}</el-tag>
                    <div style="color:#909399;font-size:12px;margin-top:8px">可用 {{ cephInfo.available_capacity || '-' }}</div>
                  </div>
                </div>
              </div>
              <div v-if="cephInfo.health_detail" class="health-detail">
                <el-alert type="warning" :closable="false" v-if="cephInfo.health_status !== 'HEALTH_OK'">
                  {{ cephInfo.health_detail }}
                </el-alert>
                <el-alert type="success" :closable="false" v-else>集群运行正常</el-alert>
              </div>
            </el-card>
          </el-col>
          <el-col :span="12">
            <el-card>
              <div slot="header" class="card-header"><span>Ceph Monitor 节点</span></div>
              <el-table :data="cephInfo.mon_nodes || []" size="small" style="width:100%">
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

        <!-- Ceph OSD 节点列表 -->
        <el-card style="margin-bottom: 20px">
          <div slot="header" class="card-header"><span>Ceph OSD 节点</span></div>
          <el-table :data="cephHostNodes" size="small" style="width: 100%" border>
            <el-table-column prop="name" label="主机名" width="160">
              <template slot-scope="scope">
                <span style="font-weight:500">{{ scope.row.name }}</span>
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
                <span v-for="osd in getOSDsForHost(scope.row.name)" :key="osd.id" style="margin-right:4px">
                  <el-tag :type="osd.status === 'up' ? 'success' : 'danger'" size="mini">{{ osd.name }}</el-tag>
                </span>
              </template>
            </el-table-column>
          </el-table>
        </el-card>

        <!-- Ceph 存储池 -->
        <el-card>
          <div slot="header" class="card-header"><span>存储池</span></div>
          <el-table :data="cephInfo.pools || []" size="small" style="width: 100%" border>
            <el-table-column prop="name" label="名称" width="200">
              <template slot-scope="scope">
                <span style="font-weight:500">{{ scope.row.name }}</span>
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
      </el-tab-pane>
    </el-tabs>
  </div>
</template>

<script>
import * as cluster from '@/api/cloud'

export default {
  name: 'NodeList',
  data() {
    return {
      activeTab: 'nomad',
      nodes: [],
      loading: false,
      cephInfo: {},
      cephLoading: false
    }
  },
  computed: {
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
    },
    cephOsdUp() {
      return (this.cephInfo.osd_summary && this.cephInfo.osd_summary.up) || 0
    },
    cephOsdTotal() {
      return (this.cephInfo.osd_summary && this.cephInfo.osd_summary.total) || 0
    },
    cephOsdDown() {
      return (this.cephInfo.osd_summary && this.cephInfo.osd_summary.down) || 0
    }
  },
  mounted() {
    this.fetchData()
  },
  methods: {
    onTabClick(tab) {
      if (tab.name === 'ceph' && !this.cephInfo.health_status) {
        this.fetchCephData()
      }
    },
    refreshCurrentTab() {
      if (this.activeTab === 'ceph') {
        this.fetchCephData()
      } else {
        this.fetchData()
      }
    },
    async fetchData() {
      this.loading = true
      try {
        this.nodes = await cluster.getNodeList()
      } catch (error) {
        this.$message.error('获取节点列表失败')
      } finally {
        this.loading = false
      }
    },
    async fetchCephData() {
      this.cephLoading = true
      try {
        this.cephInfo = await cluster.getCephOverview()
      } catch (error) {
        this.$message.error('获取Ceph集群信息失败')
      } finally {
        this.cephLoading = false
      }
    },
    getOSDsForHost(hostName) {
      if (!this.cephInfo.osd_tree) return []
      const hostIdx = this.cephInfo.osd_tree.findIndex(n => n.type === 'host' && n.name === hostName)
      if (hostIdx < 0) return []
      const osds = []
      for (let i = hostIdx + 1; i < this.cephInfo.osd_tree.length; i++) {
        const node = this.cephInfo.osd_tree[i]
        if (node.type === 'host') break
        if (node.type === 'osd') osds.push(node)
      }
      return osds
    },
    cpuPercent(node) {
      if (!node.resources || !node.resources.cpu) return 0
      return Math.round((node.resources.cpu_allocated / node.resources.cpu) * 100)
    },
    memPercent(node) {
      if (!node.resources || !node.resources.memory_mb) return 0
      return Math.round((node.resources.mem_allocated / node.resources.memory_mb) * 100)
    },
    formatCPUShares(shares) {
      if (!shares) return '0'
      return (shares / 1000).toFixed(0) + ' GHz'
    },
    formatMB(mb) {
      if (!mb) return '0 MB'
      if (mb >= 1024) return (mb / 1024).toFixed(0) + ' GB'
      return mb + ' MB'
    },
    formatDisk(mb) {
      if (!mb) return '-'
      if (mb >= 1024 * 1024) return (mb / 1024 / 1024).toFixed(1).replace(/\.0$/, '') + ' TB'
      if (mb >= 1024) return (mb / 1024).toFixed(0) + ' GB'
      return mb + ' MB'
    },
    statusTag(status) {
      const map = { ready: 'success', down: 'danger', initializing: 'warning' }
      return map[status] || 'info'
    },
    statusText(status) {
      const map = { ready: '就绪', down: '离线', initializing: '初始化' }
      return map[status] || status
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
.node-list {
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
.ceph-stats {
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
.health-detail {
  margin-top: 16px;
}
</style>
