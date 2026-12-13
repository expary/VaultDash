<template>
  <el-avatar class="upload-avatar" :size="size" :src="avatar ? 'data:image/jpeg;base64,' + avatar : ''" :icon="UserFilled" aria-hidden="true" />
</template>

<script setup>
  import { UserFilled } from '@element-plus/icons-vue'
  defineOptions({ name: 'TgUploadAvatar' })
  defineProps({ avatar: String, size: { type: Number, default: 32 } })
</script>

<style scoped>
  .upload-avatar { flex: none; color: var(--el-color-primary); background-color: var(--el-color-primary-light-9); font-size: 15px }
  .upload-avatar :deep(.el-icon) { width: 65%; height: 65% }
  .upload-avatar :deep(.el-icon svg) { width: 100%; height: 100% }
</style>
