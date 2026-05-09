<template>
  <div class="vm-console">
    <!-- Header -->
    <div class="console-header">
      <div class="header-left">
        <el-button @click="goBack" icon="el-icon-arrow-left" circle></el-button>
        <div class="vm-info" v-if="vmInfo">
          <h3>{{ vmInfo.name }}</h3>
          <el-tag :type="getStatusType(vmInfo.status)" size="small">
            {{ getStatusText(vmInfo.status) }}
          </el-tag>
        </div>
      </div>
      <div class="header-actions">
        <el-button-group v-if="!vncNotConfigured">
          <el-button size="small" @click="connect" :loading="connecting" :disabled="!canConnect">
            <i class="el-icon-connection"></i> 连接
          </el-button>
          <el-button size="small" @click="disconnect" :disabled="!connected">
            <i class="el-icon-switch-button"></i> 断开
          </el-button>
        </el-button-group>
        <el-button-group style="margin-left: 10px" v-if="!vncNotConfigured">
          <el-button size="small" @click="sendCtrlAltDelete" :disabled="!connected">
            Ctrl+Alt+Delete
          </el-button>
          <el-button size="small" @click="toggleFullscreen" :disabled="!connected">
            <i class="el-icon-full-screen"></i>
          </el-button>
        </el-button-group>
        <el-button size="small" @click="refreshConsole" icon="el-icon-refresh" style="margin-left: 10px">
          刷新
        </el-button>
      </div>
    </div>

    <!-- VNC 未配置提示 -->
    <el-alert
      v-if="vncNotConfigured"
      title="VNC 图形设备未配置"
      type="warning"
      show-icon
      :closable="false"
      style="margin: 10px 20px"
    >
      <template #default>
        <p>此虚拟机未启用 VNC 图形设备，无法使用控制台功能。</p>
        <el-button type="primary" size="small" @click="handleEnableVNC" :loading="enablingVNC" style="margin-top: 10px">
          启用 VNC
        </el-button>
      </template>
    </el-alert>

    <!-- Connection Status -->
    <el-alert
      v-else-if="connectionError"
      :title="connectionError"
      type="error"
      show-icon
      closable
      @close="connectionError = ''"
      style="margin: 10px 20px"
    />

    <el-alert
      v-else-if="connecting"
      title="正在连接到虚拟机控制台..."
      type="info"
      show-icon
      :closable="false"
      style="margin: 10px 20px"
    />

    <!-- Console Screen -->
    <div class="console-container" ref="consoleContainer">
      <div v-if="!connected && !connecting && !vncNotConfigured" class="console-placeholder">
        <div class="placeholder-content">
          <i class="el-icon-monitor"></i>
          <p>点击「连接」按钮启动 VNC 控制台</p>
          <p class="hint" v-if="consoleInfo">
            VNC 地址: {{ consoleInfo.host }}:{{ consoleInfo.port }}
          </p>
        </div>
      </div>

      <div v-else-if="connecting" class="console-placeholder">
        <div class="placeholder-content">
          <i class="el-icon-loading"></i>
          <p>正在建立连接...</p>
        </div>
      </div>

      <!-- noVNC 渲染容器 -->
      <div
        ref="vncContainer"
        v-if="connected"
        class="vnc-container"
        tabindex="0"
        @click="setupVNCCanvas"
      ></div>
    </div>

    <!-- Console Info Panel -->
    <div class="console-info" v-if="consoleInfo && !vncNotConfigured">
      <el-descriptions :column="3" border size="small">
        <el-descriptions-item label="VNC 主机">{{ consoleInfo.host }}</el-descriptions-item>
        <el-descriptions-item label="VNC 端口">{{ consoleInfo.port }}</el-descriptions-item>
        <el-descriptions-item label="连接状态">
          <el-tag :type="connected ? 'success' : 'info'" size="small">
            {{ connected ? '已连接' : '未连接' }}
          </el-tag>
        </el-descriptions-item>
      </el-descriptions>
    </div>
  </div>
</template>

<script>
import { getVM, getVMConsole, enableVMVNC } from '@/api/cloud/vm'
import RFB from '@novnc/novnc/lib/rfb'

