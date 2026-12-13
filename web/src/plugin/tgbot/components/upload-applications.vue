<template>
  <section class="applications" aria-label="上传申请">
    <header class="flex items-center justify-between gap-2">
      <div class="flex items-center gap-2">
        <strong>上传申请</strong>
        <el-tag v-if="total && !failed" type="warning" size="small" disable-transitions>{{ total }} 待审</el-tag>
      </div>
      <el-button link :icon="Refresh" :loading="loading" :disabled="!!pending" aria-label="刷新上传申请" @click="load()">刷新</el-button>
    </header>
    <p class="intro">审批立即生效。仅允许时，Bot 会私聊回复「通过」。</p>
    <p v-if="failed" class="empty" role="alert">读取申请失败，请点击刷新重试。</p>
    <div v-else-if="rows.length" class="requests">
      <article v-for="row in rows" :key="row.ID" class="applicant">
        <div class="applicant-info">
          <UploadAvatar :avatar="row.avatar" />
          <div class="person">
            <div class="identity">
              <strong dir="auto" :title="row.name">{{ row.name || 'Telegram 用户' }}</strong>
              <span v-if="row.username" :title="'@' + row.username">@{{ row.username }}</span>
            </div>
            <div class="details">ID {{ row.userId }} · {{ fileDate(row.createdAt) }}</div>
          </div>
        </div>
        <div class="actions">
          <el-button size="small" :disabled="!!pending" :loading="pending === row.ID && action === 'reject'" @click="review(row, 'reject')">拒绝</el-button>
          <el-button size="small" type="primary" :disabled="!!pending" :loading="pending === row.ID && action === 'allow'" @click="review(row, 'allow')">允许</el-button>
        </div>
      </article>
    </div>
    <p v-else class="empty" role="status">{{ loading ? '正在读取申请…' : '暂无待审申请' }}</p>
    <el-pagination v-if="total > size" small :disabled="!!pending || loading" :current-page="page" :page-size="size" :total="total" layout="prev, pager, next" :pager-count="5" @current-change="load" />
  </section>
</template>

<script setup>
  import { ref, onBeforeUnmount } from 'vue'
  import { ElMessage } from 'element-plus'
  import { Refresh } from '@element-plus/icons-vue'
  import { getTgUploadApplicationList, reviewTgUploadApplication } from '../api/tg-file'
  import UploadAvatar from './upload-avatar.vue'
  import { fileDate } from '../utils/file-library'

  defineOptions({ name: 'TgUploadApplications' })
  const props = defineProps({ botRecordId: { type: Number, required: true } })
  const emit = defineEmits(['reviewed', 'busy', 'refreshed'])
  const size = 5
  const page = ref(1), total = ref(0), rows = ref([])
  const loading = ref(false), failed = ref(false), pending = ref(), action = ref('')
  let seq = 0, timer, disposed = false, loaded = false

  async function load(next = page.value, quiet = false) {
    if (disposed || pending.value) return
    clearTimeout(timer)
    const current = ++seq
    loading.value = !quiet
    const res = await getTgUploadApplicationList({ botRecordId: props.botRecordId, page: next, pageSize: size }).catch(() => null)
    if (current !== seq) return
    loading.value = false
    failed.value = res?.code !== 0
    if (failed.value) return
    total.value = res.data.total
    const last = Math.max(1, Math.ceil(total.value / size))
    if (next > last) return load(last)
    page.value = next
    rows.value = res.data.list || []
    if (loaded) emit('refreshed')
    loaded = true
    timer = setTimeout(() => load(page.value, true), 15000)
  }

  async function review(row, decision) {
    if (pending.value) return
    clearTimeout(timer)
    seq++
    pending.value = row.ID
    action.value = decision
    emit('busy', true)
    try {
      const res = await reviewTgUploadApplication({ botRecordId: props.botRecordId, id: row.ID, decision }).catch(() => null)
      if (disposed || res?.code !== 0) return
      emit('reviewed', res.data.adminIds || [])
      const outcome = decision === 'allow' ? '已允许上传' : '已拒绝申请'
      if (decision === 'reject' || res.data.notified) ElMessage.success(outcome)
      else ElMessage.warning(outcome + '，但未能通知申请人')
    } finally {
      pending.value = null
      emit('busy', false)
      load()
    }
  }

  onBeforeUnmount(() => { disposed = true; seq++; clearTimeout(timer) })
  load()
</script>

<style scoped>
  .applications { margin: 0 0 14px; font-size: 14px; color: var(--el-text-color-primary) }
  .intro, .empty, .details, .identity span { color: var(--el-text-color-regular); font-size: 12px; line-height: 1.65 }
  .intro { margin: 5px 0 10px }
  .empty, .requests { border-radius: 8px; background: var(--el-fill-color-light); padding: 0 12px }
  .empty { padding-block: 10px }
  .applicant, .applicant-info, .identity, .actions { display: flex; align-items: center; gap: 8px }
  .applicant { padding: 12px 0; justify-content: space-between; flex-wrap: wrap }
  .applicant + .applicant { border-top: 1px solid var(--el-border-color-lighter) }
  .applicant-info { min-width: 0; flex: 1 1 258px }
  .person { min-width: 0; flex: 1 }
  .identity strong, .identity span { overflow: hidden; white-space: nowrap; text-overflow: ellipsis }
  .details { margin-top: 3px; overflow-wrap: anywhere; font-variant-numeric: tabular-nums }
  .actions { margin-left: auto }
  .actions .el-button { margin: 0; min-height: 29px; padding-inline: 12px }
  .el-pagination { margin-top: 8px; justify-content: flex-end }
</style>
