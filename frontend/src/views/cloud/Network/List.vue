<template>
  <div class="network-list">
    <div class="page-header">
      <h2>网络管理</h2>
      <div class="header-actions">
        <el-select v-model="filters.node_name" placeholder="选择节点" clearable @change="fetchData" style="width: 180px; margin-right: 10px">
          <el-option v-for="n in nodes" :key="n.name" :label="n.name + (n.address ? ' (' + n.address + ')' : '')" :value="n.name"></el-option>
        </el-select>
        <el-select v-model="filters.status" placeholder="状态筛选" clearable @change="fetchData" style="width: 120px; margin-right: 10px">
          <el-option label="活跃" value="active"></el-option>
          <el-option label="未激活" value="inactive"></el-option>
          <el-option label="错误" value="error"></el-option>
        </el-select>
        <el-button @click="handleSync" :loading="syncing" v-if="hasPermission('network:create:write')">
          <i class="el-icon-refresh"></i> 同步网络
        </el-button>
        <el-button type="primary" @click="handleCreate" v-if="hasPermission('network:create:write')">
          <i class="el-icon-plus"></i> 创建网络
        </el-button>
      </div>
    </div>

    <el-table :data="networks" v-loading="loading" style="width: 100%">
      <el-table-column prop="id" label="ID" width="60"></el-table-column>
      <el-table-column prop="name" label="名称" min-width="140"></el-table-column>
      <el-table-column prop="bridge_name" label="网桥设备" width="130"></el-table-column>
      <el-table-column label="状态" width="90">
        <template slot-scope="scope">
          <el-tag :type="getStatusType(scope.row.status)" size="small">
            {{ getStatusText(scope.row.status) }}
          </el-tag>
        </template>
      </el-table-column>
      <el-table-column prop="subnet" label="子网" width="160"></el-table-column>
      <el-table-column prop="gateway" label="网关" width="130"></el-table-column>
      <el-table-column label="DHCP范围" width="220">
        <template slot-scope="scope">
          <span v-if="scope.row.dhcp_start && scope.row.dhcp_end">
            {{ scope.row.dhcp_start }} - {{ scope.row.dhcp_end }}
          </span>
          <span v-else style="color: #909399">-</span>
        </template>
      </el-table-column>
      <el-table-column prop="node_name" label="所在节点" width="120"></el-table-column>
      <el-table-column label="自动启动" width="90">
        <template slot-scope="scope">
          <el-tag :type="scope.row.auto_start ? 'success' : 'info'" size="mini">
            {{ scope.row.auto_start ? '是' : '否' }}
          </el-tag>
        </template>
      </el-table-column>
      <el-table-column label="操作" width="140" fixed="right">
        <template slot-scope="scope">
          <el-button type="text" size="small" @click="handleEdit(scope.row)" v-if="hasPermission('network:create:write') && scope.row.name !== 'default'">编辑</el-button>
          <el-button type="text" size="small" style="color: #F56C6C" @click="handleDelete(scope.row)" v-if="hasPermission('network:delete:write') && scope.row.name !== 'default'">删除</el-button>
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

    <!-- 编辑网络对话框 -->
    <el-dialog title="编辑网络" :visible.sync="editDialogVisible" width="560px" :close-on-click-modal="false">
      <el-form ref="editForm" :model="editForm" :rules="editRules" label-width="120px">
        <el-form-item label="网络名称">
          <el-input :value="editForm.name" disabled></el-input>
        </el-form-item>
        <el-form-item label="所在节点">
          <el-input :value="editForm.node_name" disabled></el-input>
        </el-form-item>
        <el-form-item label="子网 (CIDR)" prop="subnet">
          <el-input v-model="editForm.subnet" placeholder="如: 192.168.100.0/24" @change="onSubnetChange"></el-input>
        </el-form-item>
        <el-form-item label="网关" prop="gateway">
          <el-input v-model="editForm.gateway" placeholder="如: 192.168.100.1"></el-input>
        </el-form-item>
        <el-form-item label="DHCP 起始 IP">
          <el-input v-model="editForm.dhcp_start" placeholder="如: 192.168.100.100"></el-input>
        </el-form-item>
        <el-form-item label="DHCP 结束 IP">
          <el-input v-model="editForm.dhcp_end" placeholder="如: 192.168.100.200"></el-input>
        </el-form-item>
        <el-form-item label="描述">
          <el-input v-model="editForm.description" type="textarea" :rows="2"></el-input>
        </el-form-item>
      </el-form>
      <div slot="footer">
        <el-button @click="editDialogVisible = false">取消</el-button>
        <el-button type="primary" @click="submitEdit" :loading="editSubmitting">确定</el-button>
      </div>
    </el-dialog>
  </div>
