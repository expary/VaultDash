<template>
  <FileList ref="list" follow-chats :columns="columns" :title="title" :request="getTgPublishTaskList" :states="states" :filters="filters"
    :description="queue ? '每个目标独立发送。点击详情可查看主帖、回复位置和发送进度。' : '保留每个目标提交时的文案、媒体数量和发送结果。'"
    :icon="Clock" :empty="queue ? '暂无待处理的任务' : '还没有发布记录'" placeholder="合集、目标、模板或任务编号">
    <template #action v-if="queue"><el-switch v-model="refresh" active-text="自动刷新" aria-label="自动刷新" /></template>
    <template #name="{ row, bot }"><ShortName :name="row.title" @click="show(row, bot)" /></template>
    <template #kind="{ row }"><ChatLabel :group="target(row)" /></template>
    <template #status="{ row }"><span class="mg-status" :data-type="color[row.status]" :title="row.lastError || taskDate(row, row.scheduledAt)">{{ status(row) }}</span></template>
    <template #count="{ row }"><span class="mg-clip" :title="progress(row)">{{ progress(row) }}</span></template>
    <template #actions="{ row, bot }">
      <RecordActions v-if="queue && actions[row.status]" :name="'任务 ' + row.ID" :disabled="busy" @detail="show(row, bot)" @command="operate(row, $event)">
        <el-dropdown-item v-for="key in actions[row.status]" :key="key" :command="key" :class="{ 'tg-file-danger': key === 'cancel' }">{{ labels[key] }}</el-dropdown-item>
      </RecordActions>
      <el-button v-else link type="primary" @click="show(row, bot)">详情</el-button>
    </template>
  </FileList>
  <RecordDetail ref="detail">
    <template #name>{{ selected.title }}</template>
    <template #发布目标>
      <ChatLabel :group="target(selected)" :label="target(selected).title + ' · ' + selected.chatId" wrap />
      <div v-if="selected.targetTitle && target(selected).title !== selected.targetTitle" class="mg-caption">提交时名称为「{{ selected.targetTitle }}」</div>
    </template>
    <template #讨论组><ChatLabel :group="selected.discussion" :label="[selected.discussion?.title, selected.discussionId].filter(Boolean).join(' · ')" wrap /></template>
    <div v-if="postLink || discussionLink" class="post-links">
      <el-link v-if="postLink" :href="postLink" target="_blank" rel="noopener noreferrer" type="primary">打开主帖</el-link>
      <el-link v-if="discussionLink" :href="discussionLink" target="_blank" rel="noopener noreferrer" type="primary">打开讨论组原帖</el-link>
    </div>
  </RecordDetail>
</template>

