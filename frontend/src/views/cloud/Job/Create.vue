<template>
  <div class="job-create">
    <div class="page-header">
      <h2>创建作业</h2>
      <el-button @click="$router.back()">返回</el-button>
    </div>

    <el-card>
      <el-form
        ref="form"
        :model="form"
        :rules="rules"
        label-width="120px"
        v-loading="loading"
      >
        <!-- 基本信息 -->
        <el-divider content-position="left">基本信息</el-divider>

        <el-form-item label="作业名称" prop="name">
          <el-input
            v-model="form.name"
            placeholder="请输入作业名称"
            maxlength="64"
            show-word-limit
          />
        </el-form-item>

        <el-form-item label="所属项目" prop="project_id">
          <el-select v-model="form.project_id" placeholder="请选择项目" style="width: 100%">
            <el-option
              v-for="project in projects"
              :key="project.id"
              :label="project.display_name"
              :value="project.id"
            />
          </el-select>
        </el-form-item>

        <el-form-item label="作业描述" prop="description">
          <el-input
            v-model="form.description"
            type="textarea"
            :rows="2"
            placeholder="请输入作业描述"
            maxlength="512"
          />
        </el-form-item>

        <!-- 作业配置 -->
        <el-divider content-position="left">作业配置</el-divider>

        <el-form-item label="作业类型" prop="type">
          <el-radio-group v-model="form.type">
            <el-radio label="service">
              <span>Service</span>
              <span class="type-desc">长期运行的服务</span>
            </el-radio>
            <el-radio label="batch">
              <span>Batch</span>
              <span class="type-desc">一次性批处理任务</span>
            </el-radio>
            <el-radio label="system">
              <span>System</span>
              <span class="type-desc">系统级服务</span>
            </el-radio>
          </el-radio-group>
        </el-form-item>

        <el-form-item label="优先级" prop="priority">
          <el-slider
            v-model="form.priority"
            :min="1"
            :max="100"
            :marks="priorityMarks"
            show-input
          />
        </el-form-item>

        <el-form-item label="数据中心" prop="datacenters">
          <el-select
            v-model="form.datacenters"
            multiple
            filterable
            allow-create
            default-first-option
            placeholder="请选择或输入数据中心"
            style="width: 100%"
          >
            <el-option
              v-for="dc in availableDatacenters"
              :key="dc"
              :label="dc"
              :value="dc"
            />
          </el-select>
          <div class="form-tip">可从集群节点获取或手动输入数据中心名称</div>
        </el-form-item>

        <el-form-item label="标签" prop="tags">
          <el-select
            v-model="form.tags"
            multiple
            filterable
            allow-create
            default-first-option
            placeholder="请输入标签"
            style="width: 100%"
          />
        </el-form-item>

        <!-- 任务组配置 -->
        <el-divider content-position="left">任务组配置</el-divider>

        <el-alert
          title="任务组配置说明"
          type="info"
          :closable="false"
          show-icon
          style="margin-bottom: 16px"
        >
          <template #default>
            任务组(Task Group)定义了作业的计算资源、网络配置和容器镜像等信息。
            您可以使用表单模式快速配置，或切换到 JSON 模式进行高级配置。
          </template>
        </el-alert>

        <el-tabs v-model="configMode">
          <el-tab-pane label="表单模式" name="form">
            <el-card shadow="never" class="task-group-card">
              <div slot="header" class="card-header">
                <span>任务组: {{ taskGroupForm.name }}</span>
              </div>

              <el-form-item label="任务组名称">
                <el-input v-model="taskGroupForm.name" placeholder="例如: web" />
              </el-form-item>

              <el-form-item label="实例数量">
                <el-input-number v-model="taskGroupForm.count" :min="1" :max="100" />
              </el-form-item>

              <el-form-item label="CPU (MHz)">
                <el-input-number v-model="taskGroupForm.cpu" :min="100" :step="100" />
              </el-form-item>

              <el-form-item label="内存 (MB)">
                <el-input-number v-model="taskGroupForm.memory" :min="64" :step="64" />
              </el-form-item>

              <el-divider content-position="left">任务配置</el-divider>

              <el-form-item label="任务名称">
                <el-input v-model="taskGroupForm.taskName" placeholder="例如: main" />
              </el-form-item>

              <el-form-item label="驱动类型">
                <el-select v-model="taskGroupForm.driver" style="width: 100%">
                  <el-option label="Docker" value="docker" />
                  <el-option label="Exec" value="exec" />
                  <el-option label="Java" value="java" />
                  <el-option label="QEMU" value="qemu" />
                </el-select>
              </el-form-item>

              <el-form-item label="镜像/命令" v-if="taskGroupForm.driver === 'docker'">
                <el-input v-model="taskGroupForm.image" placeholder="例如: nginx:latest 或 10.200.88.3:5000/app:v1" />
              </el-form-item>

              <el-form-item label="命令" v-if="taskGroupForm.driver === 'exec'">
                <el-input v-model="taskGroupForm.command" placeholder="例如: /bin/app" />
              </el-form-item>

              <el-form-item label="环境变量">
                <el-input
                  v-model="taskGroupForm.envText"
                  type="textarea"
                  :rows="3"
                  placeholder="每行一个环境变量，格式: KEY=value"
                />
              </el-form-item>

              <el-form-item label="端口配置">
                <el-input
                  v-model="taskGroupForm.portsText"
                  type="textarea"
                  :rows="2"
                  placeholder="每行一个端口，格式: 端口名称:端口号/协议，例如:&#10;http:8080/tcp&#10;udp:53/udp"
                />
              </el-form-item>
            </el-card>
          </el-tab-pane>

          <el-tab-pane label="JSON 模式" name="json">
            <el-form-item label="任务组配置" prop="task_groups">
              <el-input
                v-model="taskGroupsJson"
                type="textarea"
                :rows="15"
                placeholder="请输入 Nomad 任务组 JSON 配置"
                class="json-editor"
              />
              <div class="form-tip">
                <el-button type="text" size="small" @click="loadTemplate">加载示例模板</el-button>
                <el-button type="text" size="small" @click="formatJson">格式化 JSON</el-button>
              </div>
            </el-form-item>
          </el-tab-pane>
        </el-tabs>

        <!-- 操作按钮 -->
        <el-form-item style="margin-top: 20px">
          <el-button type="primary" @click="handleSubmit" :loading="submitting">
            创建作业
          </el-button>
          <el-button @click="handleReset">重置</el-button>
          <el-button @click="$router.back()">取消</el-button>
        </el-form-item>
      </el-form>
    </el-card>
  </div>
