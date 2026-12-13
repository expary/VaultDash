<template>
  <el-drawer v-model="visible" title="文件管理设置" size="min(500px, 100vw)" append-to-body destroy-on-close :close-on-click-modal="false" :close-on-press-escape="!busy" :show-close="!busy">
    <div v-if="failed" class="flex flex-col items-center gap-3 py-8">无法读取文件管理设置<el-button @click="open(bot)">重新加载</el-button></div>
    <el-skeleton v-else-if="!config" animated :rows="8" />
    <el-form v-else label-position="top" :disabled="saving" @submit.prevent="save">
      <div class="runtime-info">
        <div class="flex items-center justify-between gap-2">
          <strong class="truncate" :title="botLabel(bot)">{{ botLabel(bot) }}</strong>
          <el-tag :type="receiverTag(config.status)">{{ RECEIVER_STATUS[config.status] || '未启动' }}</el-tag>
        </div>
        <p>最近运行 {{ config.lastActiveAt ? fileDate(config.lastActiveAt) : '暂无记录' }}</p>
        <p v-if="config.lastError" class="runtime-error" role="alert">{{ config.lastError }}</p>
      </div>
      <el-form-item label="接收文件与领取请求">
        <el-switch v-model="form.enabled" aria-label="启用文件管理" />
        <span class="hint ml-3">{{ form.enabled ? '仅处理启用后的新消息' : '关闭时 Bot 不回复文件请求' }}</span>
      </el-form-item>
      <el-form-item v-if="form.enabled">
        <div class="flex items-center flex-wrap gap-3">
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
        <el-select v-model="form.defaultWarehouseId" placeholder="选择一个已启用的私密仓库" filterable clearable>
          <el-option v-for="warehouse in warehouses" :key="warehouse.ID" :label="warehouse.name" :value="warehouse.ID" />
        </el-select>
        <span v-if="!warehouses.length" class="hint">请先在「TG 文件管理 → 文件仓库」为此 Bot 绑定并启用私密群组。</span>
      </el-form-item>
      <UploadApplications v-if="visible" ref="applications" :key="form.botRecordId" :bot-record-id="form.botRecordId"
        @busy="reviewing = $event" @reviewed="onReviewed" />
      <section class="admins" aria-label="上传管理员">
        <div class="flex items-center justify-between gap-2 mb-2">
          <strong>上传管理员 · {{ adminIds.length }}</strong>
          <el-button link :aria-expanded="editing" @click="editing = !editing">{{ editing ? '收起' : '手动编辑' }}</el-button>
        </div>
        <template v-if="editing">
          <el-input v-model="adminText" type="textarea" aria-label="上传管理员 ID" :rows="2" placeholder="Telegram 用户数字 ID，用换行或逗号分隔" />
          <p class="hint">手动修改需保存设置。清空名单后，仅支持领取文件。</p>
        </template>
        <div v-else-if="adminIds.length" class="flex flex-wrap gap-2">
          <el-tag v-for="id in adminIds.slice(0, 4)" :key="id" type="info" disable-transitions>{{ id }}</el-tag>
          <el-button v-if="adminIds.length > 4" link @click="editing = true">查看全部</el-button>
        </div>
        <p v-else class="hint">暂无上传管理员，仅支持领取文件。</p>
      </section>
      <el-form-item v-if="adminIds.length" label="自动收录">
        <el-switch v-model="form.autoCollect" aria-label="自动收录" />
        <span class="hint ml-3">{{ form.autoCollect ? '单个文件或相册自动生成合集' : '用 /new 开始收录，/done 完成' }}</span>
      </el-form-item>
      <el-divider />
      <h3 class="mb-4 font-semibold text-base">新分享的默认规则</h3>
      <SharePolicy v-model="form" defaults />
    </el-form>
    <template #footer>
      <el-button :disabled="busy" @click="visible = false">取消</el-button>
      <el-button type="primary" :disabled="!config || failed || reviewing" :loading="saving" @click="save">保存设置</el-button>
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
  import UploadApplications from '../components/upload-applications.vue'
  defineOptions({ name: 'TgFileConfig' })
  const emit = defineEmits(['saved'])
  const visible = ref(false), failed = ref(false), saving = ref(false)
  const bot = ref(), config = ref(), warehouses = ref([]), form = ref({}), adminText = ref('')
  const applications = ref(), reviewing = ref(false), editing = ref(false), originalAdmins = ref([])
  const busy = computed(() => saving.value || reviewing.value)
  const adminIds = computed(() => [...new Set(adminText.value.split(/[\s,，]+/).filter(Boolean))])
  function setAdmins(ids = []) {
    originalAdmins.value = ids
    adminText.value = ids.join(', ')
  }
  function onReviewed(ids) {
    // 已生效的审批与当前尚未保存的手动增删分别处理。
    const added = adminIds.value.filter(id => !originalAdmins.value.includes(id))
    const removed = originalAdmins.value.filter(id => !adminIds.value.includes(id))
    originalAdmins.value = ids
    adminText.value = [...new Set([...ids.filter(id => !removed.includes(id)), ...added])].join(', ')
    emit('saved')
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
        config.value = res.data
        if (cfg.status !== res.data.status) emit('saved')
      }
      refreshWhileStarting(current, remaining - 1)
    }, 2000)
  }
  async function open(row) {
    clearTimeout(refreshTimer)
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
      editing.value = false
      setAdmins(cfg.adminIds || [])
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
    const ids = adminIds.value
    if (ids.length > 100) return ElMessage.warning('上传管理员最多为 100 人')
    if (ids.some(id => !/^[1-9]\d{0,18}$/.test(id))) return ElMessage.warning('请填写有效的 Telegram 用户数字 ID')
    const changed = ids.join(',') !== originalAdmins.value.join(',')
    const adminUpdate = changed ? { adminIds: ids, previousAdminIds: originalAdmins.value } : {}
    const input = form.value
    if (input.enabled && !input.defaultWarehouseId) return ElMessage.warning('启用前请选择默认仓库')
    if (input.enabled && !bot.value.username) return ElMessage.warning('请先检测 Bot 并同步 Telegram 用户名')
    const start = input.enabled && (!config.value.enabled || ['error','conflict','stopped'].includes(config.value.status))
    const syncCommands = input.enabled && input.syncCommands
    if (start || syncCommands) {
      const message = [
        start && 'VaultDash 将接收此 Bot 的新消息。请确认没有其他程序轮询此 Bot，已有 Webhook 会保留。',
        syncCommands && '将替换默认、私聊和群聊的命令菜单及默认菜单按钮。',
        !ids.length && '未设置上传管理员，仅支持领取文件。'
      ].filter(Boolean).join('')
      if (!await confirmFileAction(start ? '启用消息接收' : '更新机器人键盘', message, '确认保存')) return
    }
    saving.value = true
    try {
      const res = await updateTgFileConfig({ ...input, syncCommands, ...adminUpdate, defaultWarehouseId: input.defaultWarehouseId || 0 }).catch(() => null)
      if (res?.code !== 0) return
      ElMessage.success('文件管理设置已保存')
      emit('saved')
      stopRefresh()
      config.value = res.data
      setAdmins(res.data.adminIds || [])
      if (changed) applications.value?.load()
      form.value.syncCommands = false
      if (input.enabled) refreshWhileStarting(seq)
      else visible.value = false
    } finally { saving.value = false }
  }
  defineExpose({ open })
</script>
<style scoped>
  .admins { margin-bottom: 18px; color: var(--el-text-color-primary); font-size: 14px }
  .admins .el-tag { max-width: 100%; overflow: hidden }
  .runtime-info { margin-bottom:20px; border-radius:12px; padding:16px; background:var(--el-fill-color-light);color:var(--el-text-color-primary) }
  .runtime-info p,.hint { margin-top:6px; font-size:13px;line-height:1.6; color:var(--el-text-color-regular); overflow-wrap:anywhere }
  .runtime-info .runtime-error {color:var(--el-color-danger)}
</style>
