<template>
  <div class="network-create">
    <div class="page-header">
      <el-page-header @back="goBack" content="创建网络"></el-page-header>
    </div>

    <el-card style="max-width: 800px; margin-top: 20px">
      <el-form ref="form" :model="form" :rules="rules" label-width="120px">
        <h3>基本信息</h3>
        <el-form-item label="网络名称" prop="name">
          <el-input v-model="form.name" placeholder="如: subnet-01（最多9个字符）" maxlength="9" show-word-limit></el-input>
          <div v-if="form.name" style="font-size: 12px; margin-top: 4px;" :style="{color: (form.name.replace(/_/g, '-').length + 6) > 15 ? '#F56C6C' : '#909399'}">
            桥接名称: virbr-{{ form.name.replace(/_/g, '-') }}（{{ form.name.replace(/_/g, '-').length + 6 }}/15 字符）{{ (form.name.replace(/_/g, '-').length + 6) > 15 ? ' - 超出限制！' : '' }}
          </div>
        </el-form-item>
        <el-form-item label="所在节点" prop="node_name">
          <el-select v-model="form.node_name" placeholder="选择节点" style="width: 100%">
            <el-option v-for="n in nodes" :key="n.name" :label="n.name + (n.address ? ' (' + n.address + ')' : '')" :value="n.name"></el-option>
          </el-select>
        </el-form-item>
        <el-form-item label="描述">
          <el-input v-model="form.description" type="textarea" :rows="2" placeholder="网络描述（可选）"></el-input>
        </el-form-item>

        <h3 style="margin-top: 20px">网络配置</h3>
        <el-form-item label="子网 (CIDR)" prop="subnet">
          <el-input v-model="form.subnet" placeholder="如: 192.168.100.0/24"></el-input>
        </el-form-item>
        <el-form-item label="网关" prop="gateway">
          <el-input v-model="form.gateway" placeholder="如: 192.168.100.1"></el-input>
        </el-form-item>
        <el-form-item label="DHCP 起始 IP">
          <el-input v-model="form.dhcp_start" placeholder="可选，默认自动从子网推导（如: 192.168.100.100）"></el-input>
        </el-form-item>
        <el-form-item label="DHCP 结束 IP">
          <el-input v-model="form.dhcp_end" placeholder="可选，默认自动从子网推导（如: 192.168.100.200）"></el-input>
        </el-form-item>
        <el-form-item label="自动启动">
          <el-switch v-model="form.auto_start"></el-switch>
        </el-form-item>

        <!-- 配置预览 -->
        <el-divider></el-divider>
        <h3>配置预览</h3>
        <div class="config-preview" v-if="form.name && form.subnet && form.gateway">
          <pre>{{ previewXML }}</pre>
        </div>

        <el-form-item style="margin-top: 20px">
          <el-button type="primary" @click="handleSubmit" :loading="submitting">创建网络</el-button>
          <el-button @click="goBack">取消</el-button>
        </el-form-item>
      </el-form>
    </el-card>
  </div>
</template>

<script>
import { createNetwork } from '@/api/cloud/network'
import { getNodes } from '@/api/cloud/cluster'

