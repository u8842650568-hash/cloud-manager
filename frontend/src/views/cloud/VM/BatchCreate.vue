<template>
  <div class="vm-batch-create">
    <div class="page-header">
      <h2>批量创建虚拟机</h2>
      <el-button @click="$router.back()">返回</el-button>
    </div>

    <!-- 导出模板（可选） -->
    <el-card style="margin-bottom: 16px">
      <div slot="header"><i class="el-icon-download" /> 下载模板</div>
      <p style="color: #909399; margin-bottom: 12px">
        导出 Excel 模板，包含<b>填写模板</b>和<b>参考数据</b>（项目、镜像、规格、网络、节点可选值）两个 Sheet，最多填写 10 台虚拟机。
      </p>
      <el-button type="primary" plain icon="el-icon-download" :loading="exporting" @click="exportTemplate">
        导出模板
      </el-button>
    </el-card>

    <!-- 上传并验证 -->
    <el-card style="margin-bottom: 16px">
      <div slot="header"><i class="el-icon-upload2" /> 上传并验证</div>
      <el-upload
        action=""
        :auto-upload="false"
        :limit="1"
        accept=".xlsx,.xls"
        :on-change="onFileChange"
        :on-remove="onFileRemove"
        :file-list="fileList"
      >
        <el-button slot="trigger" icon="el-icon-upload2">选择文件</el-button>
        <span slot="tip" style="margin-left: 12px; color: #909399">仅支持 .xlsx 格式</span>
      </el-upload>

      <div style="margin-top: 12px">
        <el-button type="primary" :disabled="!parsedItems.length" :loading="validating" @click="doValidate">
          验证数据
        </el-button>
      </div>

      <!-- 验证结果 -->
      <div v-if="validateErrors.length" style="margin-top: 12px">
        <el-alert type="error" :title="'验证未通过 (' + validateErrors.length + ' 项错误)'" show-icon :closable="false">
          <div v-for="(e, i) in validateErrors" :key="i" style="line-height: 1.8">
            #{{ e.index }} {{ e.name }}:
            <el-tag v-for="(err, j) in e.errors" :key="j" size="small" type="danger" style="margin: 2px">
              {{ err }}
            </el-tag>
          </div>
        </el-alert>
      </div>

      <el-alert v-if="validated && !validateErrors.length" type="success" title="验证通过，可以开始创建" show-icon :closable="false" style="margin-top: 12px" />

      <!-- 预览表格 -->
      <el-table v-if="parsedItems.length" :data="parsedItems" border style="margin-top: 12px" max-height="360" size="small">
        <el-table-column prop="name" label="虚拟机名称" width="150" />
        <el-table-column prop="project_name" label="所属项目" width="120" />
        <el-table-column prop="image_name" label="镜像" min-width="150" show-overflow-tooltip />
        <el-table-column prop="flavor_name" label="规格" width="120" />
        <el-table-column prop="storage_type" label="存储类型" width="90" />
        <el-table-column prop="disk_size_gb" label="系统盘(GB)" width="90" />
        <el-table-column prop="bridge" label="网络" width="100" />
        <el-table-column prop="node_name" label="首选节点" width="100" />
      </el-table>
    </el-card>

    <!-- 批量创建 -->
    <el-card>
      <div slot="header"><i class="el-icon-s-promotion" /> 批量创建</div>
      <p v-if="!results.length" style="color: #909399; margin-bottom: 12px">
        验证通过后可点击创建，失败的虚拟机将被跳过不影响其他。
      </p>
      <el-button
        type="danger"
        :disabled="!validated || validateErrors.length || creating"
        :loading="creating"
        @click="doCreate"
      >
        {{ creating ? '创建中...' : '确认批量创建 (' + parsedItems.length + ' 台)' }}
      </el-button>

      <!-- 创建结果 -->
      <el-table v-if="results.length" :data="results" border style="margin-top: 12px" size="small">
        <el-table-column prop="name" label="虚拟机名称" width="180" />
        <el-table-column label="状态" width="100">
          <template slot-scope="{ row }">
            <el-tag :type="row.success ? 'success' : 'danger'" size="small">
              {{ row.success ? '成功' : '失败' }}
            </el-tag>
          </template>
        </el-table-column>
        <el-table-column prop="message" label="详情" />
      </el-table>

      <div v-if="results.length" style="margin-top: 12px">
        <el-tag type="success">成功: {{ resultSummary.success }}</el-tag>
        <el-tag type="danger" style="margin-left: 8px">失败: {{ resultSummary.failed }}</el-tag>
      </div>
    </el-card>

    <!-- 任务进度弹窗 -->
    <el-dialog title="批量创建进度" :visible.sync="showProgress" width="600px" :close-on-click-modal="false" :show-close="!polling">
      <el-progress :percentage="progressPercent" :status="progressStatus" :format="progressFormat" style="margin-bottom: 16px" />
      <el-table :data="progressItems" border size="small" max-height="400">
        <el-table-column prop="name" label="虚拟机名称" width="160" />
        <el-table-column label="创建状态" width="120">
          <template slot-scope="{ row }">
            <el-tag :type="statusTagType(row.createStatus)" size="small">{{ row.createStatus }}</el-tag>
          </template>
        </el-table-column>
        <el-table-column label="运行状态" width="100">
          <template slot-scope="{ row }">
            <i v-if="row.vmStatus === 'loading'" class="el-icon-loading" />
            <el-tag v-else-if="row.vmStatus" :type="row.vmStatus === 'running' ? 'success' : row.vmStatus === 'stopped' ? 'info' : 'warning'" size="small">
              {{ row.vmStatus }}
            </el-tag>
            <span v-else style="color:#909399">-</span>
          </template>
        </el-table-column>
        <el-table-column prop="message" label="详情" />
      </el-table>
      <span slot="footer">
        <el-button v-if="!polling" type="primary" @click="showProgress = false">关闭</el-button>
      </span>
    </el-dialog>
  </div>
