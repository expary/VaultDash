<template>
  <section class="local-service" aria-label="本地 Bot API 服务">
    <div class="flex flex-wrap items-center justify-between gap-3">
      <div class="flex flex-wrap items-center gap-2" aria-live="polite">
        <h2 class="text-sm font-semibold">本地 Bot API 服务</h2>
        <el-tag v-if="loading" size="small" type="info">检测中</el-tag>
        <el-tag v-else-if="info?.localReady" size="small" type="success">已就绪</el-tag>
        <el-tag v-else size="small" type="warning">{{ info ? '未就绪' : '检测失败' }}</el-tag>
      </div>
      <el-button link type="primary" :icon="Refresh" :loading="loading" @click="load">
        检测连接
      </el-button>
    </div>
    <div v-if="info" class="service-details">
      <span>所有 Bot 共用 <code>{{ info.localAddress }}</code></span>
      <span>单文件上限 {{ info.maxFileSize / 1048576 }} MB</span>
    </div>
    <p v-if="!loading && !info?.localReady" class="tg-muted">
      {{ info ? '请检查本地 Bot API 服务和文件目录配置。' : '无法读取服务状态，请检查权限和网络后重试。' }}
    </p>
  </section>
</template>

<script setup>
  import { onMounted, ref } from 'vue'
  import { Refresh } from '@element-plus/icons-vue'
  import { getTgBotEndpoint } from '../api/tg-upload'

  defineOptions({ name: 'TgBotEndpoint' })
  const info = ref()
  const loading = ref(false)

  async function load() {
    if (loading.value) return
    loading.value = true
    try {
      const res = await getTgBotEndpoint().catch(() => null)
      info.value = res?.code === 0 ? res.data : null
    } finally {
      loading.value = false
    }
  }
  onMounted(load)
</script>

<style scoped>
  .local-service {
    display: grid;
    gap: 4px;
    min-width: 0;
    padding: 9px 12px;
    border: 1px solid var(--el-border-color-lighter);
    border-radius: 12px;
    background: var(--el-bg-color);
  }
  .service-details {
    display: flex;
    flex-wrap: wrap;
    gap: 4px 20px;
    color: var(--el-text-color-regular);
    font-size: 12px;
    line-height: 1.6;
    overflow-wrap: anywhere;
  }
</style>
