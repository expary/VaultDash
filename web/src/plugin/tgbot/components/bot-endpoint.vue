<template>
  <div class="api-mode" v-loading="loading">
    <div class="flex items-center justify-between gap-2">
      <strong>Bot API 服务</strong>
      <el-button link type="primary" :disabled="loading" @click="load"
        ><el-icon class="mr-1"><Refresh /></el-icon>检测连接</el-button
      >
    </div>
    <template v-if="info">
      <div class="flex flex-wrap items-center justify-between gap-2">
        <span
          >{{
            switching
              ? `切换中，目标为${targetLabel}`
              : local
              ? '本地服务'
              : '官方云端'
          }}
          · 单文件上限 {{ info.maxFileSize / 1048576 }} MB</span
        >
        <el-tag size="small" :type="info.localReady ? 'success' : 'info'">{{
          info.localReady ? '本地服务已就绪' : '本地服务未连接'
        }}</el-tag>
      </div>
      <div class="flex flex-wrap items-center justify-between gap-2">
        <span>{{ info.localAddress }}</span>
        <el-button
          link
          type="primary"
          :disabled="
            (targetMode === 'local' && !info.localReady) ||
            info.receiverEnabled ||
            disabled ||
            loading ||
            cooling
          "
          @click="change"
          >{{ switching ? '继续切换' : '切换到' }}{{ targetLabel }}</el-button
        >
      </div>
      <small v-if="info.receiverEnabled"
        >要切换服务，请先在文件设置中关闭接收并等待当前任务停止。</small
      >
      <small v-else-if="cooling"
        >云端退出 10 分钟后才能切回，请稍后重新检测。</small
      >
      <small v-else-if="switching"
        >上次切换尚未完成，可以重试同一目标。切换期间其他 Bot
        操作会暂停。</small
      >
      <small v-else-if="disabled">请先单独保存更换后的 Token。</small>
    </template>
    <small v-else-if="!loading">无法读取服务状态，请检查权限后重新检测。</small>
  </div>
</template>
<script setup>
  import { computed, ref, onMounted } from 'vue'
  import { Refresh } from '@element-plus/icons-vue'
  import { ElMessage } from 'element-plus'
  import { getTgBotEndpoint, switchTgBotEndpoint } from '../api/tg-upload'
  import { confirmFileAction } from '../utils/file-library'
  defineOptions({ name: 'TgBotEndpoint' })
  const props = defineProps({
    id: { type: Number, required: true },
    disabled: Boolean
  })
  const emit = defineEmits(['changed'])
  const info = ref(),
    loading = ref(false)
  const switching = computed(() => info.value?.mode === 'switching')
  const local = computed(() => info.value?.mode === 'local')
  const targetMode = computed(() =>
    switching.value ? info.value?.switchTo : local.value ? 'cloud' : 'local'
  )
  const targetLabel = computed(() =>
    targetMode.value === 'cloud' ? '官方云端' : '本地服务'
  )
  const cooling = computed(
    () =>
      targetMode.value === 'cloud' &&
      Date.parse(info.value?.cloudAfter) > Date.now()
  )
  async function load() {
    loading.value = true
    try {
      const res = await getTgBotEndpoint({ id: props.id }).catch(() => null)
      info.value = res?.code === 0 ? res.data : null
    } finally {
      loading.value = false
    }
  }
  async function change() {
    const mode = targetMode.value
    const message = switching.value
      ? '继续上次尚未完成的切换，并确认 Bot 将退出原服务。'
      : '确认后立即退出当前服务，切换完成后需重新开启接收。退出云端后 10 分钟内无法切回云端。'
    if (!(await confirmFileAction('切换 Bot API 服务', message, '确认切换')))
      return
    loading.value = true
    try {
      const res = await switchTgBotEndpoint({
        id: props.id,
        mode,
        confirm: true
      }).catch(() => null)
      if (res?.code === 0) {
        ElMessage.success('服务已切换，请检测 Bot 后重新开启接收')
        emit('changed')
      }
    } finally {
      await load()
    }
  }
  onMounted(load)
</script>
<style scoped>
  .api-mode {
    display: grid;
    gap: 9px;
    padding: 14px;
    background: var(--el-fill-color-light);
    border-radius: 9px;
    font-size: 13px;
    line-height: 1.6;
    margin-bottom: 12px;
  }
  small {
    font-size: 12px;
    color: var(--el-text-color-regular);
  }
</style>
