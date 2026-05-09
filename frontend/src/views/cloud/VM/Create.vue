<template>
  <div class="vm-create">
    <div class="page-header">
      <h2>创建虚拟机</h2>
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

        <el-form-item label="虚拟机名称" prop="name">
          <el-input
            v-model="form.name"
            placeholder="请输入虚拟机名称"
            maxlength="64"
            show-word-limit
          />
        </el-form-item>

        <el-form-item label="所属项目" prop="project_id">
          <el-select v-model="form.project_id" placeholder="请选择项目" style="width: 100%" filterable clearable>
            <el-option
              v-for="project in projects"
              :key="project.id"
              :label="project.display_name"
              :value="project.id"
            />
          </el-select>
        </el-form-item>

        <el-form-item label="主机名" prop="hostname">
          <el-input
            v-model="form.hostname"
            placeholder="留空则自动生成（如需自定义，仅限小写字母、数字和连字符）"
            maxlength="64"
            show-word-limit
          />
          <div class="form-tip">虚拟机内部的主机名（hostname），留空时自动使用系统生成的名称</div>
        </el-form-item>

        <el-form-item label="首选节点" prop="node_name">
          <el-select v-model="form.node_name" placeholder="请选择节点" style="width: 100%" @change="handleNodeChange">
            <el-option
              v-for="node in nodes"
              :key="node.name"
              :label="node.label || node.name"
              :value="node.name"
            >
              <span>{{ node.label || node.name }}</span>
              <span style="float: right; color: #8492a6; font-size: 12px">
                {{ node.status === 'ready' ? '在线' : '离线' }}
                <span v-if="node.ip"> · {{ node.ip }}</span>
              </span>
            </el-option>
          </el-select>
        </el-form-item>

        <!-- 镜像来源 -->
        <el-divider content-position="left">镜像来源</el-divider>

        <!-- 基础镜像选择 -->
        <el-form-item label="选择镜像" prop="image_id">
          <el-select
            v-model="form.image_id"
            placeholder="请选择基础镜像"
            style="width: 100%"
          >
            <el-option
              v-for="image in baseImages"
              :key="image.id"
              :label="image.name"
              :value="image.id"
            >
              <span>{{ image.name }}</span>
              <span style="color: #909399; font-size: 12px; margin-left: 10px">
                {{ image.format }} | {{ image.virtual_size_gb.toFixed(1) }}GB
              </span>
            </el-option>
          </el-select>
          <div class="form-tip">
            将基于此镜像创建增量磁盘，虚拟机将继承镜像中的系统和数据
          </div>
          <el-alert v-if="baseImages.length === 0" type="warning" :closable="false" style="margin-top: 8px">
            暂无可用基础镜像，请先在镜像管理中上传镜像
          </el-alert>
        </el-form-item>

        <!-- 规格配置 -->
        <el-divider content-position="left">规格配置</el-divider>

        <el-form-item label="规格" prop="flavor_id">
          <el-select v-model="form.flavor_id" placeholder="请选择规格" style="width: 100%" @change="handleFlavorChange">
            <el-option
              v-for="f in flavors"
              :key="f.id"
              :label="f.display_name"
              :value="f.id"
            >
              <span>{{ f.display_name }}</span>
              <span style="float: right; color: #909399; font-size: 12px">
                {{ f.cpu }}核 / {{ formatMemory(f.memory) }}
              </span>
            </el-option>
          </el-select>
          <div class="form-tip" v-if="selectedFlavor">
            CPU {{ selectedFlavor.cpu }} 核 / 内存 {{ formatMemory(selectedFlavor.memory) }}
          </div>
        </el-form-item>

        <el-form-item label="CPU核心数" prop="cpu" v-if="!form.flavor_id">
          <el-input-number v-model="form.cpu" :min="1" :max="128" />
          <span class="unit">核</span>
        </el-form-item>

        <el-form-item label="内存大小" prop="memory" v-if="!form.flavor_id">
          <el-select v-model="memoryUnit" style="width: 100px; margin-right: 10px">
            <el-option label="MB" value="MB" />
            <el-option label="GB" value="GB" />
          </el-select>
          <el-input-number
            v-model="form.memory"
            :min="memoryUnit === 'GB' ? 1 : 512"
            :max="memoryUnit === 'GB' ? 256 : 262144"
            :step="memoryUnit === 'GB' ? 1 : 512"
          />
          <span class="unit">{{ memoryUnit }}</span>
        </el-form-item>

        <!-- 存储配置 -->
        <el-divider content-position="left">存储配置</el-divider>

        <el-form-item label="存储类型" prop="storage_type">
          <el-radio-group v-model="form.storage_type">
            <el-radio label="local">
              本地存储
              <span class="form-tip" style="margin-left: 4px">(qcow2, 高性能)</span>
            </el-radio>
            <el-radio label="ceph-rbd">
              Ceph RBD
              <span class="form-tip" style="margin-left: 4px">(分布式, 可迁移)</span>
            </el-radio>
          </el-radio-group>
        </el-form-item>

        <el-form-item label="系统盘" prop="disk_size">
          <el-input-number v-model="form.disk_size" :min="10" :max="1000" :step="10" />
          <span class="unit">GB</span>
          <div class="form-tip">
            系统盘空间将按需分配（精简配置），建议不小于基础镜像大小
          </div>
        </el-form-item>

        <el-form-item label="数据盘">
          <div v-if="form.data_disks.length === 0" style="color: #909399; font-size: 13px; margin-bottom: 8px">暂无数据盘</div>
          <div v-for="(disk, index) in form.data_disks" :key="index" style="margin-bottom: 12px; padding: 10px; border: 1px solid #EBEEF5; border-radius: 4px">
            <el-row :gutter="10" type="flex" align="middle">
              <el-col :span="5">
                <el-input-number v-model="disk.size_gb" :min="10" :max="4000" :step="10" controls-position="right" size="small" />
                <span class="unit">GB</span>
              </el-col>
              <el-col :span="7">
                <el-switch v-model="disk.auto_mount" active-text="自动挂载" inactive-text="手动挂载" size="small" style="margin-right: 10px" />
                <el-input v-if="disk.auto_mount" v-model="disk.mount_path" :placeholder="'/mnt/data' + (index+1)" size="mini" style="width: 180px" />
              </el-col>
              <el-col :span="3" style="text-align: right">
                <el-button type="danger" icon="el-icon-delete" circle size="mini" @click="removeDataDisk(index)"></el-button>
              </el-col>
            </el-row>
          </div>
          <el-button v-if="form.data_disks.length < 3" type="primary" plain size="small" icon="el-icon-plus" @click="addDataDisk">
            添加数据盘 ({{ form.data_disks.length }}/3)
          </el-button>
        </el-form-item>

        <!-- 网络配置 -->
        <el-divider content-position="left">网络配置</el-divider>

        <el-form-item label="网络" prop="bridge">
          <el-select v-model="form.bridge" placeholder="请先选择节点" :disabled="!form.node_name" style="width: 100%">
            <el-option
              v-for="net in nodeNetworks"
              :key="net.id"
              :label="net.name + (net.bridge_name !== net.name ? ' (' + net.bridge_name + ')' : '')"
              :value="net.bridge_name"
            >
              <span>{{ net.name }}</span>
              <span style="color: #909399; font-size: 12px; margin-left: 8px">
                {{ net.bridge_name }} · {{ net.subnet }}
              </span>
            </el-option>
          </el-select>
          <div class="form-tip" v-if="!form.node_name">请先选择节点以加载可用网络</div>
        </el-form-item>

        <!-- 账户配置 -->
        <el-divider content-position="left">账户配置</el-divider>

        <el-form-item label="Root密码" prop="root_password">
          <el-input
            v-model="form.root_password"
            type="password"
            placeholder="请输入Root密码（6-64字符）"
            show-password
            maxlength="64"
            show-word-limit
          />
          <div class="form-tip">Root用户的登录密码，虚拟机首次启动时通过 cloud-init 自动配置</div>
        </el-form-item>

        <el-form-item label="创建普通用户">
          <el-switch v-model="createUser" @change="handleCreateUserChange" />
          <div class="form-tip">勾选后可创建一个具有 sudo 权限的普通用户</div>
        </el-form-item>

        <template v-if="createUser">
          <el-form-item label="用户名" prop="user_name">
            <el-input
              v-model="form.user_name"
              placeholder="请输入普通用户名"
              maxlength="32"
            />
          </el-form-item>

          <el-form-item label="用户密码" prop="user_password">
            <el-input
              v-model="form.user_password"
              type="password"
              placeholder="请输入普通用户密码（6-64字符）"
              show-password
              maxlength="64"
              show-word-limit
            />
          </el-form-item>
        </template>

        <!-- 配置预览 -->
        <el-divider content-position="left">配置预览</el-divider>

        <el-descriptions :column="2" border size="small">
          <el-descriptions-item label="虚拟机名称">{{ form.name || '-' }}</el-descriptions-item>
          <el-descriptions-item label="所属项目">{{ getProjectName(form.project_id) }}</el-descriptions-item>
          <el-descriptions-item label="主机名">{{ form.hostname || '自动生成' }}</el-descriptions-item>
          <el-descriptions-item label="首选节点">{{ form.node_name || 'Nomad 自动选择' }}</el-descriptions-item>
          <el-descriptions-item label="基础镜像">{{ getImageName(form.image_id) }}</el-descriptions-item>
          <el-descriptions-item label="CPU">{{ form.cpu }} 核</el-descriptions-item>
          <el-descriptions-item label="内存">{{ formatMemory(form.memory) }}</el-descriptions-item>
          <el-descriptions-item label="系统盘">{{ form.disk_size }} GB ({{ form.storage_type === 'ceph-rbd' ? 'Ceph RBD' : '本地存储' }})</el-descriptions-item>
          <el-descriptions-item label="网络">{{ form.bridge || '-' }}</el-descriptions-item>
          <el-descriptions-item label="Root密码">{{ form.root_password ? '●●●●●●' : '-' }}</el-descriptions-item>
          <el-descriptions-item label="普通用户" v-if="createUser">{{ form.user_name }}</el-descriptions-item>
        </el-descriptions>

        <!-- 操作按钮 -->
        <el-form-item style="margin-top: 20px">
          <el-button type="primary" @click="handleSubmit" :loading="submitting">
            创建虚拟机
          </el-button>
          <el-button @click="handleReset">重置</el-button>
          <el-button @click="$router.back()">取消</el-button>
        </el-form-item>
      </el-form>
    </el-card>
  </div>
