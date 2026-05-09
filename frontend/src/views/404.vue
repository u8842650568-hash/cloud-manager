<template>
  <div class="not-found-container">
    <h1>404</h1>
    <p>页面未找到</p>
    <el-button type="primary" @click="$router.push('/')">返回首页</el-button>
  </div>
</template>

<script>
export default {
  name: 'NotFound'
}
</script>

<style scoped>
.not-found-container {
  display: flex;
  flex-direction: column;
  justify-content: center;
  align-items: center;
  width: 100%;
  height: 100%;
}

h1 {
  font-size: 120px;
  margin: 0;
  color: #909399;
}

p {
  font-size: 20px;
  color: #909399;
  margin: 20px 0 30px;
}
</style>