export default {
  name: 'VMConsole',
  data() {
    return {
      vmId: null,
      vmInfo: null,
      consoleInfo: null,
      connecting: false,
      connected: false,
      connectionError: '',
      vncNotConfigured: false,
      enablingVNC: false,
      rfb: null
    }
  },
  computed: {
    canConnect() {
      return this.consoleInfo && !this.connecting && !this.connected
    }
  },
  mounted() {
    this.vmId = this.$route.params.id
    this.fetchVMInfo()
    this.fetchConsoleInfo()
  },
  beforeDestroy() {
    this.disconnect()
  },
  methods: {
    async fetchVMInfo() {
      try {
        const vm = await getVM(this.vmId)
        this.vmInfo = vm

        // 如果虚拟机不在运行状态，显示提示
        if (vm.status !== 'running') {
          this.connectionError = '虚拟机未运行，请先启动虚拟机'
        }
      } catch (error) {
        this.$message.error('获取虚拟机信息失败')
        console.error(error)
      }
    },

    async fetchConsoleInfo() {
      try {
        const info = await getVMConsole(this.vmId)
        this.consoleInfo = info
        this.vncNotConfigured = false
      } catch (error) {
        const msg = error.response?.data?.message || error.message || '获取控制台信息失败'
        // 检查是否是 VNC 未配置错误
        if (msg.includes('VNC') || msg.includes('图形设备') || error.response?.status === 400) {
          this.vncNotConfigured = true
          this.connectionError = ''
        } else {
          this.connectionError = msg
        }
        console.error(error)
      }
    },

    async handleEnableVNC() {
      try {
        await this.$confirm('启用 VNC 需要修改虚拟机配置。如果虚拟机正在运行，将会重启。确定继续吗？', '启用 VNC', {
          type: 'warning'
        })
      } catch {
        return
      }

      this.enablingVNC = true
      try {
        await enableVMVNC(this.vmId)
        this.$message.success('VNC 已启用')
        this.vncNotConfigured = false
        // 重新获取控制台信息
        await this.fetchConsoleInfo()
        // 刷新虚拟机信息
        await this.fetchVMInfo()
      } catch (error) {
        const msg = error.response?.data?.message || error.message || '启用 VNC 失败'
        this.$message.error(msg)
      } finally {
        this.enablingVNC = false
      }
    },

    async connect() {
      if (!this.consoleInfo) {
        await this.fetchConsoleInfo()
      }

      if (!this.consoleInfo) {
        this.connectionError = '无法获取 VNC 连接信息'
        return
      }

      this.connecting = true
      this.connectionError = ''

      try {
        await this.connectVNC()
      } catch (error) {
        this.connectionError = `连接失败: ${error.message}`
        this.connecting = false
      }
    },

    async connectVNC() {
      return new Promise((resolve, reject) => {
        try {
          // 获取 token
          const token = localStorage.getItem('token') || sessionStorage.getItem('token')
          if (!token) {
            reject(new Error('未登录或 token 已过期'))
            return
          }

          // 构建 WebSocket URL
          const protocol = window.location.protocol === 'https:' ? 'wss:' : 'ws:'
          const host = window.location.host
          const wsUrl = `${protocol}//${host}/api/v1/vms/${this.vmId}/vnc?token=${encodeURIComponent(token)}`

          console.log('Connecting to VNC:', wsUrl.replace(token, '***'))

          // 先设置 connected 为 true，让 vncContainer 渲染出来
          this.connected = true

          // 等待 DOM 更新后再创建 RFB
          this.$nextTick(() => {
            try {
              // 创建 noVNC RFB 连接
              const vncContainer = this.$refs.vncContainer

              this.rfb = new RFB(vncContainer, wsUrl, {
                credentials: {}
              })

              // 配置 RFB
              this.rfb.scaleViewport = true
              this.rfb.resizeSession = false
              this.rfb.clipViewport = false
              this.rfb.showDotCursor = true

              // 连接事件
              this.rfb.addEventListener('connect', () => {
                console.log('VNC connected')
                this.connecting = false
                this.$message.success('VNC 控制台已连接')

                // 设置 canvas tabindex 并聚焦
                this.$nextTick(() => {
                  this.setupVNCCanvas()
                })
                resolve()
              })

              this.rfb.addEventListener('disconnect', (e) => {
                console.log('VNC disconnected', e.detail)
                this.connected = false
                this.connecting = false
                if (e.detail.clean) {
                  this.$message.info('VNC 连接已断开')
                } else {
                  this.connectionError = 'VNC 连接异常断开'
                }
              })

              this.rfb.addEventListener('credentialsrequired', () => {
                console.log('VNC credentials required')
                this.connectionError = 'VNC 服务器需要认证'
                this.connecting = false
                this.connected = false
                reject(new Error('VNC 服务器需要认证'))
              })

              this.rfb.addEventListener('securityfailure', (e) => {
                console.error('VNC security failure', e.detail)
                this.connectionError = `VNC 安全验证失败: ${e.detail.reason}`
                this.connecting = false
                this.connected = false
                reject(new Error(`VNC 安全验证失败: ${e.detail.reason}`))
              })

            } catch (error) {
              console.error('VNC RFB creation error:', error)
              this.connecting = false
              this.connected = false
              reject(error)
            }
          })

        } catch (error) {
          console.error('VNC connection error:', error)
          this.connecting = false
          reject(error)
        }
      })
    },

    disconnect() {
      if (this.rfb) {
        this.rfb.disconnect()
        this.rfb = null
      }
      this.connected = false
      this.connecting = false
    },

    sendCtrlAltDelete() {
      if (this.rfb && this.connected) {
        this.rfb.sendCtrlAltDel()
        this.$message.success('已发送 Ctrl+Alt+Delete')
      }
    },

    toggleFullscreen() {
      const container = this.$refs.consoleContainer
      if (!document.fullscreenElement) {
        container.requestFullscreen().catch(err => {
          this.$message.error('无法进入全屏模式')
        })
      } else {
        document.exitFullscreen()
      }
    },

    refreshConsole() {
      this.disconnect()
      this.fetchVMInfo()
      this.fetchConsoleInfo()
    },

    goBack() {
      this.$router.back()
    },

    focusVNC() {
      // noVNC 的键盘输入需要聚焦到内部的 canvas 元素
      const vncContainer = this.$refs.vncContainer
      if (vncContainer) {
        // 查找 noVNC 创建的 canvas 元素
        const canvas = vncContainer.querySelector('canvas')
        if (canvas) {
          // canvas 默认不能聚焦，需要设置 tabindex
          if (!canvas.hasAttribute('tabindex')) {
            canvas.setAttribute('tabindex', '0')
          }
          canvas.focus()
          console.log('VNC canvas focused with tabindex')
        } else {
          // 如果 canvas 还没创建，聚焦容器
          vncContainer.focus()
          console.log('VNC container focused')
        }
      }
    },

    setupVNCCanvas() {
      const vncContainer = this.$refs.vncContainer
      if (!vncContainer) return

      // 查找 canvas 并设置 tabindex
      const canvas = vncContainer.querySelector('canvas')
      if (canvas) {
        // 设置 tabindex 使 canvas 可以接收键盘焦点
        canvas.setAttribute('tabindex', '0')
        canvas.style.outline = 'none'

        // 调用 RFB.focus() 来激活键盘捕获
        if (this.rfb) {
          this.rfb.focus()
        }

        // 给 canvas 聚焦
        canvas.focus()
      } else {
        // canvas 可能还没创建，稍后重试
        setTimeout(() => this.setupVNCCanvas(), 100)
      }
    },

    getStatusType(status) {
      const types = {
        running: 'success',
        stopped: 'info',
        pending_delete: 'danger',
        created: 'warning'
      }
      return types[status] || 'info'
    },

    getStatusText(status) {
      const texts = {
        running: '运行中',
        stopped: '已停止',
        pending_delete: '待删除',
        created: '已创建'
      }
      return texts[status] || status
    }
  }
}
</script>

