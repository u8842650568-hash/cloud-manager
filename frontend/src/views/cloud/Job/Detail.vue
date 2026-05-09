<template>
  <div class="placeholder-page">
    <el-result icon="info" title="功能开发中" sub-title="该页面正在开发中，敬请期待">
      <template slot="extra">
        <el-button type="primary" @click="$router.back()">返回</el-button>
      </template>
    </el-result>
  </div>
</template>

<script>
export default {
  name: 'PlaceholderPage'
}
</script>

<style scoped>
.placeholder-page {
  display: flex;
  justify-content: center;
  align-items: center;
  min-height: 400px;
}
</style>
