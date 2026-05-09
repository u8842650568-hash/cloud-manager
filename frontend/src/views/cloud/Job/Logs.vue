<template>
  <div class="job-logs">
    <el-alert type="info" :closable="false">
      <template #title>
        作业日志 - 作业ID: {{ $route.params.id }}
      </template>
      日志查看功能正在开发中...
    </el-alert>
  </div>
</template>

<script>
export default {
  name: 'JobLogs',
  data() {
    return {}
  }
}
</script>

<style scoped>
.job-logs {
  padding: 20px;
}
</style>
