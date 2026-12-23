<template>
  <el-form-item label="评论关键词" required>
    <el-input v-model.trim="keyword" placeholder="例如 领取" maxlength="32" show-word-limit />
    <small v-if="!validCommentKeyword(keyword)" class="tg-file-danger">请输入 1 至 32 个文字、数字、下划线或短横线。</small>
    <small v-else>主帖会自动提示评论「{{ keyword }}」。仅发预览图和文案，完整匹配后私发本人专属链接。首次使用需启动 Bot，每人每帖 24 小时内只发一次。</small>
  </el-form-item>
</template>

<script setup>
  import { validCommentKeyword } from '../utils/publish-replies'
  const keyword = defineModel({ type: String, default: '' })
</script>

<style scoped>
  small { display: block; font-size: 12px; line-height: 1.6; margin-top: 4px; overflow-wrap: anywhere }
  small:not(.tg-file-danger) { color: var(--mg-muted) }
</style>
