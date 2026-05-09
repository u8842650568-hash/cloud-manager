<template>
  <div class="template-list">
    <div class="page-header">
      <h2>虚拟机模板</h2>
      <el-button type="primary" @click="handleCreate" v-if="hasPermission('template:create:write')">
        <i class="el-icon-plus"></i> 创建模板
      </el-button>
    </div>

    <el-table :data="templates" v-loading="loading" style="width: 100%">
      <el-table-column prop="id" label="ID" width="60"></el-table-column>
      <el-table-column prop="name" label="模板名称" min-width="150"></el-table-column>
      <el-table-column label="配置" width="180">
        <template slot-scope="scope">
          {{ scope.row.cpu }}核 / {{ Math.round(scope.row.memory / 1024) }}GB / {{ scope.row.disk_size }}GB
        </template>
      </el-table-column>
      <el-table-column prop="category" label="操作系统" width="120"></el-table-column>
      <el-table-column prop="disk_path" label="镜像" min-width="250" show-overflow-tooltip></el-table-column>
      <el-table-column prop="description" label="描述" min-width="200" show-overflow-tooltip></el-table-column>
      <el-table-column label="操作" width="180" fixed="right">
        <template slot-scope="scope">
          <el-button type="text" size="small" @click="handleEdit(scope.row)" v-if="hasPermission('template:update:write')">编辑</el-button>
          <el-button type="text" size="small" @click="handleDelete(scope.row)" v-if="hasPermission('template:delete:write')">删除</el-button>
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
  </div>
</template>

<script>
import { getTemplateList, deleteTemplate } from '@/api/cloud'
import { mapGetters } from 'vuex'

export default {
  name: 'TemplateList',
  data() {
    return {
      templates: [],
      loading: false,
      pagination: {
        page: 1,
        pageSize: 10,
        total: 0
      }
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
        const { items, total } = await getTemplateList({
          page: this.pagination.page,
          pageSize: this.pagination.pageSize
        })
        this.templates = items
        this.pagination.total = total
      } catch (error) {
        this.$message.error('获取模板列表失败')
      } finally {
        this.loading = false
      }
    },
    handleCreate() {
      this.$router.push('/cloud/templates/create')
    },
    handleEdit(row) {
      this.$message.info('编辑模板功能开发中')
    },
    async handleDelete(row) {
      try {
        await this.$confirm(`确定要删除模板 "${row.name}" 吗？`, '提示', {
          type: 'warning'
        })
        await deleteTemplate(row.id)
        this.$message.success('删除成功')
        this.fetchData()
      } catch (error) {
        if (error !== 'cancel') {
          this.$message.error('删除失败')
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
    }
  }
}
</script>

<style scoped>
.template-list {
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
