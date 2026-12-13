<template>
  <div>
    <el-table v-if="tableData.length" :data="tableData" stripe style="width: 100%">
      <el-table-column prop="ranking" label="排名" width="80" align="center" />
      <el-table-column prop="message" label="更新内容" show-overflow-tooltip />
      <el-table-column prop="author" label="提交人" width="140" />
      <el-table-column prop="date" label="时间" width="180" />
    </el-table>
    <el-empty v-else description="暂无更新记录" />
  </div>
</template>

<script setup>
  import { ref } from 'vue'

  const tableData = ref([])
</script>

<style scoped lang="scss"></style>