</template>

<script>
import { createJob } from '@/api/cloud/job'
import { getProjectList } from '@/api/cloud/project'
import { getClusterOverview } from '@/api/cloud/cluster'
import { mapGetters } from 'vuex'

export default {
  name: 'JobCreate',
  data() {
    return {
      loading: false,
      submitting: false,
      projects: [],
      availableDatacenters: ['wskj1'], // 默认数据中心

      form: {
        name: '',
        project_id: null,
        description: '',
        type: 'service',
        priority: 50,
        datacenters: ['wskj1'],
        tags: []
      },

      taskGroupForm: {
        name: 'default',
        count: 1,
        cpu: 500,
        memory: 512,
        taskName: 'main',
        driver: 'docker',
        image: '',
        command: '',
        envText: '',
        portsText: ''
      },

      configMode: 'form',
      taskGroupsJson: '',

      rules: {
        name: [
          { required: true, message: '请输入作业名称', trigger: 'blur' },
          { min: 2, max: 64, message: '长度在 2 到 64 个字符', trigger: 'blur' },
          { pattern: /^[a-z0-9-]+$/, message: '只能包含小写字母、数字和连字符', trigger: 'blur' }
        ],
        project_id: [
          { required: true, message: '请选择项目', trigger: 'change' }
        ],
        type: [
          { required: true, message: '请选择作业类型', trigger: 'change' }
        ],
        priority: [
          { type: 'number', min: 1, max: 100, message: '优先级在 1 到 100 之间', trigger: 'change' }
        ],
        datacenters: [
          { type: 'array', required: true, message: '请选择至少一个数据中心', trigger: 'change' }
        ]
      },

      priorityMarks: {
        1: '低',
        50: '默认',
        100: '高'
      }
    }
  },

  computed: {
    ...mapGetters(['hasPermission'])
  },

  watch: {
    configMode(val) {
      if (val === 'json') {
        this.taskGroupsJson = this.generateTaskGroupsJson()
      }
    },
    taskGroupForm: {
      handler() {
        if (this.configMode === 'form') {
          this.taskGroupsJson = this.generateTaskGroupsJson()
        }
      },
      deep: true
    }
  },

  mounted() {
    this.fetchProjects()
    this.fetchClusterInfo()
    if (!this.hasPermission('job:create:write')) {
      this.$message.warning('您没有创建作业的权限')
      this.$router.back()
    }
  },

  methods: {
    async fetchProjects() {
      try {
        const { items } = await getProjectList({ page: 1, pageSize: 1000 })
        this.projects = items || []
        // 默认选择第一个项目
        if (this.projects.length > 0 && !this.form.project_id) {
          this.form.project_id = this.projects[0].id
        }
      } catch (error) {
        console.error('Failed to fetch projects:', error)
        this.$message.error('获取项目列表失败')
      }
    },

    async fetchClusterInfo() {
      try {
        const overview = await getClusterOverview()
        if (overview.datacenters) {
          this.availableDatacenters = overview.datacenters
        }
      } catch (error) {
        console.error('Failed to fetch cluster info:', error)
      }
    },

    generateTaskGroupsJson() {
      const tg = this.taskGroupForm

      // 解析环境变量
      const env = {}
      if (tg.envText) {
        tg.envText.split('\n').forEach(line => {
          const idx = line.indexOf('=')
          if (idx > 0) {
            const key = line.substring(0, idx).trim()
            const value = line.substring(idx + 1).trim()
            if (key) env[key] = value
          }
        })
      }

      // 解析端口配置
      const ports = []
      if (tg.portsText) {
        tg.portsText.split('\n').forEach(line => {
          const parts = line.trim().split(':')
          if (parts.length === 2) {
            const name = parts[0].trim()
            const portInfo = parts[1].split('/')
            const port = parseInt(portInfo[0])
            const protocol = portInfo[1] || 'tcp'
            if (name && !isNaN(port)) {
              ports.push({ name, value: port, protocol })
            }
          }
        })
      }

      // 构建 Nomad 任务组配置
      const taskGroup = {
        Name: tg.name,
        Count: tg.count,
        Tasks: [{
          Name: tg.taskName,
          Driver: tg.driver,
          Config: tg.driver === 'docker'
            ? { image: tg.image }
            : tg.driver === 'exec'
              ? { command: tg.command }
              : {},
          Resources: {
            CPU: tg.cpu,
            MemoryMB: tg.memory
          },
          Env: env
        }]
      }

      // 添加网络配置
      if (ports.length > 0) {
        taskGroup.Networks = [{
          DynamicPorts: ports.map(p => ({
            Label: p.name,
            To: p.value
          }))
        }]
      }

      return JSON.stringify([taskGroup], null, 2)
    },

    loadTemplate() {
      const template = [
        {
          Name: "web",
          Count: 1,
          Networks: [
            {
              DynamicPorts: [
                { Label: "http", To: 8080 }
              ]
            }
          ],
          Tasks: [
            {
              Name: "nginx",
              Driver: "docker",
              Config: {
                image: "nginx:latest",
                ports: ["http"]
              },
              Resources: {
                CPU: 500,
                MemoryMB: 256
              },
              Env: {
                "ENV": "production"
              }
            }
          ]
        }
      ]
      this.taskGroupsJson = JSON.stringify(template, null, 2)
    },

    formatJson() {
      try {
        const parsed = JSON.parse(this.taskGroupsJson)
        this.taskGroupsJson = JSON.stringify(parsed, null, 2)
        this.$message.success('JSON 格式化成功')
      } catch (error) {
        this.$message.error('JSON 格式错误: ' + error.message)
      }
    },

    handleReset() {
      this.$refs.form.resetFields()
      this.form = {
        name: '',
        project_id: this.projects.length > 0 ? this.projects[0].id : null,
        description: '',
        type: 'service',
        priority: 50,
        datacenters: ['wskj1'],
        tags: []
      }
      this.taskGroupForm = {
        name: 'default',
        count: 1,
        cpu: 500,
        memory: 512,
        taskName: 'main',
        driver: 'docker',
        image: '',
        command: '',
        envText: '',
        portsText: ''
      }
      this.taskGroupsJson = ''
    },

    async handleSubmit() {
      try {
        await this.$refs.form.validate()
      } catch (error) {
        return
      }

      // 获取任务组配置
      let taskGroups
      if (this.configMode === 'form') {
        taskGroups = this.generateTaskGroupsJson()
      } else {
        taskGroups = this.taskGroupsJson
      }

      // 验证 JSON 格式
      try {
        JSON.parse(taskGroups)
      } catch (error) {
        this.$message.error('任务组配置 JSON 格式错误')
        return
      }

      this.submitting = true
      try {
        const data = {
          name: this.form.name,
          project_id: this.form.project_id,
          type: this.form.type,
          priority: this.form.priority,
          datacenters: this.form.datacenters,
          task_groups: JSON.parse(taskGroups)
        }

        await createJob(data)
        this.$message.success('作业创建成功')

        // 跳转到作业列表
        this.$router.push('/cloud/jobs')
      } catch (error) {
        const message = error.response?.data?.message || error.message || '创建失败'
        this.$message.error('创建作业失败: ' + message)
      } finally {
        this.submitting = false
      }
    }
  }
}
</script>

<style scoped>
.job-create {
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

.type-desc {
  color: #909399;
  font-size: 12px;
  margin-left: 8px;
}

.form-tip {
  color: #909399;
  font-size: 12px;
  margin-top: 4px;
}

.task-group-card {
  margin-bottom: 16px;
}

.card-header {
  display: flex;
  justify-content: space-between;
  align-items: center;
}

.json-editor {
  font-family: 'Monaco', 'Menlo', 'Ubuntu Mono', monospace;
}

.json-editor ::v-deep textarea {
  font-family: 'Monaco', 'Menlo', 'Ubuntu Mono', monospace;
  font-size: 13px;
}

::v-deep .el-radio-group {
  display: flex;
  flex-direction: column;
  gap: 12px;
}

::v-deep .el-radio {
  display: flex;
  align-items: center;
  height: auto;
  line-height: 1.5;
}

::v-deep .el-divider__text {
  font-weight: 500;
  color: #303133;
}
</style>
