<template>
  <div class="user-list">
    <div class="page-header">
      <h2>用户管理</h2>
      <el-button type="primary" @click="handleCreate" v-if="hasPermission('user:create:write')">
        <i class="el-icon-plus"></i> 创建用户
      </el-button>
    </div>

    <el-table :data="users" v-loading="loading" style="width: 100%">
      <el-table-column prop="id" label="ID" width="60"></el-table-column>
      <el-table-column prop="username" label="用户名" width="150"></el-table-column>
      <el-table-column prop="nickname" label="昵称" width="150"></el-table-column>
      <el-table-column prop="email" label="邮箱" min-width="200"></el-table-column>
      <el-table-column prop="role_names" label="角色" width="200">
        <template slot-scope="scope">
          <el-tag v-for="(role, idx) in scope.row.role_names" :key="idx" size="small" style="margin-right: 5px">
            {{ role }}
          </el-tag>
        </template>
      </el-table-column>
      <el-table-column prop="created_at" label="创建时间" width="180">
        <template slot-scope="scope">
          {{ formatDate(scope.row.created_at) }}
        </template>
      </el-table-column>
      <el-table-column label="操作" width="250" fixed="right">
        <template slot-scope="scope">
          <el-button type="text" size="small" @click="handleEdit(scope.row)" v-if="hasPermission('user:update:write')">编辑</el-button>
          <el-button type="text" size="small" @click="handleResetPassword(scope.row)" v-if="hasPermission('user:update:write')">重置密码</el-button>
          <el-button type="text" size="small" @click="handleDelete(scope.row)" v-if="hasPermission('user:delete:write')">删除</el-button>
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
        <el-form-item label="用户名" prop="username">
          <el-input v-model="form.username" placeholder="请输入用户名" :disabled="isEdit"></el-input>
        </el-form-item>
        <el-form-item label="昵称" prop="nickname">
          <el-input v-model="form.nickname" placeholder="请输入昵称"></el-input>
        </el-form-item>
        <el-form-item label="邮箱" prop="email">
          <el-input v-model="form.email" placeholder="请输入邮箱"></el-input>
        </el-form-item>
        <el-form-item label="密码" prop="password" v-if="!isEdit">
          <el-input v-model="form.password" type="password" placeholder="请输入密码" show-password></el-input>
        </el-form-item>
        <el-form-item label="角色" prop="role_ids">
          <el-select v-model="form.role_ids" multiple placeholder="请选择角色" style="width: 100%">
            <el-option v-for="r in roles" :key="r.id" :label="r.name" :value="r.id"></el-option>
          </el-select>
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
import { getUserList, createUser, updateUser, deleteUser, resetUserPassword } from '@/api/cloud'
import { getRoleList } from '@/api/cloud'
import { mapGetters } from 'vuex'
import dayjs from 'dayjs'

export default {
  name: 'UserList',
  data() {
    return {
      users: [],
      roles: [],
      loading: false,
      pagination: {
        page: 1,
        pageSize: 10,
        total: 0
      },
      dialogVisible: false,
      dialogTitle: '创建用户',
      isEdit: false,
      form: {
        id: null,
        username: '',
        nickname: '',
        email: '',
        password: '',
        role_ids: []
      },
      rules: {
        username: [
          { required: true, message: '请输入用户名', trigger: 'blur' },
          { min: 3, max: 32, message: '长度在 3 到 32 个字符', trigger: 'blur' }
        ],
        nickname: [{ required: true, message: '请输入昵称', trigger: 'blur' }],
        email: [
          { required: true, message: '请输入邮箱', trigger: 'blur' },
          { type: 'email', message: '请输入正确的邮箱地址', trigger: 'blur' }
        ],
        password: [
          { required: true, message: '请输入密码', trigger: 'blur' },
          { min: 6, message: '密码长度不能少于 6 位', trigger: 'blur' }
        ]
      },
      submitting: false
    }
  },
  computed: {
    ...mapGetters(['hasPermission'])
  },
  mounted() {
    this.fetchData()
    this.fetchRoles()
  },
  methods: {
    async fetchData() {
      this.loading = true
      try {
        const { items, total } = await getUserList({
          page: this.pagination.page,
          pageSize: this.pagination.pageSize
        })
        this.users = items
        this.pagination.total = total
      } catch (error) {
        this.$message.error('获取用户列表失败')
      } finally {
        this.loading = false
      }
    },
    async fetchRoles() {
      try {
        const { items } = await getRoleList({ page: 1, pageSize: 1000 })
        this.roles = items
      } catch (error) {
        console.error('Failed to fetch roles:', error)
      }
    },
    handleCreate() {
      this.dialogTitle = '创建用户'
      this.isEdit = false
      this.dialogVisible = true
    },
    handleEdit(row) {
      this.dialogTitle = '编辑用户'
      this.isEdit = true
      this.form = {
        ...row,
        role_ids: row.role_ids || []
      }
      this.dialogVisible = true
    },
    async handleDelete(row) {
      try {
        await this.$confirm(`确定要删除用户 "${row.username}" 吗？`, '提示', {
          type: 'warning'
        })
        await deleteUser(row.id)
        this.$message.success('删除成功')
        this.fetchData()
      } catch (error) {
        if (error !== 'cancel') {
          this.$message.error('删除失败')
        }
      }
    },
    async handleResetPassword(row) {
      try {
        const { value } = await this.$prompt('请输入新密码', '重置密码', {
          inputType: 'password',
          inputPattern: /^.{6,}$/,
          inputErrorMessage: '密码长度不能少于 6 位'
        })
        await resetUserPassword(row.id, { password: value })
        this.$message.success('密码重置成功')
      } catch (error) {
        if (error !== 'cancel') {
          this.$message.error('密码重置失败')
        }
      }
    },
    async handleSubmit() {
      try {
        await this.$refs.form.validate()
        this.submitting = true

        if (this.isEdit) {
          await updateUser(this.form.id, this.form)
          this.$message.success('更新成功')
        } else {
          await createUser(this.form)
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
        username: '',
        nickname: '',
        email: '',
        password: '',
        role_ids: []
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
.user-list {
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