</template>

<script>
import { createVM, getBaseImages } from '@/api/cloud/vm'
import { getProjectList } from '@/api/cloud/project'
import { getNodeList } from '@/api/cloud/cluster'
import { getNetworkList } from '@/api/cloud/network'
import { getEnabledFlavors } from '@/api/cloud/flavor'
import { mapGetters } from 'vuex'

export default {
  name: 'VMCreate',
  data() {
    return {
      loading: false,
      submitting: false,
      projects: [],
      baseImages: [],
      createUser: false,
      nodes: [],
      networks: [],
      flavors: [],

      form: {
        name: '',
        flavor_id: null,
        project_id: null,
        hostname: '',
        node_name: '',
        image_id: null,
        cpu: 2,
        memory: 2048,
        disk_size: 50,
        storage_type: 'local',
        data_disks: [],
        network_mode: 'nat',
        bridge: '',
        root_password: '',
        user_name: '',
        user_password: ''
      },

      memoryUnit: 'MB'
    }
  },

  computed: {
    ...mapGetters(['hasPermission']),
    nodeNetworks() {
      if (!this.form.node_name) return []
      const suffix = (this.form.node_name.match(/(\d+)$/) || [])[1] || ''
      return this.networks.filter(n => {
        if (n.status !== 'active') return false
        if (n.node_name === this.form.node_name) return true
        if (suffix) {
          const nSuffix = (n.node_name.match(/(\d+)$/) || [])[1] || ''
          return nSuffix === suffix
        }
        return false
      })
    },
    rules() {
      const memoryMin = this.memoryUnit === 'GB' ? 1 : 512
      const memoryMessage = this.memoryUnit === 'GB' ? '内存至少 1 GB' : '内存至少 512 MB'
      return {
        name: [
          { required: true, message: '请输入虚拟机名称', trigger: 'blur' },
          { min: 2, max: 64, message: '长度在 2 到 64 个字符', trigger: 'blur' }
        ],
        project_id: [
          { required: true, message: '请选择项目', trigger: 'change' }
        ],
        node_name: [
          { required: true, message: '请选择节点', trigger: 'change' }
        ],
        bridge: [
          { required: true, message: '请选择网桥', trigger: 'change' }
        ],
        cpu: [
          { type: 'number', min: 1, max: 128, message: 'CPU核心数在 1 到 128 之间', trigger: 'change' }
        ],
        memory: [
          { type: 'number', min: memoryMin, message: memoryMessage, trigger: 'change' }
        ],
        disk_size: [
          { type: 'number', min: 10, max: 1000, message: '磁盘大小在 10 到 1000 GB 之间', trigger: 'change' }
        ],
        root_password: [
          { required: true, message: '请输入Root密码', trigger: 'blur' },
          { min: 6, max: 64, message: '密码长度在 6 到 64 个字符', trigger: 'blur' }
        ],
        user_name: [
          { required: true, message: '请输入用户名', trigger: 'blur' },
          { min: 2, max: 32, message: '用户名长度在 2 到 32 个字符', trigger: 'blur' }
        ],
        user_password: [
          { required: true, message: '请输入用户密码', trigger: 'blur' },
          { min: 6, max: 64, message: '密码长度在 6 到 64 个字符', trigger: 'blur' }
        ]
      }
    }
  },

  watch: {
    memoryUnit(newVal) {
      if (newVal === 'GB') {
        this.form.memory = Math.round(this.form.memory / 1024)
      } else {
        this.form.memory = this.form.memory * 1024
      }
    }
  },

  mounted() {
    this.fetchProjects()
    this.fetchBaseImages()
    this.fetchNodes()
    this.fetchNetworks()
    this.fetchFlavors()
    if (!this.hasPermission('vm:create:write')) {
      this.$message.warning('您没有创建虚拟机的权限')
      this.$router.back()
    }
  },

  methods: {
    async fetchProjects() {
      try {
        const { items } = await getProjectList({ page: 1, pageSize: 1000 })
        this.projects = items || []
        if (this.projects.length > 0 && !this.form.project_id) {
          this.form.project_id = this.projects[0].id
        }
      } catch (error) {
        console.error('Failed to fetch projects:', error)
        this.$message.error('获取项目列表失败')
      }
    },

    async fetchBaseImages() {
      try {
        const res = await getBaseImages()
        // API returns { code: 200, data: [...] }
        this.baseImages = res.data || res || []
      } catch (error) {
        console.error('Failed to fetch base images:', error)
      }
    },


    handleNodeChange(nodeName) {
      // Reset bridge when node changes
      this.form.bridge = ''
      // Auto-select if only one network on this node
      const nets = this.nodeNetworks
      if (nets.length === 1) {
        this.form.bridge = nets[0].bridge_name
      }
    },

    handleCreateUserChange(val) {
      if (!val) {
        this.form.user_name = ''
        this.form.user_password = ''
      }
    },

    getProjectName(projectId) {
      const project = this.projects.find(p => p.id === projectId)
      return project ? project.display_name : '-'
    },

    formatMemory(mb) {
      if (mb >= 1024) {
        return `${(mb / 1024).toFixed(1)} GB`
      }
      return `${mb} MB`
    },

    getImageName(imageId) {
      const img = this.baseImages.find(i => i.id === imageId)
      return img ? img.name : '-'
    },

    handleReset() {
      this.$refs.form.resetFields()
      this.createUser = false
      this.form = {
        name: '',
        project_id: this.projects.length > 0 ? this.projects[0].id : null,
        hostname: '',
        node_name: '',
        image_id: null,
        cpu: 2,
        memory: 2048,
        disk_size: 50,
        storage_type: 'local',
        network_mode: 'nat',
        bridge: '',
        root_password: '',
        user_name: '',
        user_password: ''
      }
      this.memoryUnit = 'MB'
    },

    async fetchNodes() {
      try {
        const res = await getNodeList()
        this.nodes = (res.data || res || []).map(n => ({
          name: n.name || n.node_name,
          label: (n.name || n.node_name) + (n.address ? ' (' + n.address + ')' : ''),
          ip: n.address || '',
          status: n.status || 'ready'
        }))
      } catch (error) {
        console.error('Failed to fetch nodes:', error)
        this.$message.warning('无法获取节点列表')
        this.nodes = []
      }
    },

    async fetchNetworks() {
      try {
        const { items } = await getNetworkList({ page: 1, pageSize: 1000 })
        this.networks = items || []
      } catch (error) {
        console.error('Failed to fetch networks:', error)
      }
    },

    async fetchFlavors() {
      try {
        const res = await getEnabledFlavors()
        this.flavors = res || []
      } catch (error) {
        console.error('Failed to fetch flavors:', error)
      }
    },
    handleFlavorChange(flavorId) {
      const flavor = this.flavors.find(f => f.id === flavorId)
      if (flavor) {
        this.form.cpu = flavor.cpu
        this.form.memory = flavor.memory
        this.memoryUnit = 'MB'
      }
    },
    addDataDisk() {
      this.form.data_disks.push({ size_gb: 50, auto_mount: true, mount_path: '' })
    },
    removeDataDisk(index) {
      this.form.data_disks.splice(index, 1)
    },

    async handleSubmit() {
      try {
        await this.$refs.form.validate()
      } catch (error) {
        return
      }

      // Validate source selection
      if (!this.form.image_id) {
        this.$message.warning('请选择基础镜像')
        return
      }

      // Validate account configuration
      if (this.createUser) {
        if (!this.form.user_name) {
          this.$message.warning('请输入普通用户名')
          return
        }
        if (!this.form.user_password) {
          this.$message.warning('请设置普通用户密码')
          return
        }
        if (this.form.user_password.length < 6) {
          this.$message.warning('用户密码至少6个字符')
          return
        }
      }

      this.submitting = true
      try {
        // 转换内存单位为 MB
        let memoryInMB = this.form.memory
        if (this.memoryUnit === 'GB') {
          memoryInMB = this.form.memory * 1024
        }

        const data = {
          name: this.form.name,
          project_id: this.form.project_id,
          hostname: this.form.hostname || '',
          node_name: this.form.node_name || '',
          flavor_id: this.form.flavor_id || undefined,
          cpu: this.form.cpu,
          memory: memoryInMB,
          disk_size: this.form.disk_size,
          storage_type: this.form.storage_type || 'local',
          network_mode: 'nat',
          bridge: this.form.bridge || '',
          root_password: this.form.root_password,
          user_name: this.createUser ? this.form.user_name : '',
          user_password: this.createUser ? this.form.user_password : '',
          data_disks: this.form.data_disks.length > 0 ? this.form.data_disks : undefined
        }

        // Set image source
        data.image_id = this.form.image_id

        await createVM(data)
        this.$message.success('虚拟机创建请求已提交，Nomad 正在调度...')
        this.$router.push('/cloud/vms')
      } catch (error) {
        const message = error.response?.data?.message || error.message || '创建失败'
        this.$message.error('创建虚拟机失败: ' + message)
      } finally {
        this.submitting = false
      }
    }
  }
}
</script>

<style scoped>
.vm-create {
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

.unit {
  margin-left: 10px;
  color: #909399;
}

.form-tip {
  color: #909399;
  font-size: 12px;
  margin-top: 4px;
}

.mode-desc {
  color: #909399;
  font-size: 12px;
  margin-left: 8px;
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

::v-deep .el-descriptions {
  margin-bottom: 20px;
}
</style>
