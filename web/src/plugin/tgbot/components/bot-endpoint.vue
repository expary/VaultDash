<template>
  <section class="local-service" aria-label="本地 Bot API 服务">
    <h2>本地 Bot API</h2>
    <span class="mg-status" aria-live="polite" :data-type="loading ? 'info' : info?.localReady ? 'success' : 'warning'">
      {{ loading ? '检测中' : info?.localReady ? '已就绪' : info ? '未就绪' : '检测失败' }}
    </span>
    <div v-if="info" class="service-details">
      <code :title="'所有 Bot 共用 ' + info.localAddress">{{ info.localAddress }}</code>
      <span>单文件上限 {{ info.maxFileSize / 1048576 }} MB</span>
    </div>
    <el-button link type="primary" :icon="Refresh" :loading="loading" @click="load">检测连接</el-button>
    <p v-if="!loading && !info?.localReady">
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
  .local-service, .service-details { display: flex; align-items: center; flex-wrap: wrap; gap: 4px 12px }
  .local-service { min-width: 0; padding: 8px var(--mg-inset); border: 1px solid var(--mg-line); border-radius: 8px; background: var(--mg-panel) }
  .local-service h2 { font-size: 13px; font-weight: 600; color: var(--mg-title); margin: 0 }
  .local-service .el-button { margin-left: auto; padding: 0; height: 26px; font-size: 13px }
  .local-service p { flex-basis: 100%; color: var(--mg-warning); margin: 0 }
  .service-details { flex: 1; min-width: 0; color: var(--mg-muted); font-size: 12px }
  .service-details code { overflow-wrap: anywhere }
  @container mg-page (max-width: 590px) { .service-details { order: 1; flex-basis: 100% } }
</style>
