<template>
  <div class="job-exec">
    <el-alert type="info" :closable="false">
      <template #title>
        容器终端 - 作业ID: {{ $route.params.id }}
      </template>
      终端功能正在开发中...
    </el-alert>
  </div>
</template>

<script>
export default {
  name: 'JobExec',
  data() {
    return {}
  }
}
</script>

<style scoped>
.job-exec {
  padding: 20px;
}
</style>
