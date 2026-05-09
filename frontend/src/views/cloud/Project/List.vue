<template>
  <div class="project-list">
    <div class="page-header">
      <h2>项目空间</h2>
      <el-button type="primary" @click="handleCreate" v-if="hasPermission('project:create:write')">
        <i class="el-icon-plus"></i> 创建项目
      </el-button>
    </div>

    <el-table :data="projects" v-loading="loading" style="width: 100%">
      <el-table-column prop="id" label="ID" width="80"></el-table-column>
      <el-table-column prop="name" label="项目名称" min-width="150"></el-table-column>
      <el-table-column prop="display_name" label="显示名称" min-width="150"></el-table-column>
      <el-table-column prop="description" label="描述" min-width="200" show-overflow-tooltip></el-table-column>
      <el-table-column label="资源统计" width="200">
        <template slot-scope="scope">
          <span>VM: {{ scope.row.vm_count || 0 }} | Job: {{ scope.row.job_count || 0 }}</span>
        </template>
      </el-table-column>
      <el-table-column prop="created_at" label="创建时间" width="180">
        <template slot-scope="scope">
          {{ formatDate(scope.row.created_at) }}
        </template>
      </el-table-column>
      <el-table-column label="操作" width="200" fixed="right">
        <template slot-scope="scope">
          <el-button type="text" size="small" @click="handleView(scope.row)">查看</el-button>
          <el-button type="text" size="small" @click="handleEdit(scope.row)" v-if="hasPermission('project:update:write')">编辑</el-button>
          <el-button type="text" size="small" @click="handleDelete(scope.row)" v-if="hasPermission('project:delete:write')">删除</el-button>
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
        <el-form-item label="项目名称" prop="name">
          <el-input v-model="form.name" placeholder="请输入项目名称"></el-input>
        </el-form-item>
        <el-form-item label="显示名称" prop="display_name">
          <el-input v-model="form.display_name" placeholder="请输入显示名称"></el-input>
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
import { getProjectList, createProject, updateProject, deleteProject } from '@/api/cloud'
import { mapGetters } from 'vuex'
import dayjs from 'dayjs'

export default {
  name: 'ProjectList',
  data() {
    return {
      projects: [],
      loading: false,
      pagination: {
        page: 1,
        pageSize: 10,
        total: 0
      },
      dialogVisible: false,
      dialogTitle: '创建项目',
      isEdit: false,
      form: {
        id: null,
        name: '',
        display_name: '',
        description: ''
      },
      rules: {
        name: [
          { required: true, message: '请输入项目名称', trigger: 'blur' },
          { min: 2, max: 64, message: '长度在 2 到 64 个字符', trigger: 'blur' }
        ],
        display_name: [
          { required: true, message: '请输入显示名称', trigger: 'blur' },
          { min: 2, max: 128, message: '长度在 2 到 128 个字符', trigger: 'blur' }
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
  },
  methods: {
    async fetchData() {
      this.loading = true
      try {
        const { items, total } = await getProjectList({
          page: this.pagination.page,
          pageSize: this.pagination.pageSize
        })
        this.projects = items
        this.pagination.total = total
      } catch (error) {
        this.$message.error('获取项目列表失败')
      } finally {
        this.loading = false
      }
    },
    handleCreate() {
      this.dialogTitle = '创建项目'
      this.isEdit = false
      this.dialogVisible = true
    },
    handleEdit(row) {
      this.dialogTitle = '编辑项目'
      this.isEdit = true
      this.form = { ...row }
      this.dialogVisible = true
    },
    handleView(row) {
      this.$router.push(`/cloud/projects/${row.id}`)
    },
    async handleDelete(row) {
      try {
        await this.$confirm(`确定要删除项目 "${row.display_name}" 吗？`, '提示', {
          type: 'warning'
        })
        await deleteProject(row.id)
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
          await updateProject(this.form.id, this.form)
          this.$message.success('更新成功')
        } else {
          await createProject(this.form)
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
        display_name: '',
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
    formatDate(date) {
      return dayjs(date).format('YYYY-MM-DD HH:mm:ss')
    }
  }
}
</script>

<style scoped>
.project-list {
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
