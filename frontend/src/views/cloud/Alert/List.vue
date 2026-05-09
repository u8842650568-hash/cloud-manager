<template>
  <div class="alert-list">
    <div class="page-header">
      <h2>告警规则管理</h2>
      <div class="header-actions">
        <el-button type="primary" @click="handleCreate" v-if="hasPermission('alert:create:write')">
          <i class="el-icon-plus"></i> 创建告警规则
        </el-button>
        <el-button type="success" @click="handleCheck" :loading="checking">
          <i class="el-icon-refresh"></i> 手动检查
        </el-button>
      </div>
    </div>

    <el-table :data="alerts" v-loading="loading" style="width: 100%">
      <el-table-column prop="id" label="ID" width="60"></el-table-column>
      <el-table-column prop="name" label="规则名称" min-width="180"></el-table-column>
      <el-table-column prop="metric" label="监控指标" min-width="200" show-overflow-tooltip></el-table-column>
      <el-table-column label="阈值条件" width="150">
        <template slot-scope="scope">
          {{ scope.row.operator }} {{ scope.row.threshold }}
        </template>
      </el-table-column>
      <el-table-column prop="duration" label="持续时间" width="100"></el-table-column>
      <el-table-column label="状态" width="100">
        <template slot-scope="scope">
          <el-switch
            v-model="scope.row.enabled"
            active-color="#13ce66"
            @change="handleToggle(scope.row)"
          ></el-switch>
        </template>
      </el-table-column>
      <el-table-column prop="trigger_count" label="触发次数" width="100"></el-table-column>
      <el-table-column label="操作" width="180" fixed="right">
        <template slot-scope="scope">
          <el-button type="text" size="small" @click="handleView(scope.row)">查看</el-button>
          <el-button type="text" size="small" @click="handleEdit(scope.row)" v-if="hasPermission('alert:update:write')">编辑</el-button>
          <el-button type="text" size="small" @click="handleDelete(scope.row)" v-if="hasPermission('alert:delete:write')">删除</el-button>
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
      width="700px"
      @close="resetForm"
    >
      <el-form ref="form" :model="form" :rules="rules" label-width="120px">
        <el-form-item label="规则名称" prop="name">
          <el-input v-model="form.name" placeholder="请输入规则名称"></el-input>
        </el-form-item>
        <el-form-item label="监控指标" prop="metric">
          <el-input v-model="form.metric" placeholder="例如: avg(rate(node_cpu_seconds_total[5m])) * 100"></el-input>
        </el-form-item>
        <el-form-item label="阈值" prop="threshold">
          <el-input-number v-model="form.threshold" :precision="2" style="width: 200px"></el-input-number>
        </el-form-item>
        <el-form-item label="操作符" prop="operator">
          <el-select v-model="form.operator" placeholder="请选择操作符">
            <el-option label="大于 (>)" value=">"></el-option>
            <el-option label="大于等于 (>=)" value=">="></el-option>
            <el-option label="小于 (<)" value="<"></el-option>
            <el-option label="小于等于 (<=)" value="<="></el-option>
            <el-option label="等于 (=)" value="=="></el-option>
            <el-option label="不等于 (!=)" value="!="></el-option>
          </el-select>
        </el-form-item>
        <el-form-item label="持续时间" prop="duration">
          <el-input v-model="form.duration" placeholder="例如: 5m, 1h"></el-input>
        </el-form-item>
        <el-form-item label="严重程度" prop="severity">
          <el-radio-group v-model="form.severity">
            <el-radio label="critical">严重</el-radio>
            <el-radio label="warning">警告</el-radio>
            <el-radio label="info">信息</el-radio>
          </el-radio-group>
        </el-form-item>
        <el-form-item label="描述" prop="description">
          <el-input v-model="form.description" type="textarea" :rows="3" placeholder="请输入描述"></el-input>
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
import { getAlertRules, createAlertRule, updateAlertRule, deleteAlertRule, enableAlertRule, disableAlertRule, checkAlerts } from '@/api/cloud'
import { mapGetters } from 'vuex'

export default {
  name: 'AlertRuleList',
  data() {
    return {
      alerts: [],
      loading: false,
      checking: false,
      pagination: {
        page: 1,
        pageSize: 10,
        total: 0
      },
      dialogVisible: false,
      dialogTitle: '创建告警规则',
      isEdit: false,
      form: {
        id: null,
        name: '',
        metric: '',
        threshold: 80,
        operator: '>',
        duration: '5m',
        severity: 'warning',
        description: ''
      },
      rules: {
        name: [{ required: true, message: '请输入规则名称', trigger: 'blur' }],
        metric: [{ required: true, message: '请输入监控指标', trigger: 'blur' }],
        threshold: [{ required: true, message: '请输入阈值', trigger: 'blur' }],
        operator: [{ required: true, message: '请选择操作符', trigger: 'change' }],
        duration: [{ required: true, message: '请输入持续时间', trigger: 'blur' }]
      },
      submitting: false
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
        const { items, total } = await getAlertRules({
          page: this.pagination.page,
          pageSize: this.pagination.pageSize
        })
        this.alerts = items
        this.pagination.total = total
      } catch (error) {
        this.$message.error('获取告警规则列表失败')
      } finally {
        this.loading = false
      }
    },
    handleCreate() {
      this.dialogTitle = '创建告警规则'
      this.isEdit = false
      this.dialogVisible = true
    },
    handleView(row) {
      this.$router.push(`/cloud/alerts/${row.id}`)
    },
    handleEdit(row) {
      this.dialogTitle = '编辑告警规则'
      this.isEdit = true
      this.form = { ...row }
      this.dialogVisible = true
    },
    async handleDelete(row) {
      try {
        await this.$confirm(`确定要删除告警规则 "${row.name}" 吗？`, '提示', {
          type: 'warning'
        })
        await deleteAlertRule(row.id)
        this.$message.success('删除成功')
        this.fetchData()
      } catch (error) {
        if (error !== 'cancel') {
          this.$message.error('删除失败')
        }
      }
    },
    async handleToggle(row) {
      try {
        if (row.enabled) {
          await enableAlertRule(row.id)
          this.$message.success('已启用')
        } else {
          await disableAlertRule(row.id)
          this.$message.success('已禁用')
        }
      } catch (error) {
        row.enabled = !row.enabled
        this.$message.error('操作失败')
      }
    },
    async handleCheck() {
      this.checking = true
      try {
        await checkAlerts()
        this.$message.success('告警检查完成')
        this.fetchData()
      } catch (error) {
        this.$message.error('告警检查失败')
      } finally {
        this.checking = false
      }
    },
    async handleSubmit() {
      try {
        await this.$refs.form.validate()
        this.submitting = true

        if (this.isEdit) {
          await updateAlertRule(this.form.id, this.form)
          this.$message.success('更新成功')
        } else {
          await createAlertRule(this.form)
          this.$message.success('创建成功')
        }

        this.dialogVisible = false
        this.fetchData()
      } catch (error) {
        if (error !== false) {
          this.$message.error(this.isEdit ? '更新失败' : '创建失败')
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
        metric: '',
        threshold: 80,
        operator: '>',
        duration: '5m',
        severity: 'warning',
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
    }
  }
}
</script>

<style scoped>
.alert-list {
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
