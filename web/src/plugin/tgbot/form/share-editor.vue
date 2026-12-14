<template>
  <el-dialog class="mg-dialog" v-model="visible" :title="published ? '分享链接已创建' : form.id ? '编辑分享规则' : '创建分享链接'" align-center append-to-body destroy-on-close :close-on-click-modal="false" :close-on-press-escape="!saving" :show-close="!saving">
    <div v-if="published">
      <p class="mb-3 break-words">{{ published.resourceTitle || '资源合集' }}</p>
      <el-input v-if="published.url" readonly :model-value="published.url" aria-label="分享链接" @focus="$event.target.select()" />
      <p v-else>请先在 Bot 管理中同步 Telegram 用户名。</p>
    </div>
    <el-form v-else label-position="top" :disabled="saving" @submit.prevent="save">
      <el-form-item label="资源合集" required>
        <el-select v-if="!fixed" v-model="form.resourceId" :loading="loadingOptions" placeholder="选择已保存的合集" filterable no-data-text="暂无可分享的合集" @change="setDefaults">
          <el-option v-for="resource in resources" :key="resource.ID" :value="resource.ID" :label="resource.title + '（编号 ' + resource.ID + '）'" />
        </el-select>
        <span v-else class="break-words">{{ fixed }}</span>
        <el-button v-if="optionsFailed" link type="primary" @click="loadOptions">重新加载合集</el-button>
      </el-form-item>
      <el-skeleton v-if="loading" animated :rows="5" />
      <div v-else-if="failed" class="tg-file-hint">无法读取 Bot 默认规则 <el-button link type="primary" @click="setDefaults(form.resourceId)">重试</el-button></div>
      <template v-else-if="form.resourceId">
        <SharePolicy v-model="form" :bot-record-id="selectedBot" />
        <el-form-item label="启用分享"><el-switch v-model="form.enabled" aria-label="启用分享" /></el-form-item>
      </template>
    </el-form>
    <template #footer>
      <el-button :disabled="saving" @click="visible = false">{{ published ? '关闭' : '取消' }}</el-button>
      <el-button v-if="published" type="primary" :disabled="!published.url" @click="copyFileText(published.url)">复制链接</el-button>
      <el-button v-else type="primary" :loading="saving" :disabled="!form.resourceId || loading || failed" @click="save">{{ form.id ? '保存修改' : '创建链接' }}</el-button>
    </template>
  </el-dialog>
</template>
<script setup>
  import { ref } from 'vue'
  import { ElMessage } from 'element-plus'
  import { createTgShare, getTgFileConfig, getTgResourceList, updateTgShare } from '../api/tg-file'
  import { copyFileText, fileOptions, shareInput } from '../utils/file-library'
  import SharePolicy from '../components/share-policy.vue'

  defineOptions({ name: 'TgShareEditor' })
  const emit = defineEmits(['saved'])
  const visible = ref(false), loading = ref(false), failed = ref(false), saving = ref(false)
  const fixed = ref(''), resources = ref([]), form = ref({}), published = ref()
  const selectedBot = ref()
  const loadingOptions = ref(false), optionsFailed = ref(false)
  let seq = 0
  function open(resource, share) {
    seq++
    visible.value = true
    published.value = null
    loading.value = failed.value = optionsFailed.value = loadingOptions.value = false
    fixed.value = resource?.title || share?.resourceTitle || (share ? '资源编号 ' + share.resourceId : '')
    resources.value = resource ? [resource] : []
    selectedBot.value = share?.botRecordId || resource?.botRecordId
    form.value = share ? shareInput(share) : { resourceId: resource?.ID, enabled: true }
    if (share) return
    if (resource) setDefaults(resource.ID)
    else loadOptions()
  }
  async function loadOptions() {
    const current = ++seq
    loadingOptions.value = true
    optionsFailed.value = false
    try {
      const rows = await fileOptions(getTgResourceList, { status: 'ready' }, ({ ID, title, botRecordId }) => ({ ID, title, botRecordId }))
      if (current === seq) resources.value = rows
    } catch { if (current === seq) optionsFailed.value = true }
    finally { if (current === seq) loadingOptions.value = false }
  }
  async function setDefaults(resourceId) {
    const current = ++seq
    loading.value = true
    failed.value = false
    const { botRecordId } = resources.value.find(r => r.ID === resourceId)
    selectedBot.value = botRecordId
    const res = await getTgFileConfig({ botRecordId }).catch(() => null)
    if (current !== seq) return
    loading.value = false
    if (res?.code !== 0) { failed.value = true; return }
    const cfg = res.data
    form.value = {
      resourceId, mode: cfg.mode || 'all', protect: cfg.protect, enabled: true,
      requiredChatId: cfg.requiredChatId || '', maxClaims: cfg.maxClaims || 0,
      expiresAt: cfg.expireHours ? new Date(Date.now() + cfg.expireHours * 3600000) : null
    }
  }
  async function save() {
    if (saving.value || loading.value || failed.value || !form.value.resourceId) return
    const input = { ...form.value }
    input.expiresAt = input.expiresAt ? new Date(input.expiresAt).toISOString() : null
    if (input.expiresAt && Date.parse(input.expiresAt) <= Date.now() && input.enabled) return ElMessage.warning('请选择将来的到期时间，或清空时间以永久分享')
    saving.value = true
    try {
      const write = input.id ? updateTgShare : createTgShare
      const res = await write(input).catch(() => null)
      if (res?.code !== 0) return
      if (input.id) {
        ElMessage.success('分享规则已保存')
        visible.value = false
      } else published.value = res.data
      emit('saved')
    } finally { saving.value = false }
  }
  defineExpose({ open })
</script>