</template>

<script>
import * as XLSX from 'xlsx'
import { batchValidateVMs, batchCreateVMs, getVMs } from '@/api/cloud/vm'
import { getProjects } from '@/api/cloud/project'
import { getImages } from '@/api/cloud/image'
import { getFlavors } from '@/api/cloud/flavor'
import { getNetworkList } from '@/api/cloud/network'
import { getNodes } from '@/api/cloud/cluster'

const COLUMNS = [
  { header: '序号', key: 'index', width: 6 },
  { header: '虚拟机名称', key: 'name', width: 20 },
  { header: '所属项目', key: 'project_name', width: 20 },
  { header: '主机名', key: 'hostname', width: 20 },
  { header: '首选节点', key: 'node_name', width: 16 },
  { header: '镜像', key: 'image_name', width: 24 },
  { header: '规格', key: 'flavor_name', width: 20 },
  { header: '存储类型', key: 'storage_type', width: 12 },
  { header: '系统盘（GB）', key: 'disk_size_gb', width: 12 },
  { header: '数据盘1(GB)', key: 'data_disk1_gb', width: 12 },
  { header: '数据盘2(GB)', key: 'data_disk2_gb', width: 12 },
  { header: '数据盘3(GB)', key: 'data_disk3_gb', width: 12 },
  { header: '网络', key: 'bridge', width: 18 },
  { header: 'Root密码', key: 'root_password', width: 20 },
  { header: '是否创建普通用户', key: 'create_user', width: 16 },
  { header: '用户名', key: 'user_name', width: 16 },
  { header: '用户密码', key: 'user_password', width: 20 }
]

// 给 xlsx Sheet 设置首行冻结 + 浅红背景色（通过 patch xlsx zip 内的 XML）
function patchSheetFreezeAndStyle(wb, sheetName) {
  const sheet = wb.Sheets[sheetName]
  if (!sheet || !sheet['!ref']) return

  const range = XLSX.utils.decode_range(sheet['!ref'])
  const colCount = range.e.c - range.s.c + 1

  // 首行冻结
  sheet['!freeze'] = { xSplit: 0, ySplit: 1 }

  // 设置列宽
  if (sheetName === '填写模板') {
    sheet['!cols'] = COLUMNS.map(c => ({ wch: c.width }))
  }

  // 首行浅红背景
  for (let c = range.s.c; c <= range.e.c; c++) {
    const addr = XLSX.utils.encode_cell({ r: 0, c })
    if (!sheet[addr]) continue
    sheet[addr].s = {
      fill: { patternType: 'solid', fgColor: { rgb: 'FFC7CE' } },
      font: { bold: true },
      alignment: { horizontal: 'center' }
    }
  }
}

