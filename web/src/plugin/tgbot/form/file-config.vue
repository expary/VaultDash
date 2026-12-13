<template>
  <el-drawer v-model="visible" title="文件管理设置" size="min(500px, 100vw)" append-to-body destroy-on-close :close-on-click-modal="false" :close-on-press-escape="!saving" :show-close="!saving">
    <div v-if="failed" class="flex flex-col items-center gap-3 py-8">无法读取文件管理设置<el-button @click="open(bot)">重新加载</el-button></div>
    <el-skeleton v-else-if="!config" animated :rows="8" />
    <el-form v-else label-position="top" :disabled="saving" @submit.prevent="save">
      <div class="runtime-info">
        <div class="flex items-center justify-between gap-2">
          <strong class="truncate" :title="botLabel(bot)">{{ botLabel(bot) }}</strong>
          <el-tag :type="runtimeTag">{{ RUN_STATUS[config.status] || '未启动' }}</el-tag>
        </div>
        <p>最近运行 {{ config.lastActiveAt ? fileDate(config.lastActiveAt) : '暂无记录' }}</p>
        <p v-if="config.lastError" class="runtime-error" role="alert">{{ config.lastError }}</p>
      </div>
      <el-form-item label="接收文件与领取请求">
        <el-switch v-model="form.enabled" aria-label="启用文件管理" />
        <span class="hint ml-3">{{ form.enabled ? '保存后由 VaultDash 接收更新' : '关闭后暂停收录和分发' }}</span>
      </el-form-item>
      <el-form-item label="默认仓库" :required="form.enabled">
        <el-select v-model="form.defaultWarehouseId" placeholder="选择一个已启用的私密仓库" filterable clearable>
          <el-option v-for="warehouse in warehouses" :key="warehouse.ID" :label="warehouse.name" :value="warehouse.ID" />
        </el-select>
        <span v-if="!warehouses.length" class="hint">请先在「文件仓库」中为此 Bot 绑定并启用私密群组。</span>
      </el-form-item>
      <el-form-item label="上传管理员" :required="form.enabled">
        <el-input v-model="adminText" type="textarea" :rows="2" placeholder="Telegram 用户数字 ID，用换行或逗号分隔" />
        <span class="hint">仅列出的 Telegram 用户可在仓库或私聊中收录文件。</span>
      </el-form-item>
      <el-form-item label="自动收录">
        <el-switch v-model="form.autoCollect" aria-label="自动收录" />
        <span class="hint ml-3">{{ form.autoCollect ? '单个文件或相册自动生成合集' : '用 /new 开始收录，/done 完成' }}</span>
      </el-form-item>
      <el-divider />
      <h3 class="mb-4 font-semibold text-base">新分享的默认规则</h3>
      <SharePolicy v-model="form" defaults />
    </el-form>
    <template #footer>
      <el-button :disabled="saving" @click="visible = false">取消</el-button>
      <el-button type="primary" :disabled="!config || failed" :loading="saving" @click="save">保存设置</el-button>
    </template>
  </el-drawer>
</template>
<script setup>
  import { ref, computed } from 'vue'
  import { ElMessage } from 'element-plus'
  import { getTgFileConfig, updateTgFileConfig, getTgWarehouseList } from '../api/tg-file'
  import { botLabel, confirmFileAction, fileDate, fileOptions } from '../utils/file-library'
  import SharePolicy from '../components/share-policy.vue'
  defineOptions({ name: 'TgFileConfig' })
  const RUN_STATUS = { stopped: '未启动', starting: '启动中', running: '正在接收', error: '运行异常', conflict: '服务冲突' }
  const visible = ref(false), failed = ref(false), saving = ref(false)
  const bot = ref(), config = ref(), warehouses = ref([]), form = ref({}), adminText = ref('')
  const runtimeTag = computed(() => ({ running: 'success', error: 'danger', conflict: 'danger', starting: 'warning' })[config.value?.status] || 'info')
  let seq = 0
  async function open(row) {
    const current = ++seq
    bot.value = row
    visible.value = true
    failed.value = false
    config.value = null
    try {
      const botRecordId = row.ID
      const [res, options] = await Promise.all([
        getTgFileConfig({ botRecordId }),
        fileOptions(getTgWarehouseList, { botRecordId, status: 'enabled' }, ({ ID, name }) => ({ ID, name }))
      ])
      if (current !== seq) return
      if (res.code !== 0) { failed.value = true; return }
      const cfg = res.data
      warehouses.value = options
      config.value = cfg
      adminText.value = (cfg.adminIds || []).join(', ')
      form.value = {
        botRecordId, enabled: cfg.enabled, autoCollect: cfg.autoCollect,
        defaultWarehouseId: options.find(w => w.ID === cfg.defaultWarehouseId)?.ID,
        mode: cfg.mode || 'all', maxClaims: cfg.maxClaims, expireHours: cfg.expireHours,
        protect: cfg.protect, requiredChatId: cfg.requiredChatId || ''
      }
    } catch { if (current === seq) failed.value = true }
  }
  async function save() {
    if (saving.value || !config.value) return
    const adminIds = [...new Set(adminText.value.split(/[\s,，]+/).filter(Boolean))]
    if (adminIds.some(id => !/^[1-9]\d{0,18}$/.test(id))) return ElMessage.warning('请填写有效的 Telegram 用户数字 ID')
    const input = form.value
    if (input.enabled && (!adminIds.length || !input.defaultWarehouseId)) return ElMessage.warning('启用前请选择默认仓库并填写上传管理员')
    if (input.enabled && !bot.value.username) return ElMessage.warning('请先检测 Bot 并同步 Telegram 用户名')
    if (input.enabled && (!config.value.enabled || ['error','conflict','stopped'].includes(config.value.status))) {
      if (!await confirmFileAction('启用消息接收', '启用后，VaultDash 将持续接收此 Bot 的消息并处理领取请求。请确认没有其他服务使用此 Bot 轮询。已有 Webhook 会保留，发生冲突时需先处理。', '确认启用')) return
    }
    saving.value = true
    try {
      const res = await updateTgFileConfig({ ...input, adminIds, defaultWarehouseId: input.defaultWarehouseId || 0 }).catch(() => null)
      if (res?.code !== 0) return
      ElMessage.success('文件管理设置已保存')
      visible.value = false
    } finally { saving.value = false }
  }
  defineExpose({ open })
</script>
<style scoped>
  .runtime-info { margin-bottom:20px; border-radius:12px; padding:16px; background:var(--el-fill-color-light);color:var(--el-text-color-primary) }
  .runtime-info p,.hint { margin-top:6px; font-size:13px;line-height:1.6; color:var(--el-text-color-regular); overflow-wrap:anywhere }
  .runtime-info .runtime-error {color:var(--el-color-danger)}
</style>