<script setup>
  import { computed, onBeforeUnmount, ref } from 'vue'
  import { ElMessage, ElMessageBox } from 'element-plus'
  import { Clock } from '@element-plus/icons-vue'
  import ShortName from '@/components/management/short-name.vue'
  import RecordActions from '@/components/management/record-actions.vue'
  import RecordDetail from '@/components/management/record-detail.vue'
  import { chatMessage, publishChat as target, useDetailRow } from '../utils/chat-display'
  import FileList from './file-list.vue'
  import ChatLabel from './chat-label.vue'
  import { getTgPublishTaskList, updateTgPublishTask } from '../api/tg-publish'
  import { groupPostLink } from '../utils/group-reference'
  import { confirmFileAction, fileDate } from '../utils/file-library'
  import { pendingMessage, replyFormat, replyProgress } from '../utils/publish-replies'

  defineOptions({ name: 'TgPublishTasks' })
  const props = defineProps({ section: String, title: String })
  const queue = props.section === 'queue'
  const filters = queue ? { kind: 'queue' } : {}
  const columns = { name: '合集名称', kind: '发布目标', status: '状态', count: '回复进度', actions: '操作' }
  const states = { queued: '待发送', sending: '发送中', waiting: '等待转发', failed: '发送失败', uncertain: '待核对' }
  if (!queue) Object.assign(states, { success: '已完成', cancelled: '已取消' })
  const color = { queued: 'info', sending: 'primary', waiting: 'warning', failed: 'danger', uncertain: 'warning', success: 'success', cancelled: 'info' }
  const actions = { queued: ['cancel'], waiting: ['cancel'], failed: ['retry', 'cancel'], uncertain: ['confirm', 'resend', 'cancel'] }
  const labels = { confirm: '确认已发送', resend: '确认未发，重新发送', retry: '重试', cancel: '取消任务' }
  const list = ref(), detail = ref(), busy = ref(false), refresh = ref(queue)
  const selected = useDetailRow(list)
  const postLink = computed(() => groupPostLink(selected.value?.chatId, selected.value?.postId))
  const discussionLink = computed(() => groupPostLink(selected.value?.discussionId, selected.value?.replyId))
  const timer = queue && setInterval(() => {
    if (refresh.value && !document.hidden && !busy.value && !list.value?.loading) list.value?.load(true)
  }, 5000)
  onBeforeUnmount(() => clearInterval(timer))
  const beijing = new Intl.DateTimeFormat('zh-CN', { timeZone: 'Asia/Shanghai', dateStyle: 'short', timeStyle: 'medium', hourCycle: 'h23' })
  function taskDate(row, value) {
    if (!row.automatic || !value || value.startsWith('0001-')) return fileDate(value)
    return beijing.format(new Date(value)) + '（北京时间）'
  }
  function status(row) {
    if (row.status === 'queued' && Date.parse(row.scheduledAt) > Date.now()) return '定时发布'
    return states[row.status]
  }
  function progress(row) {
    if (row.mode === 'comment') return '评论私发'
    if (row.mode === 'link') return '分享链接'
    const { sent, total } = replyProgress(row)
    return total ? sent + ' / ' + total + ' 次回复' : '仅图文主帖'
  }
  function show(row, bot) {
    selected.value = row
    detail.value.open('发布任务 #' + row.ID, row.title, () => detailFields(selected.value, bot))
  }
  function detailFields(row, bot) {
    const pictures = row.replyPhotoIds?.length || 0, videos = row.videoIds?.length || 0
    return [
      ['状态', status(row)], row.lastError && ['处理提示', row.lastError, 'wide'], ['所属 Bot', bot], ['合集编号', row.resourceId],
      ['发布目标', row.chatId], row.discussionId && ['讨论组', row.discussionId],
      !!row.categories?.length && ['命中分类', row.categories.join('、'), 'wide'], ['发布模板', row.templateName], ['来源', row.automatic ? '自动发布' : '人工确认'],
      ['主帖图片', row.photoIds.length + ' 张'], ['主帖 ID', row.postId || '—'], !!(pictures || videos) && ['回复位置 ID', row.replyId || '—'],
      row.mode === 'comment' && ['评论关键词', row.commentKeyword], ['回复进度', progress(row)], !!(pictures || videos) && ['回复形式', replyFormat(row)],
      !!pictures && ['已发图片', (row.sentPhotos || 0) + ' / ' + pictures + ' 张'], !!videos && ['已发视频', (row.sentVideos || 0) + ' / ' + videos + ' 个'],
      row.status === 'uncertain' && ['待核对内容', pendingMessage(row), 'wide'],
      ['发布文案', row.caption, 'wide'], ['计划时间', taskDate(row, row.scheduledAt)],
      row.postedAt && ['发帖时间', taskDate(row, row.postedAt)], ['更新时间', taskDate(row, row.updatedAt)]
    ]
  }
  async function operate(row, action) {
    if (busy.value) return
    busy.value = true
    try {
      const data = { id: row.ID, version: row.version, action }
      const task = hint => chatMessage('任务 #' + row.ID + '「' + row.title + '」。' + hint, [row])
      const item = pendingMessage(row)
      if (action === 'confirm' && !row.postId) {
        const answer = await ElMessageBox.prompt(task('核对预览主帖后，输入第一张图片的消息 ID。'), labels.confirm, {
          customClass: 'mg-message', inputPattern: /^[1-9]\d{0,9}$/, inputErrorMessage: '请输入正整数消息 ID', confirmButtonText: '确认并继续', cancelButtonText: '取消'
        }).catch(() => null)
        if (!answer) return
        data.messageId = Number(answer.value)
      } else {
        const hints = {
          retry: '从上次确认的位置继续，不会重复发送已确认的主帖或回复。',
          confirm: '请确认' + item + '已完整送达。确认后将继续下一步。',
          resend: '请先确认' + item + '未送达。重新发送可能产生重复消息。',
          cancel: '将停止后续发送，已发布的 Telegram 消息会保留。'
        }
        if (!await confirmFileAction(labels[action], task(hints[action]))) return
      }
      const result = await updateTgPublishTask(data)
      if (result.code === 0) ElMessage.success('任务已更新')
      await list.value?.load(true)
    } finally { busy.value = false }
  }
</script>

<style scoped>
  .post-links { display: flex; flex-wrap: wrap; gap: 8px 20px; margin-top: 16px }
</style>