// 后处理：把 bookType 设为 xlsx 并启用 cellStyles 让样式生效
function downloadWithStyles(wb, filename) {
  const wbout = XLSX.write(wb, { bookType: 'xlsx', bookSST: false, type: 'array', cellStyles: true })
  const blob = new Blob([wbout], { type: 'application/vnd.openxmlformats-officedocument.spreadsheetml.sheet' })
  const link = document.createElement('a')
  link.href = URL.createObjectURL(blob)
  link.download = filename
  link.click()
  URL.revokeObjectURL(link.href)
}

export default {
  name: 'VMBatchCreate',
  data() {
    return {
      exporting: false,
      validating: false,
      creating: false,
      validated: false,
      fileList: [],
      parsedItems: [],
      validateErrors: [],
      results: [],
      resultSummary: { success: 0, failed: 0 },
      refData: { projects: [], images: [], flavors: [], networks: [], nodes: [] },
      showProgress: false,
      progressItems: [],
      polling: false,
      pollTimer: null
    }
  },
  methods: {
    async loadRefData() {
      try {
        const [projects, images, flavors, networks, nodes] = await Promise.all([
          getProjects({ page: 1, pageSize: 100 }).then(r => r?.items || []),
          getImages({ page: 1, pageSize: 100 }).then(r => r?.items || []),
          getFlavors({ page: 1, pageSize: 100 }).then(r => r?.items || []),
          getNetworkList({ page: 1, pageSize: 100 }).then(r => (r?.items || []).filter(n => n.bridge_name)),
          getNodes({ page: 1, pageSize: 100 }).then(r => r || [])
        ])
        this.refData = { projects, images, flavors, networks, nodes }
      } catch (e) {
        console.error('Failed to load ref data:', e)
      }
    },

    async exportTemplate() {
      this.exporting = true
      try {
        await this.loadRefData()

        const wb = XLSX.utils.book_new()

        // Sheet 1: 填写模板
        const headers = COLUMNS.map(c => c.header)
        const example = COLUMNS.map(c => {
          switch (c.key) {
            case 'index': return 1
            case 'name': return 'vm-example-01'
            case 'storage_type': return 'local'
            case 'disk_size_gb': return 50
            default: return ''
          }
        })
        XLSX.utils.book_append_sheet(wb, XLSX.utils.aoa_to_sheet([headers, example]), '填写模板')
        patchSheetFreezeAndStyle(wb, '填写模板')

        // Sheet 2: 参考数据
        const nodes = this.refData.nodes || []
        const networksByNode = {}
        for (const n of nodes) networksByNode[n.name] = []
        for (const net of this.refData.networks) {
          if (net.bridge_name && net.node_name && networksByNode[net.node_name]) {
            networksByNode[net.node_name].push(net.bridge_name)
          }
        }

        const refHeaders = ['所属项目', '首选节点', '镜像', '规格', '存储类型']
        for (const n of nodes) refHeaders.push(n.name + ' 网络')
        refHeaders.push('是否创建普通用户')

        const maxNetLen = Math.max(...nodes.map(n => (networksByNode[n.name] || []).length), 0)
        const maxLen = Math.max(
          this.refData.projects.length, nodes.length,
          this.refData.images.length, this.refData.flavors.length,
          maxNetLen, 2
        )
        const refRows = [refHeaders]
        for (let i = 0; i < maxLen; i++) {
          const row = [
            this.refData.projects[i]?.display_name || '',
            nodes[i]?.name || '',
            this.refData.images[i]?.name || '',
            this.refData.flavors[i]?.display_name || '',
            ['local', 'ceph-rbd'][i] || ''
          ]
          for (const n of nodes) row.push((networksByNode[n.name] || [])[i] || '')
          row.push(['是', '否'][i] || '')
          refRows.push(row)
        }

        const refWs = XLSX.utils.aoa_to_sheet(refRows)
        refWs['!freeze'] = { xSplit: 0, ySplit: 1 }
        refWs['!cols'] = [
          { wch: 18 }, { wch: 14 }, { wch: 32 }, { wch: 18 }, { wch: 12 }
        ]
        for (const n of nodes) refWs['!cols'].push({ wch: 20 })
        refWs['!cols'].push({ wch: 16 })

        // 首行样式
        const refRange = XLSX.utils.decode_range(refWs['!ref'])
        for (let c = refRange.s.c; c <= refRange.e.c; c++) {
          const addr = XLSX.utils.encode_cell({ r: 0, c })
          if (refWs[addr]) {
            refWs[addr].s = {
              fill: { patternType: 'solid', fgColor: { rgb: 'FFC7CE' } },
              font: { bold: true },
              alignment: { horizontal: 'center' }
            }
          }
        }

        XLSX.utils.book_append_sheet(wb, refWs, '参考数据')

        // 下载
        downloadWithStyles(wb, '批量创建虚拟机模板.xlsx')
      } catch (e) {
        this.$message.error('导出模板失败: ' + e.message)
      } finally {
        this.exporting = false
      }
    },

    onFileChange(file) {
      const reader = new FileReader()
      reader.onload = (e) => {
        try {
          const wb = XLSX.read(e.target.result, { type: 'array' })
          const ws = wb.Sheets[wb.SheetNames[0]]
          const rows = XLSX.utils.sheet_to_json(ws, { defval: '' })
          const items = []
          for (const row of rows) {
            items.push({
              index: Number(row['序号']) || 0,
              name: String(row['虚拟机名称'] || '').trim(),
              project_name: String(row['所属项目'] || '').trim(),
              hostname: String(row['主机名'] || '').trim(),
              node_name: String(row['首选节点'] || '').trim(),
              image_name: String(row['镜像'] || '').trim(),
              flavor_name: String(row['规格'] || '').trim(),
              storage_type: String(row['存储类型'] || 'local').trim(),
              disk_size_gb: Number(row['系统盘（GB）']) || 50,
              data_disk1_gb: Number(row['数据盘1(GB)']) || 0,
              data_disk2_gb: Number(row['数据盘2(GB)']) || 0,
              data_disk3_gb: Number(row['数据盘3(GB)']) || 0,
              bridge: String(row['网络'] || '').trim(),
              root_password: String(row['Root密码'] || '').trim(),
              create_user: String(row['是否创建普通用户'] || '').trim(),
              user_name: String(row['用户名'] || '').trim(),
              user_password: String(row['用户密码'] || '').trim()
            })
          }
          if (items.length === 0 || items.length > 10) {
            this.$message.error('模板数据为空或超过10条限制')
            return
          }
          this.parsedItems = items
          this.validated = false
          this.validateErrors = []
          this.results = []
          this.$message.success('解析成功，共 ' + items.length + ' 条数据')
        } catch (err) {
          this.$message.error('解析文件失败: ' + err.message)
        }
      }
      reader.readAsArrayBuffer(file.raw)
    },

    onFileRemove() {
      this.parsedItems = []
      this.validated = false
      this.validateErrors = []
      this.results = []
    },

    async doValidate() {
      this.validating = true
      this.validateErrors = []
      try {
        const data = await batchValidateVMs({ items: this.parsedItems })
        if (data && data.valid) {
          this.validated = true
          this.$message.success('验证通过')
        } else if (data && data.items) {
          this.validateErrors = data.items.filter(i => i.errors && i.errors.length > 0)
        }
      } catch (e) {
        const resp = e.response?.data
        if (resp && resp.data && resp.data.items) {
          this.validateErrors = resp.data.items.filter(i => i.errors && i.errors.length > 0)
        } else {
          this.$message.error('验证请求失败: ' + (resp?.message || e.message || ''))
        }
      } finally {
        this.validating = false
      }
    },

    doCreate() {
      this.$confirm(`确认批量创建 ${this.parsedItems.length} 台虚拟机？失败的将被跳过。`, '确认创建', {
        confirmButtonText: '确认',
        cancelButtonText: '取消',
        type: 'warning'
      }).then(() => {
        // 打开进度弹窗
        this.progressItems = this.parsedItems.map(item => ({
          name: item.name,
          createStatus: '等待中',
          vmStatus: '',
          message: ''
        }))
        this.showProgress = true
        this.creating = true
        this.polling = true
        this.submitBatchCreate()
      }).catch(() => {})
    },

    async submitBatchCreate() {
      try {
        const data = await batchCreateVMs({ items: this.parsedItems })
        if (data && data.items) {
          for (const r of data.items) {
            const pi = this.progressItems.find(i => i.name === r.name)
            if (pi) {
              if (r.success) {
                pi.createStatus = '已创建'
                pi.vmStatus = 'loading'
              } else {
                pi.createStatus = '创建失败'
                pi.message = r.message
              }
            }
          }
          this.results = data.items
          this.resultSummary = { success: data.success || 0, failed: data.failed || 0 }
        }
        // 开始轮询 VM 运行状态
        this.pollVMStatus()
      } catch (e) {
        const resp = e.response?.data
        if (resp && resp.data && resp.data.items) {
          for (const r of resp.data.items) {
            const pi = this.progressItems.find(i => i.name === r.name)
            if (pi) {
              pi.createStatus = r.success ? '已创建' : '创建失败'
              pi.message = r.message
            }
          }
          this.results = resp.data.items
          const s = resp.data.items.filter(i => i.success).length
          this.resultSummary = { success: s, failed: resp.data.items.length - s }
        } else {
          this.progressItems.forEach(pi => { pi.createStatus = '创建失败'; pi.message = '请求失败' })
        }
        this.polling = false
        this.creating = false
      }
    },

    async pollVMStatus() {
      if (this.pollTimer) clearInterval(this.pollTimer)
      const pendingNames = new Set(
        this.progressItems.filter(i => i.createStatus === '已创建' && i.vmStatus === 'loading').map(i => i.name)
      )
      if (pendingNames.size === 0) {
        this.polling = false
        this.creating = false
        return
      }
      const poll = async () => {
        try {
          const allVMs = await getVMs({ page: 1, pageSize: 1000 })
          const vmList = allVMs?.items || allVMs || []
          const vmMap = {}
          for (const vm of vmList) {
            vmMap[vm.name] = vm.status
          }
          let allDone = true
          for (const pi of this.progressItems) {
            if (pi.createStatus !== '已创建' || pi.vmStatus !== 'loading') continue
            if (vmMap[pi.name] && vmMap[pi.name] !== 'scheduling') {
              pi.vmStatus = vmMap[pi.name]
              if (vmMap[pi.name] === 'running') {
                pi.message = '运行正常'
              } else {
                pi.message = '状态: ' + vmMap[pi.name]
              }
            } else {
              allDone = false
            }
          }
          if (allDone) {
            clearInterval(this.pollTimer)
            this.pollTimer = null
            this.polling = false
            this.creating = false
          }
        } catch (_) {
          // poll error, keep trying
        }
      }
      poll()
      this.pollTimer = setInterval(poll, 5000)
    },

    statusTagType(status) {
      const map = { '等待中': 'info', '已创建': '', '创建失败': 'danger' }
      return map[status] || 'info'
    }
  },
  computed: {
    progressPercent() {
      if (!this.progressItems.length) return 0
      const done = this.progressItems.filter(i => i.createStatus !== '等待中').length
      return Math.round(done / this.progressItems.length * 100)
    },
    progressStatus() {
      if (this.polling) return ''
      const failed = this.progressItems.filter(i => i.createStatus === '创建失败').length
      const notRunning = this.progressItems.filter(i => i.createStatus === '已创建' && i.vmStatus !== 'running').length
      if (failed > 0) return 'exception'
      if (notRunning > 0) return 'warning'
      return 'success'
    },
    progressFormat() {
      const done = this.progressItems.filter(i => i.createStatus !== '等待中').length
      return `${done} / ${this.progressItems.length}`
    }
  }
}
</script>

<style scoped>
.vm-batch-create {
  padding: 20px;
}
.page-header {
  display: flex;
  justify-content: space-between;
  align-items: center;
  margin-bottom: 20px;
}
</style>
