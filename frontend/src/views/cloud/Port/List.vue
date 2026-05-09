<template>
  <div class="port-list">
    <div class="page-header">
      <h2>端口映射</h2>
      <el-button type="primary" @click="handleCreate" v-if="hasPermission('port:create:write')">
        <i class="el-icon-plus"></i> 创建端口映射
      </el-button>
    </div>

    <!-- 筛选栏 -->
    <el-form :inline="true" :model="filters" class="filter-form" size="small">
      <el-form-item label="关键词">
        <el-input v-model="filters.keyword" placeholder="名称/IP/描述" clearable style="width: 180px" @clear="handleSearch" @keyup.enter.native="handleSearch"></el-input>
      </el-form-item>
      <el-form-item label="节点">
        <el-select v-model="filters.node_name" placeholder="全部节点" clearable style="width: 140px" @change="handleSearch">
          <el-option v-for="n in nodes" :key="n.name" :label="n.name" :value="n.name"></el-option>
        </el-select>
      </el-form-item>
      <el-form-item label="项目">
        <el-select v-model="filters.project_id" placeholder="全部项目" clearable filterable style="width: 160px" @change="handleSearch">
          <el-option v-for="p in projects" :key="p.id" :label="p.display_name" :value="p.id"></el-option>
        </el-select>
      </el-form-item>
      <el-form-item label="状态">
        <el-select v-model="filters.status" placeholder="全部状态" clearable style="width: 120px" @change="handleSearch">
          <el-option label="活跃" value="active"></el-option>
          <el-option label="禁用" value="disabled"></el-option>
        </el-select>
      </el-form-item>
      <el-form-item>
        <el-button type="primary" icon="el-icon-search" @click="handleSearch">搜索</el-button>
        <el-button icon="el-icon-refresh" @click="handleResetFilters">重置</el-button>
      </el-form-item>
    </el-form>

    <!-- Batch toolbar -->
    <div v-if="selectedPorts.length > 0" class="batch-toolbar">
      <span class="batch-info">已选择 <strong>{{ selectedPorts.length }}</strong> 条端口映射</span>
      <el-button size="small" type="success" @click="handleBatchAction('enable')">批量启用</el-button>
      <el-button size="small" type="warning" @click="handleBatchAction('disable')">批量禁用</el-button>
      <el-button size="small" type="danger" @click="handleBatchAction('delete')">批量删除</el-button>
    </div>

    <el-table :data="ports" v-loading="loading" style="width: 100%" @selection-change="handleSelectionChange">
      <el-table-column type="selection" width="45"></el-table-column>
      <el-table-column type="index" label="#" width="50"></el-table-column>
      <el-table-column prop="name" label="名称" min-width="120" show-overflow-tooltip></el-table-column>
      <el-table-column prop="node_name" label="节点" width="100">
        <template slot-scope="scope">
          {{ scope.row.node_name || '-' }}
        </template>
      </el-table-column>
      <el-table-column prop="project_name" label="项目" width="100" show-overflow-tooltip>
        <template slot-scope="scope">
          {{ scope.row.project_name || '-' }}
        </template>
      </el-table-column>
      <el-table-column label="IP" width="140">
        <template slot-scope="scope">
          <span v-if="scope.row.vm_name">{{ scope.row.target_ip }} ({{ scope.row.vm_name }})</span>
          <span v-else>{{ scope.row.target_ip }}</span>
        </template>
      </el-table-column>
      <el-table-column label="端口映射" min-width="240">
        <template slot-scope="scope">
          {{ getNodeIP(scope.row.node_name) }}:{{ scope.row.external_port }} → {{ scope.row.target_ip }}:{{ scope.row.internal_port }}
        </template>
      </el-table-column>
      <el-table-column label="状态" width="80">
        <template slot-scope="scope">
          <el-tag :type="scope.row.status === 'active' ? 'success' : 'info'" size="small">
            {{ scope.row.status === 'active' ? '活跃' : '禁用' }}
          </el-tag>
        </template>
      </el-table-column>
      <el-table-column prop="description" label="描述" min-width="120" show-overflow-tooltip></el-table-column>
      <el-table-column label="操作" width="150" fixed="right">
        <template slot-scope="scope">
          <el-button type="text" size="small" @click="handleEdit(scope.row)" v-if="hasPermission('port:create:write')">编辑</el-button>
          <el-button type="text" size="small" style="color: #F56C6C" @click="handleDelete(scope.row)" v-if="hasPermission('port:delete:write')">删除</el-button>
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

    <!-- 创建/编辑对话框 -->
    <el-dialog
      :title="dialogTitle"
      :visible.sync="dialogVisible"
      width="620px"
      @close="resetForm"
    >
      <el-form ref="form" :model="form" :rules="rules" label-width="100px">
        <el-form-item label="名称" prop="name">
          <el-input v-model="form.name" placeholder="请输入名称"></el-input>
        </el-form-item>

        <el-form-item label="节点" prop="node_name">
          <el-select v-model="form.node_name" placeholder="搜索或选择节点" style="width: 100%" filterable clearable @change="handleNodeChange">
            <el-option v-for="n in nodes" :key="n.name" :label="n.name" :value="n.name"></el-option>
          </el-select>
        </el-form-item>

        <el-form-item label="项目" prop="project_id">
          <el-select v-model="form.project_id" placeholder="搜索或选择项目" style="width: 100%" filterable clearable :disabled="!form.node_name" @change="handleProjectChange">
            <el-option v-for="p in filteredProjects" :key="p.id" :label="p.display_name" :value="p.id"></el-option>
          </el-select>
        </el-form-item>

        <el-form-item label="虚机" prop="vm_id">
          <el-select v-model="form.vm_id" placeholder="搜索IP或虚机名称" style="width: 100%" filterable clearable :disabled="!form.project_id" @change="handleVMChange">
            <el-option v-for="vm in filteredVMs" :key="vm.id" :label="`${vm.ip_address || vm.name} (${vm.name})`" :value="vm.id">
              <span>{{ vm.ip_address || '-' }}</span>
              <span style="color: #909399; margin-left: 8px;">({{ vm.name }})</span>
            </el-option>
          </el-select>
        </el-form-item>

        <el-form-item label="协议" prop="protocol">
          <el-radio-group v-model="form.protocol">
            <el-radio label="tcp">TCP</el-radio>
            <el-radio label="udp">UDP</el-radio>
          </el-radio-group>
        </el-form-item>

        <el-form-item label="虚机端口" prop="internal_port">
          <el-input-number v-model="form.internal_port" :min="1" :max="65535" style="width: 100%" placeholder="目标端口"></el-input-number>
        </el-form-item>

        <el-form-item label="主机端口" prop="external_port">
          <div style="display: flex; align-items: center;">
            <el-input-number v-model="form.external_port" :min="1000" :max="65535" style="flex: 1"></el-input-number>
            <el-button type="text" @click="getAvailablePort" style="margin-left: 8px; white-space: nowrap;">自动分配</el-button>
          </div>
          <div class="port-range-hint">
            <template v-if="form.node_name">
              <span>{{ form.node_name }} 可用端口 1000-65535</span>
              <span v-if="usedPorts.length > 0" class="used-ports-text">
                ，已占用 {{ usedPorts.length }} 个：{{ usedPorts.join(', ') }}
              </span>
              <span v-else class="used-ports-text">，暂无占用</span>
              <div v-if="availableRanges.length > 0" class="available-ranges">
                可用段：{{ availableRanges.join('、') }}
              </div>
            </template>
            <template v-else>
              <span class="used-ports-text">请先选择节点查看端口占用情况</span>
            </template>
          </div>
        </el-form-item>

        <el-form-item label="备注" prop="description">
          <el-input v-model="form.description" type="textarea" :rows="3" placeholder="请输入备注"></el-input>
        </el-form-item>
      </el-form>
      <div slot="footer">
        <el-button @click="dialogVisible = false">取消</el-button>
        <el-button type="primary" @click="handleSubmit" :loading="submitting">确定</el-button>
      </div>
    </el-dialog>
  </div>
