<template>
  <div class="service-list">
    <div class="page-header">
      <h2>服务发现</h2>
      <el-button type="primary" icon="el-icon-refresh" @click="fetchData" :loading="loading">刷新</el-button>
    </div>

    <el-table :data="services" v-loading="loading" style="width: 100%">
      <el-table-column prop="name" label="服务名称" min-width="200"></el-table-column>
      <el-table-column label="实例列表" min-width="300">
        <template slot-scope="scope">
          <el-tag v-for="(inst, idx) in scope.row.instances" :key="idx" size="small" style="margin: 2px">
            {{ inst }}
          </el-tag>
          <span v-if="!scope.row.instances || scope.row.instances.length === 0" style="color: #909399">无实例</span>
        </template>
      </el-table-column>
      <el-table-column label="状态" width="120">
        <template slot-scope="scope">
          <el-tag :type="scope.row.status === 'passing' ? 'success' : 'danger'" size="small">
            {{ scope.row.status === 'passing' ? '正常' : '异常' }}
          </el-tag>
        </template>
      </el-table-column>
      <el-table-column label="地址" width="200">
        <template slot-scope="scope">
          {{ scope.row.address || '-' }}
        </template>
      </el-table-column>
      <el-table-column label="端口" width="100">
        <template slot-scope="scope">
          {{ scope.row.port || '-' }}
        </template>
      </el-table-column>
    </el-table>

    <!-- KV Store -->
    <el-card class="kv-card" style="margin-top: 20px">
      <div slot="header" class="card-header">
        <span>Consul KV 存储</span>
        <div>
          <el-input v-model="kvPrefix" placeholder="输入前缀筛选" size="small" style="width: 200px; margin-right: 10px"></el-input>
          <el-button type="primary" size="small" @click="fetchKVData">查询</el-button>
          <el-button type="success" size="small" @click="handleKVPut">写入</el-button>
        </div>
      </div>
      <el-table :data="kvData" v-loading="kvLoading" style="width: 100%" max-height="400">
        <el-table-column prop="key" label="Key" min-width="300"></el-table-column>
        <el-table-column prop="value" label="Value" min-width="400" show-overflow-tooltip></el-table-column>
        <el-table-column label="操作" width="100" fixed="right">
          <template slot-scope="scope">
            <el-button type="text" size="small" @click="handleKVDelete(scope.row)">删除</el-button>
          </template>
        </el-table-column>
      </el-table>
    </el-card>

    <!-- KV 写入对话框 -->
    <el-dialog title="写入 KV" :visible.sync="kvDialogVisible" width="500px">
      <el-form ref="kvForm" :model="kvForm" label-width="80px">
        <el-form-item label="Key" prop="key" required>
          <el-input v-model="kvForm.key" placeholder="请输入 Key"></el-input>
        </el-form-item>
        <el-form-item label="Value" prop="value" required>
          <el-input v-model="kvForm.value" type="textarea" :rows="5" placeholder="请输入 Value"></el-input>
        </el-form-item>
      </el-form>
      <div slot="footer">
        <el-button @click="kvDialogVisible = false">取消</el-button>
        <el-button type="primary" @click="handleKVSubmit">确定</el-button>
      </div>
    </el-dialog>
  </div>
</template>

<script>
import { getServices, getKVList, putKV, deleteKV } from '@/api/cloud'

export default {
  name: 'ServiceList',
  data() {
    return {
      services: [],
      loading: false,
      kvData: [],
      kvLoading: false,
      kvPrefix: '',
      kvDialogVisible: false,
      kvForm: {
        key: '',
        value: ''
      }
    }
  },
  mounted() {
    this.fetchData()
    this.fetchKVData()
  },
  methods: {
    async fetchData() {
      this.loading = true
      try {
        this.services = await getServices()
      } catch (error) {
        this.$message.error('获取服务列表失败')
      } finally {
        this.loading = false
      }
    },
    async fetchKVData() {
      this.kvLoading = true
      try {
        const data = await getKVList({ prefix: this.kvPrefix })
        this.kvData = data
      } catch (error) {
        this.$message.error('获取 KV 数据失败')
      } finally {
        this.kvLoading = false
      }
    },
    handleKVPut() {
      this.kvForm = { key: '', value: '' }
      this.kvDialogVisible = true
    },
    async handleKVSubmit() {
      if (!this.kvForm.key || !this.kvForm.value) {
        this.$message.warning('请输入 Key 和 Value')
        return
      }
      try {
        await putKV(this.kvForm)
        this.$message.success('写入成功')
        this.kvDialogVisible = false
        this.fetchKVData()
      } catch (error) {
        this.$message.error('写入失败')
      }
    },
    async handleKVDelete(row) {
      try {
        await this.$confirm(`确定要删除 KV "${row.key}" 吗？`, '提示', { type: 'warning' })
        await deleteKV(row.key)
        this.$message.success('删除成功')
        this.fetchKVData()
      } catch (error) {
        if (error !== 'cancel') {
          this.$message.error('删除失败')
        }
      }
    }
  }
}
</script>

<style scoped>
.service-list {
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

.card-header {
  display: flex;
  justify-content: space-between;
  align-items: center;
}
</style>
