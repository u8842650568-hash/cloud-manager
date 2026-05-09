<template>
  <div class="flavor-list">
    <div class="page-header">
      <h2>规格管理</h2>
      <div class="header-actions">
        <el-button type="primary" @click="handleCreate" v-if="hasPermission('flavor:create:write')">
          <i class="el-icon-plus"></i> 创建规格
        </el-button>
      </div>
    </div>

    <el-table :data="flavors" v-loading="loading" style="width: 100%">
      <el-table-column prop="id" label="ID" width="60"></el-table-column>
      <el-table-column prop="name" label="标识" width="160"></el-table-column>
      <el-table-column prop="display_name" label="名称" min-width="150"></el-table-column>
      <el-table-column label="CPU" width="80">
        <template slot-scope="scope">
          {{ scope.row.cpu }} 核
        </template>
      </el-table-column>
      <el-table-column label="内存" width="100">
        <template slot-scope="scope">
          {{ formatMemory(scope.row.memory) }}
        </template>
      </el-table-column>
      <el-table-column prop="description" label="描述" min-width="150" show-overflow-tooltip></el-table-column>
      <el-table-column prop="vm_count" label="关联 VM" width="90" align="center"></el-table-column>
      <el-table-column label="状态" width="80" align="center">
        <template slot-scope="scope">
          <el-tag :type="scope.row.enabled ? 'success' : 'info'" size="mini">
            {{ scope.row.enabled ? '启用' : '停用' }}
          </el-tag>
        </template>
      </el-table-column>
      <el-table-column prop="sort_order" label="排序" width="70" align="center"></el-table-column>
      <el-table-column label="操作" width="150" fixed="right">
        <template slot-scope="scope">
          <el-button type="text" size="small" @click="handleEdit(scope.row)" v-if="hasPermission('flavor:update:write')">编辑</el-button>
          <el-button type="text" size="small" style="color: #F56C6C" @click="handleDelete(scope.row)" v-if="hasPermission('flavor:delete:write')">删除</el-button>
        </template>
      </el-table-column>
    </el-table>

    <el-pagination
      @size-change="handleSizeChange"
      @current-change="handleCurrentChange"
      :current-page="pagination.page"
      :page-sizes="[20, 50, 100]"
      :page-size="pagination.pageSize"
      layout="total, sizes, prev, pager, next"
      :total="pagination.total"
      class="pagination"
    />

    <!-- 创建/编辑对话框 -->
    <el-dialog :title="isEdit ? '编辑规格' : '创建规格'" :visible.sync="dialogVisible" width="500px" :close-on-click-modal="false">
      <el-form ref="form" :model="form" :rules="rules" label-width="100px">
        <el-form-item label="标识" prop="name" v-if="!isEdit">
          <el-input v-model="form.name" placeholder="如 standard-2c4g" />
        </el-form-item>
        <el-form-item label="显示名称" prop="display_name">
          <el-input v-model="form.display_name" placeholder="如 标准型 2C4G" />
        </el-form-item>
        <el-form-item label="CPU 核数" prop="cpu">
          <el-input-number v-model="form.cpu" :min="1" :max="128" />
          <span style="margin-left: 8px">核</span>
        </el-form-item>
        <el-form-item label="内存" prop="memory">
          <el-input-number v-model="form.memory" :min="256" :max="262144" :step="1024" />
          <span style="margin-left: 8px; color: #909399">MB ({{ formatMemory(form.memory) }})</span>
        </el-form-item>
        <el-form-item label="描述">
          <el-input v-model="form.description" type="textarea" :rows="2" placeholder="可选描述" />
        </el-form-item>
        <el-form-item label="排序">
          <el-input-number v-model="form.sort_order" :min="0" :max="9999" />
        </el-form-item>
        <el-form-item label="启用" v-if="isEdit">
          <el-switch v-model="form.enabled" />
        </el-form-item>
      </el-form>
      <span slot="footer">
        <el-button @click="dialogVisible = false">取消</el-button>
        <el-button type="primary" @click="handleSubmit" :loading="submitting">确定</el-button>
      </span>
    </el-dialog>
  </div>
</template>

<script>
import { getFlavors, createFlavor, updateFlavor, deleteFlavor } from '@/api/cloud/flavor'
import { mapGetters } from 'vuex'

export default {
  name: 'FlavorList',
  data() {
    return {
      loading: false,
      flavors: [],
      pagination: { page: 1, pageSize: 20, total: 0 },
      dialogVisible: false,
      isEdit: false,
      submitting: false,
      editId: null,
      form: {
        name: '',
        display_name: '',
        cpu: 2,
        memory: 4096,
        description: '',
        sort_order: 0,
        enabled: true
      },
      rules: {
        name: [{ required: true, message: '请输入标识', trigger: 'blur' }],
        display_name: [{ required: true, message: '请输入显示名称', trigger: 'blur' }],
        cpu: [{ required: true, message: '请输入CPU核数', trigger: 'change' }],
        memory: [{ required: true, message: '请输入内存大小', trigger: 'change' }]
      }
    }
  },
  created() {
    this.fetchData()
  },
  computed: {
    ...mapGetters(['hasPermission'])
  },
  methods: {
    async fetchData() {
      this.loading = true
      try {
        const res = await getFlavors({
          page: this.pagination.page,
          pageSize: this.pagination.pageSize
        })
        this.flavors = res.items || []
        this.pagination.total = res.total || 0
      } catch (err) {
        this.$message.error('获取规格列表失败')
      } finally {
        this.loading = false
      }
    },
    formatMemory(mb) {
      if (!mb) return '-'
      if (mb >= 1024) return (mb / 1024).toFixed(mb % 1024 === 0 ? 0 : 1) + ' GB'
      return mb + ' MB'
    },
    handleCreate() {
      this.isEdit = false
      this.editId = null
      this.form = { name: '', display_name: '', cpu: 2, memory: 4096, description: '', sort_order: 0, enabled: true }
      this.dialogVisible = true
    },
    handleEdit(row) {
      this.isEdit = true
      this.editId = row.id
      this.form = {
        name: row.name,
        display_name: row.display_name,
        cpu: row.cpu,
        memory: row.memory,
        description: row.description,
        sort_order: row.sort_order,
        enabled: row.enabled
      }
      this.dialogVisible = true
    },
    async handleSubmit() {
      try {
        await this.$refs.form.validate()
      } catch { return }

      this.submitting = true
      try {
        if (this.isEdit) {
          await updateFlavor(this.editId, this.form)
          this.$message.success('更新成功')
        } else {
          await createFlavor(this.form)
          this.$message.success('创建成功')
        }
        this.dialogVisible = false
        this.fetchData()
      } catch (err) {
        this.$message.error(err.response?.data?.message || '操作失败')
      } finally {
        this.submitting = false
      }
    },
    async handleDelete(row) {
      if (row.vm_count > 0) {
        this.$message.warning(`该规格已被 ${row.vm_count} 台虚拟机使用，无法删除`)
        return
      }
      try {
        await this.$confirm(`确定删除规格 "${row.display_name}"？`, '删除确认', { type: 'warning' })
      } catch { return }

      try {
        await deleteFlavor(row.id)
        this.$message.success('删除成功')
        this.fetchData()
      } catch (err) {
        this.$message.error(err.response?.data?.message || '删除失败')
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
</style>