<style scoped>
.vm-console {
  height: 100%;
  display: flex;
  flex-direction: column;
  background-color: #1a1a2e;
  color: #eee;
}

.console-header {
  display: flex;
  justify-content: space-between;
  align-items: center;
  padding: 10px 20px;
  background-color: #16213e;
  border-bottom: 1px solid #0f3460;
}

.header-left {
  display: flex;
  align-items: center;
  gap: 12px;
}

.vm-info {
  display: flex;
  align-items: center;
  gap: 10px;
}

.vm-info h3 {
  margin: 0;
  color: #eee;
}

.header-actions {
  display: flex;
  align-items: center;
}

.console-container {
  flex: 1;
  position: relative;
  overflow: hidden;
  min-height: 400px;
  background-color: #0f0f23;
}

.console-placeholder {
  position: absolute;
  top: 0;
  left: 0;
  right: 0;
  bottom: 0;
  display: flex;
  justify-content: center;
  align-items: center;
  background-color: #0f0f23;
}

.placeholder-content {
  text-align: center;
  color: #666;
}

.placeholder-content i {
  font-size: 80px;
  margin-bottom: 20px;
  color: #333;
}

.placeholder-content p {
  margin: 10px 0;
  font-size: 16px;
}

.placeholder-content .hint {
  font-size: 12px;
  color: #555;
}

.vnc-container {
  width: 100%;
  height: 100%;
  background-color: #000;
}

/* noVNC 样式覆盖 */
.vnc-container >>> canvas {
  width: 100% !important;
  height: 100% !important;
  object-fit: contain;
}

.console-info {
  padding: 10px 20px;
  background-color: #16213e;
  border-top: 1px solid #0f3460;
}

/* 覆盖 Element UI 样式 */
.console-info ::v-deep .el-descriptions {
  --el-fill-color-blank: transparent;
}

.console-info ::v-deep .el-descriptions__label {
  color: #aaa;
}

.console-info ::v-deep .el-descriptions__content {
  color: #eee;
}

.console-info ::v-deep .el-descriptions__cell {
  border-color: #0f3460;
}
</style>
