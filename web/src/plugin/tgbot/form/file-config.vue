<template>
  <el-drawer class="mg-drawer" v-model="visible" title="文件管理设置" size="var(--mg-drawer-width)" append-to-body destroy-on-close :close-on-click-modal="false" :close-on-press-escape="!busy" :show-close="!busy">
    <div v-if="failed" class="flex flex-col items-center gap-2 py-8">无法读取文件管理设置<el-button @click="open(bot, tab)">重新加载</el-button></div>
    <el-skeleton v-else-if="!config" animated :rows="8" />
    <el-form v-else label-position="top" :disabled="saving || managing" @submit.prevent="save">
      <header class="mg-summary">
        <div class="mg-summary-main">
          <h3 class="mg-summary-title">{{ botLabel(bot) }}</h3>
          <p class="mg-caption">最近运行 {{ config.lastActiveAt ? fileDate(config.lastActiveAt) : '暂无记录' }}</p>
        </div>
        <span class="mg-status" :data-type="receiverTag(config.status)">{{ RECEIVER_STATUS[config.status] || '未启动' }}</span>
      </header>
      <p v-if="config.lastError" class="runtime-error" role="alert">{{ config.lastError }}</p>
      <el-tabs v-model="tab" class="mg-tabs">
        <el-tab-pane label="接收设置" name="receiver">
          <el-form-item label="接收文件与领取请求">
            <el-switch v-model="form.enabled" aria-label="启用文件管理" />
            <span class="hint ml-3">{{ form.enabled ? '仅处理启用后的新消息' : '关闭时 Bot 不回复文件请求' }}</span>
          </el-form-item>
          <el-form-item v-if="form.enabled">
            <div class="flex items-center flex-wrap gap-2">
              <el-button native-type="button" :type="form.syncCommands ? 'primary' : 'default'"
                :icon="form.syncCommands ? Check : Refresh" :aria-pressed="form.syncCommands"
                :loading="config.commandStatus === 'pending'" @click="form.syncCommands = !form.syncCommands">
                更新机器人键盘
              </el-button>
              <span role="status" aria-live="polite">
                <el-tag v-if="keyboardStatus" :type="keyboardStatus.type" disable-transitions>{{ keyboardStatus.text }}</el-tag>
              </span>
            </div>
            <p class="hint w-full">
              <template v-if="config.commandStatus === 'pending'">正在更新 Telegram 命令菜单，无需重复保存。</template>
              <template v-else>{{ form.syncCommands ? '保存后替换 Telegram 命令菜单，再次点击可取消。' : '选中并保存后将替换 Telegram 命令菜单。' }}上传管理员可用 /help 查看收录命令。</template>
            </p>
          </el-form-item>
          <el-form-item label="默认仓库" :required="form.enabled">
            <ChatSelect v-model="form.defaultWarehouseId" kind="warehouse" :items="warehouses" placeholder="选择一个已启用的私密仓库" clearable />
            <span v-if="!warehouses.length" class="hint">请先在「TG 文件管理 → 文件仓库」为此 Bot 绑定并启用私密群组。</span>
          </el-form-item>
          <el-form-item v-if="adminIds.length" label="自动收录">
            <el-switch v-model="form.autoCollect" aria-label="自动收录" />
            <span class="hint ml-3">{{ form.autoCollect ? '单个文件或相册自动生成合集' : '用 /new 开始收录，/done 完成' }}</span>
          </el-form-item>
        </el-tab-pane>
        <el-tab-pane name="permissions">
          <template #label>上传权限<span v-if="pending" class="mg-count pending">{{ pending }} 待审</span></template>
          <UploadApplications v-if="visible" :key="form.botRecordId" :bot-record-id="form.botRecordId"
            @count="pending = $event" @busy="reviewing = $event" @reviewed="onReviewed" @refreshed="refreshAdmins" />
          <UploadAdmins v-if="visible" :key="'admins-' + form.botRecordId" :bot-record-id="form.botRecordId"
            :ids="adminIds" :admin-profiles="config.adminProfiles" :disabled="saving || reviewing"
            @busy="managing = $event" @removed="onRemoved" />
        </el-tab-pane>
        <el-tab-pane label="分享规则" name="policy">
          <p class="mg-caption policy-note">仅用于新建分享，已发出的链接保持原有规则。</p>
          <SharePolicy v-model="form" :bot-record-id="form.botRecordId" defaults />
        </el-tab-pane>
      </el-tabs>
    </el-form>
    <template #footer>
      <el-button :disabled="busy" @click="visible = false">取消</el-button>
      <el-button type="primary" :disabled="!config || failed || busy" :loading="saving" @click="save">保存设置</el-button>
    </template>
  </el-drawer>
