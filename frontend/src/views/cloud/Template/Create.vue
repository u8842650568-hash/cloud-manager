<template>
  <div class="template-create">
    <div class="page-header">
      <h2>创建模板</h2>
    </div>

    <el-card>
      <el-form :model="form" :rules="rules" ref="createForm" label-width="120px" style="max-width: 800px">
        <el-steps :active="currentStep" align="left">
          <el-step title="基本信息" icon="el-icon-document">
            <el-form-item label="模板名称" prop="name">
              <el-input v-model="form.name" placeholder="用于创建VM的模板名称，如: prefix: 'tpl-'"></el-input>
            </el-form-item>
            <el-form-item label="显示名称" prop="displayName">
              <el-input v-model="form.displayName" placeholder="在界面上显示的名称"></el-input>
            </el-form-item>
            <el-form-item label="描述" prop="description">
              <el-input v-model="form.description" type="textarea" :rows="3" placeholder="模板描述（可选）"></el-input>
            </el-form-item>
            <el-form-item label="分类" prop="category">
              <el-input v-model="form.category" placeholder="如: linux, windows"></el-input>
            </el-form-item>
          </el-step>

          <el-step title="硬件配置" icon="el-icon-setting">
            <el-form-item label="CPU (核)" prop="cpu">
              <el-input-number v-model="form.cpu" :min="1" :max="128"></el-input-number>
            </el-form-item>
            <el-form-item label="内存 (MB)" prop="memory">
              <el-input-number v-model="form.memory" :min="512" :max="262144"></el-input-number>
            </el-form-item>
            <el-form-item label="磁盘大小 (GB)" prop="diskSize">
              <el-input-number v-model="form.diskSize" :min="10" :max="1000"></el-input-number>
            </el-form-item>
            <el-form-item label="基础镜像" prop="diskPath">
              <el-select v-model="form.diskPath" placeholder="请选择基础镜像" style="width: 100%" @change="handleImageChange">
                <el-option
                  v-for="image in images"
                  :key="image.id"
                  :label="image.name + ' (' + formatSize(image.virtual_size_gb) + ' GB / ' + formatSize(image.actual_size_gb) + ' GB)'"
                  :value="image.path"
                </el-option>
              </el-select>
              <div class="form-tip" v-if="images.length === 0">
                <i class="el-icon-warning"></i> 暂无可用镜像，请先通过「镜像管理」页面上传基础镜像
              </div>
            </el-form-item>
            <el-form-item label="镜像格式" prop="imageFormat">
              <el-radio-group v-model="form.imageFormat">
                <el-radio label="qcow2">qcow2</el-radio>
                <el-radio label="raw">raw</el-radio>
              </el-radio-group>
            </el-form-item>
            <el-form-item label="UEFI 启动">
              <el-checkbox v-model="form.uefiEnabled">UEFI 启动（ARM64 虚拟机需要 UEFI 固件)</el-checkbox>
            </el-form-item>
          </el-step>

          <el-step title="网络配置" icon="el-icon-connection">
            <el-form-item label="网络模式" prop="networkMode">
              <el-radio-group v-model="form.networkMode">
                <el-radio label="bridge">桥接</el-radio>
                <el-radio label="nat">NAT</el-radio>
              </el-radio-group>
            </el-form-item>
            <el-form-item label="网桥" v-if="form.networkMode === 'bridge'" prop="bridge">
              <el-select v-model="form.bridge" placeholder="选择网桥">
                <el-option
                  v-for="bridge in bridgeOptions"
                  :key="bridge"
                  :label="bridge"
                </el-option>
              </el-select>
            </el-form-item>
          </el-step>

        <el-form-item>
          <el-button type="primary" @click="handleCreate" :loading="creating" :disabled="!formValid || images.length === 0">
            {{ creating ? '创建中...' : '创建模板' }}
          </el-button>
          <el-button @click="handleCancel">取消</el-button>
        </el-form-item>
      </el-form>
    </el-card>
  </div>
</template>

<script>
import { getImages } from '@/api/cloud/image'
import { createTemplate } from '@/api/cloud/template'
import { mapGetters } from 'vuex'

export default {
  name: 'TemplateCreate',
  data() {
    return {
      images: [],
      bridgeOptions: ['virbr0', 'virbr1', 'virbr2', 'virbr3'],
      form: {
        name: '',
        displayName: '',
        description: '',
        category: 'linux',
        cpu: 2,
        memory: 2048,
        diskSize: 20,
        diskPath: '',
        imageFormat: 'qcow2',
        uefiEnabled: true,
        networkMode: 'bridge',
        bridge: 'virbr0'
      },
      currentStep: 0,
      creating: false,
      rules: {
        name: [
          { required: true, message: '请输入模板名称', trigger: 'blur' },
          { min: 2, max: 64, message: '长度在 2 到 64 个字符', trigger: 'blur' }
        ],
        displayName: [
          { required: true, message: '请输入显示名称', trigger: 'blur' },
          { min: 1, max: 128, message: '长度在 1 到 128 个字符', trigger: 'blur' }
        ],
        cpu: [
          { type: 'number', min: 1, message: 'CPU 核心数必须大于 0', trigger: 'blur' }
        ],
        memory: [
          { type: 'number', min: 512, message: '内存大小必须大于等于 512 MB', trigger: 'blur' }
        ],
        diskSize: [
          { type: 'number', min: 10, message: '磁盘大小必须大于等于 10 GB', trigger: 'blur' }
        ],
        diskPath: [
          { required: true, message: '请选择基础镜像', trigger: 'change' }
        ]
      }
    }
  },
  computed: {
    ...mapGetters(['hasPermission']),
    formValid() {
      return this.form.name &&
             this.form.displayName &&
             this.form.diskPath &&
             this.images.length > 0
    }
  },
  mounted() {
    this.loadImages()
  },
  methods: {
    async loadImages() {
      try {
        const res = await getImages({ page: 1, pageSize: 100 })
        this.images = res.items || []
      } catch (error) {
        this.$message.error('加载基础镜像列表失败')
      }
    },
    handleImageChange(image) {
      this.form.diskPath = image.path
      // 自动设置磁盘大小为镜像的虚拟大小
      if (image.virtual_size_gb > this.form.diskSize) {
        this.form.diskSize = Math.ceil(image.virtual_size_gb)
      }
    },
    async handleCreate() {
      if (!this.formValid) {
        this.$message.warning('请填写完整信息')
        return
      }

      this.creating = true
      try {
        const data = {
          name: this.form.name,
          display_name: this.form.displayName,
          description: this.form.description,
          category: this.form.category,
          cpu: this.form.cpu,
          memory: this.form.memory,
          disk_size: this.form.diskSize,
          disk_path: this.form.diskPath,
          image_format: this.form.imageFormat,
          uefi_enabled: this.form.uefiEnabled,
          network_mode: this.form.networkMode,
          bridge: this.form.bridge
        }
        await createTemplate(data)
        this.$message.success('创建模板成功')
        this.$router.push('/cloud/templates')
      } catch (error) {
        this.$message.error(error.message || '创建失败')
      } finally {
        this.creating = false
      }
    },
    handleCancel() {
      this.$router.push('/cloud/templates')
    }
  }
}
</script>

<style scoped>
.template-create {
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

.el-steps {
  margin-bottom: 20px;
}

.el-step /deep/ .el-step__title {
  font-size: 13px;
  color: #409eff;
}

.form-tip {
  font-size: 12px;
  color: #909399;
  margin-top: 8px;
}

.form-tip i {
  margin-right: 4px;
}
</style>