</template>

<script>
import { getNetworkList, deleteNetwork, syncNetworks, updateNetwork } from '@/api/cloud/network'
import { getNodes } from '@/api/cloud/cluster'
import { mapGetters } from 'vuex'

export default {
  name: 'NetworkList',
  data() {
    return {
      networks: [],
      nodes: [],
      loading: false,
      syncing: false,
      filters: {
        node_name: '',
        status: ''
      },
      pagination: {
        page: 1,
        pageSize: 10,
        total: 0
      },
      // 编辑对话框
      editDialogVisible: false,
      editSubmitting: false,
      editForm: {
        id: null,
        name: '',
        node_name: '',
        subnet: '',
        gateway: '',
        dhcp_start: '',
        dhcp_end: '',
        description: ''
      },
      editRules: {
        subnet: [
          { required: true, message: '请输入子网', trigger: 'blur' }
        ],
        gateway: [
          { required: true, message: '请输入网关', trigger: 'blur' }
        ]
      }
    }
  },
  computed: {
    ...mapGetters(['hasPermission'])
  },
  mounted() {
    this.fetchData()
    this.fetchNodes()
  },
  methods: {
    async fetchData() {
      this.loading = true
      try {
        const { items, total } = await getNetworkList({
          page: this.pagination.page,
          pageSize: this.pagination.pageSize,
          ...this.filters
        })
        this.networks = items || []
        this.pagination.total = total || 0
      } catch (error) {
        this.$message.error('获取网络列表失败')
      } finally {
        this.loading = false
      }
    },
    async fetchNodes() {
      try {
        const data = await getNodes()
        this.nodes = (data || []).map(n => ({
          name: n.name,
          address: n.address,
          status: n.status || 'ready'
        }))
      } catch (error) {
        console.error('Failed to fetch nodes:', error)
        this.nodes = []
      }
    },
    async handleSync() {
      this.syncing = true
      try {
        const result = await syncNetworks()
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
      this.$router.push('/cloud/networks/create')
    },
    onSubnetChange(val) {
      const match = val && val.match(/^(\d+)\.(\d+)\.(\d+)\.\d+\/(\d+)$/)
      if (match) {
        const prefix = match[1] + '.' + match[2] + '.' + match[3]
        this.editForm.gateway = prefix + '.1'
        this.editForm.dhcp_start = prefix + '.100'
        this.editForm.dhcp_end = prefix + '.200'
      }
    },
    handleEdit(row) {
      this.editForm = {
        id: row.id,
        name: row.name,
        node_name: row.node_name,
        subnet: row.subnet || '',
        gateway: row.gateway || '',
        dhcp_start: row.dhcp_start || '',
        dhcp_end: row.dhcp_end || '',
        description: row.description || ''
      }
      this.editDialogVisible = true
    },
    async submitEdit() {
      try {
        await this.$refs.editForm.validate()
      } catch {
        return
      }
      this.editSubmitting = true
      try {
        await updateNetwork(this.editForm.id, {
          subnet: this.editForm.subnet,
          gateway: this.editForm.gateway,
          dhcp_start: this.editForm.dhcp_start,
          dhcp_end: this.editForm.dhcp_end,
          description: this.editForm.description
        })
        this.$message.success('网络已更新')
        this.editDialogVisible = false
        this.fetchData()
      } catch (error) {
        const msg = error.response?.data?.message || error.message || '更新失败'
        this.$message.error(msg)
      } finally {
        this.editSubmitting = false
      }
    },
    async handleDelete(row) {
      try {
        await this.$confirm(
          `确定要删除网络 "${row.name}" 吗？该网络上的虚拟机可能会失去网络连接。`,
          '删除确认',
          { type: 'warning' }
        )
        await deleteNetwork(row.id)
        this.$message.success('网络已删除')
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
        active: 'success',
        inactive: 'info',
        error: 'danger'
      }
      return types[status] || 'info'
    },
    getStatusText(status) {
      const texts = {
        active: '活跃',
        inactive: '未激活',
        error: '错误'
      }
      return texts[status] || status
    }
  }
}
</script>

<style scoped>
.network-list {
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
