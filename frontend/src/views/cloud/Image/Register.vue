<template>
  <div class="image-register">
    <div class="page-header">
      <h2>注册镜像</h2>
    </div>

    <el-card>
      <el-form :model="form" :rules="rules" ref="registerForm" label-width="120px" style="max-width: 700px">
        <el-form-item label="镜像文件" prop="file">
          <el-upload
            ref="upload"
            drag
            :auto-upload="false"
            :limit="1"
            :on-change="handleFileChange"
            :on-remove="handleFileRemove"
            :file-list="fileList"
            accept=".iso,.qcow2,.raw,.img"
          >
            <i class="el-icon-upload"></i>
            <div class="el-upload__text">将文件拖到此处，或<em>点击上传</em></div>
            <div class="el-upload__tip" slot="tip">
              支持 .iso, .qcow2, .raw, .img 格式，文件将上传到服务器的 /var/lib/libvirt/images/ 目录
            </div>
          </el-upload>
        </el-form-item>

        <el-form-item label="显示名称">
          <el-input v-model="form.name" placeholder="留空则使用文件名"></el-input>
        </el-form-item>

        <el-form-item label="镜像类型">
          <el-tag type="success">基础镜像</el-tag>
          <div class="form-tip">
            上传的镜像将自动注册为基础镜像，用于创建虚拟机。<br>
            如需注册ISO镜像，请通过「镜像同步」功能自动扫描。
          </div>
        </el-form-item>

        <el-form-item label="描述">
          <el-input v-model="form.description" type="textarea" :rows="3" placeholder="镜像描述信息（可选）"></el-input>
        </el-form-item>

        <el-form-item label="上传进度" v-if="uploading || uploadProgress > 0">
          <el-progress
            :percentage="uploadProgress"
            :status="uploadStatus"
            :stroke-width="20"
            :text-inside="true"
          ></el-progress>
          <div class="progress-info" v-if="uploading">
            {{ uploadSpeed }} - {{ uploadedSize }} / {{ totalSize }}
          </div>
        </el-form-item>

        <el-form-item>
          <el-button
            type="primary"
            @click="handleUpload"
            :loading="uploading"
            :disabled="!form.file"
          >
            {{ uploading ? '上传中...' : '上传并注册' }}
          </el-button>
          <el-button @click="handleCancel">取消</el-button>
        </el-form-item>
      </el-form>
    </el-card>

    <!-- 提示信息 -->
    <el-card style="margin-top: 20px; max-width: 700px">
      <div slot="header">
        <span>上传说明</span>
      </div>
      <ul class="upload-tips">
        <li>支持的镜像格式: <strong>.iso</strong>, <strong>.qcow2</strong>, <strong>.raw</strong>, <strong>.img</strong></li>
        <li>镜像将上传到服务器的 <code>/var/lib/libvirt/images/</code> 目录</li>
        <li>上传过程中请勿关闭页面</li>
        <li>大文件上传可能需要较长时间，请耐心等待</li>
        <li>如果服务器上已存在同名文件，将自动跳过上传</li>
      </ul>
    </el-card>
  </div>
</template>

<script>
import { uploadImage } from '@/api/cloud/image'

export default {
  name: 'ImageRegister',
  data() {
    return {
      form: {
        file: null,
        name: '',
        category: 'base',
        description: ''
      },
      fileList: [],
      rules: {
        file: [{ required: true, message: '请选择要上传的镜像文件', trigger: 'change' }]
      },
      uploading: false,
      uploadProgress: 0,
      uploadStatus: '',
      uploadSpeed: '',
      uploadedSize: '',
      totalSize: '',
      startTime: null,
      lastLoaded: 0
    }
  },
  methods: {
    handleFileChange(file, fileList) {
      this.form.file = file.raw
      this.fileList = fileList
      // 自动填充名称
      if (!this.form.name && file.name) {
        this.form.name = file.name.replace(/\.[^.]+$/, '')
      }
    },
    handleFileRemove() {
      this.form.file = null
      this.fileList = []
    },
    async handleUpload() {
      if (!this.form.file) {
        this.$message.warning('请选择要上传的镜像文件')
        return
      }

      this.uploading = true
      this.uploadProgress = 0
      this.uploadStatus = ''
      this.startTime = Date.now()
      this.lastLoaded = 0

      try {
        const formData = new FormData()
        formData.append('file', this.form.file)
        // Category is always base for uploaded images
        if (this.form.name) {
          formData.append('name', this.form.name)
        }
        if (this.form.description) {
          formData.append('description', this.form.description)
        }

        const result = await uploadImage(formData, (progressEvent) => {
          this.uploadProgress = Math.round((progressEvent.loaded * 100) / progressEvent.total)

          // 计算速度
          const elapsed = (Date.now() - this.startTime) / 1000
          const speed = progressEvent.loaded / elapsed
          this.uploadSpeed = this.formatSpeed(speed)

          // 显示大小
          this.uploadedSize = this.formatSize(progressEvent.loaded)
          this.totalSize = this.formatSize(progressEvent.total)
        })

        this.uploadStatus = 'success'

        if (result.already_exists || result.message?.includes('已存在')) {
          this.$message.warning('文件已存在，已跳过上传')
        } else {
          this.$message.success('镜像上传并注册成功')
        }

        // 跳转到镜像列表
        setTimeout(() => {
          this.$router.push('/cloud/images')
        }, 1500)
      } catch (error) {
        this.uploadStatus = 'exception'
        this.$message.error(error.message || '上传失败')
      } finally {
        this.uploading = false
      }
    },
    handleCancel() {
      this.$router.push('/cloud/images')
    },
    formatSize(bytes) {
      if (!bytes || bytes === 0) return '0 B'
      const k = 1024
      const sizes = ['B', 'KB', 'MB', 'GB', 'TB']
      const i = Math.floor(Math.log(bytes) / Math.log(k))
      return parseFloat((bytes / Math.pow(k, i)).toFixed(2)) + ' ' + sizes[i]
    },
    formatSpeed(bytesPerSecond) {
      if (!bytesPerSecond || bytesPerSecond === 0) return '0 B/s'
      const k = 1024
      const sizes = ['B/s', 'KB/s', 'MB/s', 'GB/s']
      const i = Math.floor(Math.log(bytesPerSecond) / Math.log(k))
      return parseFloat((bytesPerSecond / Math.pow(k, i)).toFixed(2)) + ' ' + sizes[i]
    }
  }
}
</script>

<style scoped>
.image-register {
  padding: 20px;
}

.page-header {
  margin-bottom: 20px;
}

.page-header h2 {
  margin: 0;
}

.form-tip {
  font-size: 12px;
  color: #909399;
  margin-top: 8px;
  line-height: 1.6;
}

.progress-info {
  margin-top: 8px;
  font-size: 13px;
  color: #606266;
}

.upload-tips {
  padding-left: 20px;
  margin: 0;
  line-height: 2;
  color: #606266;
}

.upload-tips code {
  background-color: #f5f7fa;
  padding: 2px 6px;
  border-radius: 4px;
  color: #409eff;
}

.upload-tips li {
  margin: 4px 0;
}

.el-upload-dragger {
  width: 100%;
}

/deep/ .el-upload {
  width: 100%;
}

/deep/ .el-upload-dragger {
  width: 100%;
}
</style>