export default {
  name: 'NetworkCreate',
  data() {
    return {
      form: {
        name: '',
        node_name: '',
        subnet: '',
        gateway: '',
        dhcp_start: '',
        dhcp_end: '',
        description: '',
        auto_start: true
      },
      nodes: [],
      submitting: false,
      rules: {
        name: [
          { required: true, message: '请输入网络名称', trigger: 'blur' },
          { min: 1, max: 9, message: '名称长度不能超过9个字符（桥接名 virbr- 前名称共15字符限制）', trigger: 'blur' },
          { pattern: /^[a-zA-Z0-9][a-zA-Z0-9_-]*$/, message: '只能包含字母、数字、中划线和下划线，且以字母或数字开头', trigger: 'blur' }
        ],
        node_name: [
          { required: true, message: '请选择节点', trigger: 'change' }
        ],
        subnet: [
          { required: true, message: '请输入子网', trigger: 'blur' }
        ],
        gateway: [
          { required: true, message: '请输入网关', trigger: 'blur' }
        ]
      }
    }
  },
  computed: {
    previewXML() {
      const name = this.form.name || 'network-name'
      const bridge = 'virbr-' + name.replace(/_/g, '-').substring(0, 15)
      const gateway = this.form.gateway || '192.168.x.1'
      const netmask = this.calcNetmask(this.form.subnet)
      const dhcpStart = this.form.dhcp_start || this.autoDHCPStart(this.form.subnet)
      const dhcpEnd = this.form.dhcp_end || this.autoDHCEnd(this.form.subnet)
      return `<network>
  <name>${name}</name>
  <bridge name="${bridge}" stp="on" delay="0"/>
  <ip address="${gateway}" netmask="${netmask}">
    <dhcp>
      <range start="${dhcpStart}" end="${dhcpEnd}"/>
    </dhcp>
  </ip>
</network>`
    }
  },
  mounted() {
    this.fetchNodes()
  },
  methods: {
    async fetchNodes() {
      try {
        const data = await getNodes()
        this.nodes = (data || []).map(n => ({
          name: n.name,
          address: n.address,
          status: n.status || 'ready'
        }))
      } catch (error) {
        this.$message.warning('无法获取节点列表')
        this.nodes = []
      }
    },
    calcNetmask(subnet) {
      if (!subnet) return '255.255.255.0'
      const parts = subnet.split('/')
      if (parts.length !== 2) return '255.255.255.0'
      const prefix = parseInt(parts[1])
      if (isNaN(prefix) || prefix < 0 || prefix > 32) return '255.255.255.0'
      const mask = ~((1 << (32 - prefix)) - 1) >>> 0
      return `${(mask >>> 24) & 255}.${(mask >>> 16) & 255}.${(mask >>> 8) & 255}.${mask & 255}`
    },
    autoDHCPStart(subnet) {
      if (!subnet) return '192.168.x.100'
      const parts = subnet.split('/')
      const ipParts = parts[0].split('.')
      if (ipParts.length < 3) return '192.168.x.100'
      return `${ipParts[0]}.${ipParts[1]}.${ipParts[2]}.100`
    },
    autoDHCEnd(subnet) {
      if (!subnet) return '192.168.x.200'
      const parts = subnet.split('/')
      const ipParts = parts[0].split('.')
      if (ipParts.length < 3) return '192.168.x.200'
      return `${ipParts[0]}.${ipParts[1]}.${ipParts[2]}.200`
    },
    async handleSubmit() {
      try {
        await this.$refs.form.validate()
      } catch {
        return
      }

      this.submitting = true
      try {
        const data = {
          name: this.form.name,
          node_name: this.form.node_name,
          subnet: this.form.subnet,
          gateway: this.form.gateway,
          description: this.form.description,
          auto_start: this.form.auto_start
        }
        if (this.form.dhcp_start) data.dhcp_start = this.form.dhcp_start
        if (this.form.dhcp_end) data.dhcp_end = this.form.dhcp_end

        await createNetwork(data)
        this.$message.success('网络创建成功')
        this.$router.push('/cloud/networks')
      } catch (error) {
        const msg = error.response?.data?.message || error.message || '创建失败'
        this.$message.error(msg)
      } finally {
        this.submitting = false
      }
    },
    goBack() {
      this.$router.push('/cloud/networks')
    }
  }
}
</script>

<style scoped>
.network-create {
  padding: 20px;
}

.page-header {
  margin-bottom: 10px;
}

.config-preview {
  background: #f5f7fa;
  border: 1px solid #e4e7ed;
  border-radius: 4px;
  padding: 12px 16px;
  margin-bottom: 20px;
}

.config-preview pre {
  margin: 0;
  font-size: 13px;
  color: #303133;
  white-space: pre-wrap;
  word-break: break-all;
}
</style>
