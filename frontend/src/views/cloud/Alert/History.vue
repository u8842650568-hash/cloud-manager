<template>
  <div class="alert-history">
    <el-alert type="info" :closable="false">
      <template #title>
        告警历史
      </template>
      告警历史查看功能正在开发中...
    </el-alert>
  </div>
</template>

<script>
export default {
  name: 'AlertHistory',
  data() {
    return {}
  }
}
</script>

<style scoped>
.alert-history {
  padding: 20px;
}
</style>