</template>
<script setup>
  import { computed, ref, onBeforeUnmount, watch } from 'vue'
  import { ElMessage } from 'element-plus'
  import { Check, Refresh } from '@element-plus/icons-vue'
  import { getTgFileConfig, updateTgFileConfig, getTgWarehouseList } from '../api/tg-file'
  import { botLabel, confirmFileAction, fileDate, fileOptions, RECEIVER_STATUS, receiverTag } from '../utils/file-library'
  import SharePolicy from '../components/share-policy.vue'
  import ChatSelect from '../components/chat-select.vue'
  import { onChatSync } from '../utils/chat-sync'
  import UploadApplications from '../components/upload-applications.vue'
  import UploadAdmins from '../components/upload-admins.vue'
  defineOptions({ name: 'TgFileConfig' })
  const emit = defineEmits(['saved'])
  const visible = ref(false), failed = ref(false), saving = ref(false)
  const tab = ref('receiver'), pending = ref(0)
  const bot = ref(), config = ref(), warehouses = ref([]), form = ref({})
  const reviewing = ref(false), managing = ref(false)
  const busy = computed(() => saving.value || reviewing.value || managing.value)
  const adminIds = computed(() => config.value?.adminIds || [])
  let adminSeq = 0
  function onReviewed(ids) {
    adminSeq++
    config.value.adminIds = ids
    emit('saved')
  }
  function onRemoved(id) {
    adminSeq++
    config.value.adminIds = adminIds.value.filter(item => item !== id)
  }
  async function refreshAdmins() {
    if (!visible.value || busy.value || !config.value) return
    const current = ++adminSeq
    const res = await getTgFileConfig({ botRecordId: form.value.botRecordId }).catch(() => null)
    if (res?.code !== 0 || current !== adminSeq || busy.value || !visible.value || !config.value) return
    config.value.adminIds = res.data.adminIds
    config.value.adminProfiles = res.data.adminProfiles
  }
  const COMMAND_STATUS = {
    pending: { type: 'warning', text: '更新中' },
    synced: { type: 'success', text: '已更新' },
    error: { type: 'danger', text: '更新失败，请重试' }
  }
  const keyboardStatus = computed(() => form.value.syncCommands
    ? { type: 'primary', text: '保存后更新' }
    : COMMAND_STATUS[config.value?.commandStatus])
  let seq = 0, refreshTimer
  function stopRefresh() {
    adminSeq++
    seq++
    clearTimeout(refreshTimer)
  }
  watch(visible, (open) => { if (!open) stopRefresh() })
  onBeforeUnmount(stopRefresh)
  function refreshWhileStarting(current, remaining = 30) {
    const cfg = config.value
    if (!remaining || !cfg?.enabled || (cfg.status !== 'starting' && cfg.commandStatus !== 'pending')) return
    refreshTimer = setTimeout(async () => {
      const res = await getTgFileConfig({ botRecordId: cfg.botRecordId }).catch(() => null)
      if (current !== seq) return
      if (res?.code === 0) {
        const statusChanged = cfg.status !== res.data.status
        Object.assign(config.value, {
          status: res.data.status, commandStatus: res.data.commandStatus,
          lastActiveAt: res.data.lastActiveAt, lastError: res.data.lastError
        })
        if (statusChanged) emit('saved')
      }
      refreshWhileStarting(current, remaining - 1)
    }, 2000)
  }
  const warehouseOptions = botRecordId => fileOptions(getTgWarehouseList, { botRecordId, status: 'enabled' }, ({ ID, name, group }) => ({ ID, name, group }))
  onChatSync(async id => {
    if (!visible.value || id !== bot.value?.ID) return
    const current = seq
    const rows = await warehouseOptions(id).catch(() => null)
    if (current === seq && rows) warehouses.value = rows
  })
  async function open(row, section = 'receiver') {
    tab.value = section
    pending.value = 0
    clearTimeout(refreshTimer)
    const current = ++seq
    adminSeq++
    bot.value = row
    visible.value = true
    failed.value = false
    config.value = null
    try {
      const botRecordId = row.ID
      const [res, options] = await Promise.all([
        getTgFileConfig({ botRecordId }),
        warehouseOptions(botRecordId)
      ])
      if (current !== seq) return
      if (res.code !== 0) { failed.value = true; return }
      const cfg = res.data
      warehouses.value = options
      config.value = cfg
      form.value = {
        botRecordId, enabled: cfg.enabled, autoCollect: cfg.autoCollect,
        syncCommands: !cfg.ID,
        defaultWarehouseId: options.find(w => w.ID === cfg.defaultWarehouseId)?.ID ?? (!cfg.ID && options.length === 1 ? options[0].ID : undefined),
        mode: cfg.mode || 'all', maxClaims: cfg.maxClaims, expireHours: cfg.expireHours,
        protect: cfg.protect, requiredChatId: cfg.requiredChatId || ''
      }
      refreshWhileStarting(current)
    } catch { if (current === seq) failed.value = true }
  }
  async function save() {
    if (busy.value || !config.value) return
    const input = form.value
    if (input.enabled && !input.defaultWarehouseId) {
      tab.value = 'receiver'
      return ElMessage.warning('启用前请选择默认仓库')
    }
    if (input.enabled && !bot.value.username) return ElMessage.warning('请先检测 Bot 并同步 Telegram 用户名')
    const start = input.enabled && (!config.value.enabled || ['error','conflict','stopped'].includes(config.value.status))
    const syncCommands = input.enabled && input.syncCommands
    if (start || syncCommands) {
      const message = [
        start && 'VaultDash 将接收此 Bot 的新消息。请确认没有其他程序轮询此 Bot，已有 Webhook 会保留。',
        syncCommands && '将替换默认、私聊和群聊的命令菜单及默认菜单按钮。',
        !adminIds.value.length && '未设置上传管理员，仅支持领取文件。'
      ].filter(Boolean).join('')
      if (!await confirmFileAction(start ? '启用消息接收' : '更新机器人键盘', message, '确认保存')) return
    }
    saving.value = true
    try {
      const res = await updateTgFileConfig({ ...input, syncCommands, defaultWarehouseId: input.defaultWarehouseId || 0 }).catch(() => null)
      if (res?.code !== 0) return
      ElMessage.success('文件管理设置已保存')
      emit('saved')
      stopRefresh()
      config.value = res.data
      form.value.syncCommands = false
      if (input.enabled) refreshWhileStarting(seq)
      else visible.value = false
    } finally { saving.value = false }
  }
  defineExpose({ open })
</script>
<style scoped>
  .runtime-error, .hint { margin-top: 4px; font-size: 12px; line-height: 1.6; color: var(--mg-muted); overflow-wrap: anywhere }
  .runtime-error { color: var(--mg-danger) }
  .mg-count.pending { color: var(--mg-warning) }
  .mg-caption.policy-note { margin: 0 0 12px }
</style>