</template>

<script>
import { getPortList, createPort, updatePort, deletePort, getAvailablePort, batchDeletePorts, batchUpdatePortStatus } from '@/api/cloud/port'
import { getProjectList } from '@/api/cloud/project'
import { getVMs } from '@/api/cloud/vm'
import { getNodes } from '@/api/cloud/cluster'
import { mapGetters } from 'vuex'

export default {
  name: 'PortForwardList',
  data() {
    return {
      ports: [],
      nodes: [],
      projects: [],
      vms: [],
      loading: false,
      filters: {
        keyword: '',
        node_name: '',
        project_id: null,
        status: ''
      },
      pagination: {
        page: 1,
        pageSize: 10,
        total: 0
      },
      dialogVisible: false,
      dialogTitle: '创建端口映射',
      isEdit: false,
      form: {
        id: null,
        name: '',
        protocol: 'tcp',
        external_port: null,
        internal_port: 22,
        target_ip: '',
        node_name: '',
        project_id: null,
        vm_id: null,
        description: ''
      },
      rules: {
        name: [{ required: true, message: '请输入名称', trigger: 'blur' }],
        node_name: [{ required: true, message: '请选择节点', trigger: 'change' }],
        project_id: [{ required: true, message: '请选择项目', trigger: 'change' }],
        external_port: [{ required: true, message: '请输入主机端口', trigger: 'blur' }],
        internal_port: [{ required: true, message: '请输入虚机端口', trigger: 'blur' }]
      },
      submitting: false,
      selectedPorts: [],
      allPortForwards: []   // all port forward records (with node_name)
    }
  },
  computed: {
    ...mapGetters(['hasPermission']),
    // Ports used on the currently selected node
    usedPorts() {
      if (!this.form.node_name) return []
      return this.allPortForwards
        .filter(p => p.node_name === this.form.node_name && p.status === 'active')
        .map(p => p.external_port)
        .sort((a, b) => a - b)
    },
    filteredProjects() {
      if (!this.form.node_name) return []
      // Find projects that have VMs on the selected node
      const projectIds = new Set(
        this.vms
          .filter(vm => vm.node_name === this.form.node_name)
          .map(vm => vm.project_id)
      )
      return this.projects.filter(p => projectIds.has(p.id))
    },
    filteredVMs() {
      if (!this.form.node_name || !this.form.project_id) return []
      return this.vms.filter(vm =>
        vm.node_name === this.form.node_name &&
        vm.project_id === this.form.project_id &&
        vm.ip_address
      )
    },
    availableRanges() {
      const ports = this.usedPorts
      if (ports.length === 0) return ['1000-65535']
      const ranges = []
      let start = 1000
      for (const p of ports) {
        if (p > start) {
          ranges.push(p - start === 1 ? `${start}` : `${start}-${p - 1}`)
        }
        start = p + 1
      }
      if (start <= 65535) {
        ranges.push(start === 65535 ? `${start}` : `${start}-65535`)
      }
      return ranges
    }
  },
  mounted() {
    this.fetchData()
    this.fetchNodes()
    this.fetchProjects()
    this.fetchVMs()
  },
  methods: {
    async fetchData() {
      this.loading = true
      try {
        const params = {
          page: this.pagination.page,
          pageSize: this.pagination.pageSize
        }
        if (this.filters.keyword) params.keyword = this.filters.keyword
        if (this.filters.node_name) params.node_name = this.filters.node_name
        if (this.filters.project_id) params.project_id = this.filters.project_id
        if (this.filters.status) params.status = this.filters.status
        const { items, total } = await getPortList(params)
        this.ports = items
        this.pagination.total = total
      } catch (error) {
        this.$message.error('获取端口映射列表失败')
      } finally {
        this.loading = false
      }
    },
    getNodeIP(nodeName) {
      if (!nodeName) return '-'
      const node = this.nodes.find(n => n.name === nodeName)
      return node && node.address ? node.address : nodeName
    },
    async fetchNodes() {
      try {
        const data = await getNodes()
        // getNodes returns array directly or { items: [] }
        this.nodes = Array.isArray(data) ? data : (data.items || [])
      } catch (error) {
        console.error('Failed to fetch nodes:', error)
      }
    },
    async fetchProjects() {
      try {
        const { items } = await getProjectList({ page: 1, pageSize: 1000 })
        this.projects = items || []
      } catch (error) {
        console.error('Failed to fetch projects:', error)
      }
    },
    async fetchVMs() {
      try {
        const { items } = await getVMs({ page: 1, pageSize: 1000 })
        this.vms = items || []
      } catch (error) {
        console.error('Failed to fetch VMs:', error)
      }
    },
    async fetchUsedPorts() {
      try {
        const { items } = await getPortList({ page: 1, pageSize: 1000 })
        this.allPortForwards = items || []
      } catch (error) {
        console.error('Failed to fetch used ports:', error)
      }
    },
    handleNodeChange() {
      // Reset project and VM when node changes
      this.form.project_id = null
      this.form.vm_id = null
      this.form.target_ip = ''
    },
    handleProjectChange() {
      // Reset VM when project changes
      this.form.vm_id = null
      this.form.target_ip = ''
    },
    handleVMChange(vmId) {
      const vm = this.vms.find(v => v.id === vmId)
      if (vm) {
        this.form.target_ip = vm.ip_address || ''
      }
    },
    handleCreate() {
      this.dialogTitle = '创建端口映射'
      this.isEdit = false
      this.fetchUsedPorts()
      this.dialogVisible = true
    },
    handleEdit(row) {
      this.fetchUsedPorts()
      this.dialogTitle = '编辑端口映射'
      this.isEdit = true
      this.form = {
        id: row.id,
        name: row.name,
        protocol: row.protocol || 'tcp',
        external_port: row.external_port,
        internal_port: row.internal_port,
        target_ip: row.target_ip,
        node_name: row.node_name || '',
        project_id: row.project_id,
        vm_id: row.vm_id || null,
        description: row.description || ''
      }
      this.dialogVisible = true
    },
    async handleDelete(row) {
      try {
        await this.$confirm(`确定要删除端口映射 "${row.name}" 吗？`, '提示', {
          type: 'warning'
        })
        await deletePort(row.id)
        this.$message.success('删除成功')
        this.fetchData()
      } catch (error) {
        if (error !== 'cancel') {
          this.$message.error('删除失败')
        }
      }
    },
    async getAvailablePort() {
      try {
        const { port } = await getAvailablePort()
        this.form.external_port = port
        this.$message.success(`已分配可用端口: ${port}`)
      } catch (error) {
        this.$message.error('获取可用端口失败')
      }
    },
    async handleSubmit() {
      try {
        await this.$refs.form.validate()
        this.submitting = true

        const data = {
          name: this.form.name,
          protocol: this.form.protocol,
          external_port: this.form.external_port,
          internal_port: this.form.internal_port,
          target_ip: this.form.target_ip,
          project_id: this.form.project_id,
          vm_id: this.form.vm_id,
          description: this.form.description
        }

        if (this.isEdit) {
          await updatePort(this.form.id, data)
          this.$message.success('更新成功')
        } else {
          await createPort(data)
          this.$message.success('创建成功')
        }

        this.dialogVisible = false
        this.fetchData()
      } catch (error) {
        if (error !== false) {
          const msg = (error && error.response && error.response.data && error.response.data.message) || (this.isEdit ? '更新失败' : '创建失败')
          this.$message.error(msg)
        }
      } finally {
        this.submitting = false
      }
    },
    resetForm() {
      this.$refs.form && this.$refs.form.resetFields()
      this.form = {
        id: null,
        name: '',
        protocol: 'tcp',
        external_port: null,
        internal_port: 22,
        target_ip: '',
        node_name: '',
        project_id: null,
        vm_id: null,
        description: ''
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
    handleSearch() {
      this.pagination.page = 1
      this.fetchData()
    },
    handleResetFilters() {
      this.filters = {
        keyword: '',
        node_name: '',
        project_id: null,
        status: ''
      }
      this.pagination.page = 1
      this.fetchData()
    },
    handleSelectionChange(selection) {
      this.selectedPorts = selection
    },
    async handleBatchAction(action) {
      const ids = this.selectedPorts.map(p => p.id)
      const count = ids.length
      const actionLabels = {
        'enable': '启用',
        'disable': '禁用',
        'delete': '删除'
      }
      const label = actionLabels[action]

      try {
        await this.$confirm(`确定要批量${label} ${count} 条端口映射吗？`, `批量${label}`, {
          type: action === 'delete' ? 'warning' : 'info'
        })
      } catch {
        return
      }

      try {
        let result
        if (action === 'delete') {
          result = await batchDeletePorts(ids)
        } else {
          const status = action === 'enable' ? 'active' : 'disabled'
          result = await batchUpdatePortStatus(ids, status)
        }
        const data = result.data || result
        if (data.failed > 0) {
          this.$message.warning(`批量${label}完成：成功 ${data.success} 条，失败 ${data.failed} 条`)
        } else {
          this.$message.success(`批量${label}成功：${data.success} 条`)
        }
        this.selectedPorts = []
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
.port-list {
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

.pagination {
  margin-top: 20px;
  text-align: right;
}

.filter-form {
  margin-bottom: 16px;
  padding: 16px;
  background: #f5f7fa;
  border-radius: 4px;
}

.filter-form .el-form-item {
  margin-bottom: 0;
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

.port-range-hint {
  font-size: 12px;
  color: #909399;
  line-height: 1.5;
  margin-top: 4px;
}

.used-ports-text {
  color: #E6A23C;
}
</style>
