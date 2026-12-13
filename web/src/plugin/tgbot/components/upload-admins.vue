<template>
  <section class="admins" aria-label="上传管理员">
    <header class="flex items-center justify-between gap-2 mb-2">
      <strong>上传管理员 · {{ ids.length }}</strong>
      <el-button v-if="ids.length" link :disabled="busy" :aria-pressed="editing" @click="editing = !editing">{{ editing ? '完成' : '编辑' }}</el-button>
    </header>
    <div v-if="ids.length" class="flex flex-wrap gap-2">
      <el-tag v-for="id in visibleIds" :key="id" class="admin-tag" type="info" disable-transitions :title="profileTitle(id)">
        <UploadAvatar :avatar="profiles[id]?.avatar" :size="14" />
        <span>{{ id }}</span>
        <button v-if="editing" type="button" class="remove" :aria-label="'移除管理员 ' + id" :disabled="busy" @click="remove(id)">
          <el-icon :class="{ 'is-loading': removing === id }"><Loading v-if="removing === id" /><Close v-else /></el-icon>
        </button>
      </el-tag>
      <el-button v-if="!editing && ids.length > 4" link @click="expanded = !expanded">{{ expanded ? '收起' : '查看全部' }}</el-button>
    </div>
    <p v-else class="hint">暂无上传管理员，仅支持领取文件。</p>
    <p v-if="editing && ids.length" class="hint">点击 × 立即移除。若对方持有加入码，请同时刷新加入码。</p>
    <div class="invite">
      <div class="invite-row">
        <div class="code-group">
          <strong>免审加入码</strong>
          <code v-if="code">{{ code }}</code>
          <span v-else class="hint">{{ reading ? '读取中…' : '读取失败' }}</span>
        </div>
        <div class="actions">
          <el-button v-if="code" link :icon="CopyDocument" :disabled="busy" @click="copyFileText('/apply ' + code, '加入命令')">复制命令</el-button>
          <el-button v-if="code" link :icon="Refresh" :disabled="busy" :loading="rotating" aria-label="刷新加入码" @click="rotate">刷新</el-button>
          <el-button v-else-if="!reading" link :icon="Refresh" @click="readCode">重试</el-button>
        </div>
      </div>
      <p class="hint">私聊发送复制的命令即可加入。手动刷新后旧码失效。</p>
    </div>
  </section>
</template>

<script setup>
  import { computed, onBeforeUnmount, ref } from 'vue'
  import { ElMessage } from 'element-plus'
  import { Close, CopyDocument, Loading, Refresh } from '@element-plus/icons-vue'
  import { getTgUploadInvite, removeTgUploadAdmin, resetTgUploadInvite } from '../api/tg-file'
  import { confirmFileAction, copyFileText } from '../utils/file-library'
  import UploadAvatar from './upload-avatar.vue'

  defineOptions({ name: 'TgUploadAdmins' })
  const props = defineProps({
    botRecordId: { type: Number, required: true }, ids: { type: Array, required: true },
    adminProfiles: Array, disabled: Boolean
  })
  const emit = defineEmits(['busy', 'removed'])
  const editing = ref(false), expanded = ref(false), removing = ref('')
  const reading = ref(false), rotating = ref(false), code = ref('')
  const busy = computed(() => props.disabled || !!removing.value || rotating.value)
  const visibleIds = computed(() => editing.value || expanded.value ? props.ids : props.ids.slice(0, 4))
  const profiles = computed(() => Object.fromEntries((props.adminProfiles || []).map(item => [item.userId, item])))
  let disposed = false
  function profileTitle(id) {
    const p = profiles.value[id]
    return [p?.name, p?.username && '@' + p.username, id].filter(Boolean).join(' · ')
  }
  async function remove(id) {
    if (busy.value) return
    removing.value = id
    emit('busy', true)
    try {
      const res = await removeTgUploadAdmin({ botRecordId: props.botRecordId, userId: id }).catch(() => null)
      if (disposed || res?.code !== 0) return
      if (props.ids.length === 1) editing.value = false
      emit('removed', id)
      ElMessage.success('已移除上传管理员')
    } finally {
      removing.value = ''
      emit('busy', false)
    }
  }
  async function readCode() {
    if (reading.value || disposed) return
    reading.value = true
    const res = await getTgUploadInvite({ botRecordId: props.botRecordId }).catch(() => null)
    if (!disposed && res?.code === 0) code.value = res.data.code
    reading.value = false
  }
  async function rotate() {
    if (busy.value || !await confirmFileAction('刷新加入码', '旧码会立即失效，使用旧码的脚本需要同步更新。已加入的管理员不受影响。', '确认刷新') || disposed) return
    rotating.value = true
    emit('busy', true)
    try {
      const res = await resetTgUploadInvite({ botRecordId: props.botRecordId }).catch(() => null)
      if (disposed) return
      if (res?.code !== 0) {
        code.value = ''
        await readCode()
        return
      }
      code.value = res.data.code
      ElMessage.success('加入码已刷新')
    } finally {
      rotating.value = false
      emit('busy', false)
    }
  }
  onBeforeUnmount(() => { disposed = true })
  readCode()
</script>

<style scoped>
  .admins { margin-bottom: 18px; color: var(--el-text-color-primary); font-size: 14px }
  .admin-tag { height: 24px; padding-inline: 1px; font-variant-numeric: tabular-nums; color: var(--el-text-color-regular) }
  .admin-tag :deep(.el-tag__content), .code-group, .actions, .invite-row { display: flex; align-items: center; gap: 4px }
  .admin-tag :deep(.el-tag__content) { gap: 2px }
  .remove { display: inline-flex; align-items: center; justify-content: center; width: 18px; height: 18px; padding: 0; border: 0; border-radius: 50%; background: none; color: var(--el-color-danger); cursor: pointer }
  .remove:hover, .remove:focus-visible { color: white; background: var(--el-color-danger) }
  .remove:disabled { cursor: wait }
  .hint { font-size: 12px; line-height: 1.65; color: var(--el-text-color-regular) }
  p.hint { margin-top: 6px }
  .invite { background: var(--el-fill-color-light); border-radius: 8px; margin-top: 14px; padding: 11px 12px }
  .invite-row { flex-wrap: wrap; justify-content: space-between; gap: 6px 10px }
  .actions { margin-left: auto; gap: 12px }
  .actions .el-button { margin: 0; padding-inline: 0; font-size: 13px }
  .code-group { gap: 10px }
  code { user-select: all; font: 600 17px/1.4 ui-monospace, monospace; color: var(--el-color-primary); letter-spacing: .1em }
</style>
