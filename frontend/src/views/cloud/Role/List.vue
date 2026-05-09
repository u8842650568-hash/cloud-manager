<template>
  <div class="role-list">
    <div class="page-header">
      <h2>角色管理</h2>
      <el-button type="primary" @click="handleCreate" v-if="hasPermission('role:create:write')">
        <i class="el-icon-plus"></i> 创建角色
      </el-button>
    </div>

    <el-table :data="roles" v-loading="loading" style="width: 100%">
      <el-table-column prop="id" label="ID" width="60"></el-table-column>
      <el-table-column prop="name" label="角色名称" width="180"></el-table-column>
      <el-table-column prop="code" label="角色代码" width="150"></el-table-column>
      <el-table-column prop="description" label="描述" min-width="200" show-overflow-tooltip></el-table-column>
      <el-table-column label="权限数量" width="100">
        <template slot-scope="scope">
          {{ scope.row.permissions ? scope.row.permissions.length : 0 }}
        </template>
      </el-table-column>
      <el-table-column prop="created_at" label="创建时间" width="180">
        <template slot-scope="scope">
          {{ formatDate(scope.row.created_at) }}
        </template>
      </el-table-column>
      <el-table-column label="操作" width="200" fixed="right">
        <template slot-scope="scope">
          <el-button type="text" size="small" @click="handleView(scope.row)">查看权限</el-button>
          <el-button type="text" size="small" @click="handleEdit(scope.row)" v-if="hasPermission('role:update:write')">编辑</el-button>
          <el-button type="text" size="small" @click="handleDelete(scope.row)" v-if="hasPermission('role:delete:write')">删除</el-button>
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
      width="600px"
      @close="resetForm"
    >
      <el-form ref="form" :model="form" :rules="rules" label-width="100px">
        <el-form-item label="角色名称" prop="name">
          <el-input v-model="form.name" placeholder="请输入角色名称"></el-input>
        </el-form-item>
        <el-form-item label="角色代码" prop="code">
          <el-input v-model="form.code" placeholder="请输入角色代码（英文）"></el-input>
        </el-form-item>
        <el-form-item label="描述" prop="description">
          <el-input v-model="form.description" type="textarea" :rows="3" placeholder="请输入描述"></el-input>
        </el-form-item>
        <el-form-item label="权限" prop="permission_codes">
          <el-select v-model="form.permission_codes" multiple placeholder="请选择权限" style="width: 100%">
            <el-option
              v-for="p in allPermissions"
              :key="p.code"
              :label="`${p.code} - ${p.description}`"
              :value="p.code"
            ></el-option>
          </el-select>
        </el-form-item>
      </el-form>
      <div slot="footer">
        <el-button @click="dialogVisible = false">取消</el-button>
        <el-button type="primary" @click="handleSubmit" :loading="submitting">确定</el-button>
      </div>
    </el-dialog>

    <!-- 权限查看对话框 -->
    <el-dialog title="角色权限" :visible.sync="permDialogVisible" width="600px">
      <el-tag v-for="p in currentPermissions" :key="p" style="margin: 5px">{{ p }}</el-tag>
    </el-dialog>
  </div>
</template>

<script>
import { getRoleList, createRole, updateRole, deleteRole, getPermissions } from '@/api/cloud'
import { mapGetters } from 'vuex'
import dayjs from 'dayjs'

export default {
  name: 'RoleList',
  data() {
    return {
      roles: [],
      allPermissions: [],
      currentPermissions: [],
      loading: false,
      pagination: {
        page: 1,
        pageSize: 10,
        total: 0
      },
      dialogVisible: false,
      permDialogVisible: false,
      dialogTitle: '创建角色',
      isEdit: false,
      form: {
        id: null,
        name: '',
        code: '',
        description: '',
        permission_codes: []
      },
      rules: {
        name: [{ required: true, message: '请输入角色名称', trigger: 'blur' }],
        code: [{ required: true, message: '请输入角色代码', trigger: 'blur' }]
      },
      submitting: false
    }
  },
  computed: {
    ...mapGetters(['hasPermission'])
  },
  mounted() {
    this.fetchData()
    this.fetchPermissions()
  },
  methods: {
    async fetchData() {
      this.loading = true
      try {
        const { items, total } = await getRoleList({
          page: this.pagination.page,
          pageSize: this.pagination.pageSize
        })
        this.roles = items
        this.pagination.total = total
      } catch (error) {
        this.$message.error('获取角色列表失败')
      } finally {
        this.loading = false
      }
    },
    async fetchPermissions() {
      try {
        this.allPermissions = await getPermissions()
      } catch (error) {
        console.error('Failed to fetch permissions:', error)
      }
    },
    handleCreate() {
      this.dialogTitle = '创建角色'
      this.isEdit = false
      this.dialogVisible = true
    },
    handleView(row) {
      this.currentPermissions = row.permissions || []
      this.permDialogVisible = true
    },
    handleEdit(row) {
      this.dialogTitle = '编辑角色'
      this.isEdit = true
      this.form = {
        ...row,
        permission_codes: row.permissions || []
      }
      this.dialogVisible = true
    },
    async handleDelete(row) {
      try {
        await this.$confirm(`确定要删除角色 "${row.name}" 吗？`, '提示', {
          type: 'warning'
        })
        await deleteRole(row.id)
        this.$message.success('删除成功')
        this.fetchData()
      } catch (error) {
        if (error !== 'cancel') {
          this.$message.error('删除失败')
        }
      }
    },
    async handleSubmit() {
      try {
        await this.$refs.form.validate()
        this.submitting = true

        if (this.isEdit) {
          await updateRole(this.form.id, this.form)
          this.$message.success('更新成功')
        } else {
          await createRole(this.form)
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
        code: '',
        description: '',
        permission_codes: []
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
    }
  }
}
</script>

<style scoped>
.role-list {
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
</style>
