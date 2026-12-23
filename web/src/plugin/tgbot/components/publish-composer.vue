<template>
  <el-dialog v-model="visible" class="mg-dialog publish-composer" title="编排与发布" append-to-body align-center destroy-on-close
    :close-on-click-modal="false" :show-close="!saving" :close-on-press-escape="!saving" @close="stop">
    <div v-if="!content" class="publish-loading" role="status">
      <span>{{ failed ? '获取合集失败' : '正在读取合集…' }}</span>
      <el-button v-if="failed" link type="primary" @click="review(true)">重新加载</el-button>
    </div>
    <div v-else class="publish-layout">
      <section class="compose-settings" aria-label="编辑发布内容">
        <h3>{{ bot }} · 合集 #{{ resourceId }}</h3>
        <el-form label-position="top" :disabled="saving" @submit.prevent>
          <el-form-item>
            <el-radio-group v-model="content.direct" aria-label="选择发布方式" class="publish-mode" @change="changeMode">
              <el-radio-button :value="true">直接选目标</el-radio-button>
              <el-radio-button :value="false">按分发规则</el-radio-button>
            </el-radio-group>
            <small v-if="content.direct">勾选要发送的频道或群组，无需分类和模板。</small>
          </el-form-item>
          <el-checkbox v-if="content.direct" :model-value="commentEnabled" @change="toggleComment">评论私发</el-checkbox>
          <CommentKeyword v-if="commentEnabled" v-model="content.commentKeyword" />
          <el-form-item v-if="!content.direct" label="资源分类">
            <el-select v-model="content.categoryIds" filterable multiple :multiple-limit="100" placeholder="选择分类以匹配目标">
              <el-option v-for="c in plan.categories" :key="c.ID" :label="c.name" :value="c.ID" />
            </el-select>
            <small v-if="!plan.categories.length">请先创建分类，或切换到「直接选目标」。</small>
          </el-form-item>
          <details class="source-text" :open="!content.direct || !content.title.trim()">
            <summary>标题与描述</summary>
            <el-form-item label="发布标题"><el-input v-model="content.title" maxlength="128" show-word-limit /></el-form-item>
            <el-form-item label="描述"><el-input v-model="content.description" type="textarea" :rows="2" maxlength="1000" show-word-limit /></el-form-item>
          </details>
          <el-form-item label="主帖文案">
            <el-input v-model="content.caption" type="textarea" :rows="3" maxlength="1024" show-word-limit
              :placeholder="content.direct ? '留空使用标题和描述' : '留空使用各目标的模板，填写后覆盖模板文案'" />
            <small v-if="!content.direct && content.caption.trim()">所有目标使用这段原文，链接模板会附上分享链接。</small>
          </el-form-item>
          <h4>图片分配 <span>主帖 {{ content.photoIds.length }} / 10 <template v-if="!commentEnabled">· 回复 {{ content.replyPhotoIds.length }}</template> · 不发 {{ photos.length - content.photoIds.length - (commentEnabled ? 0 : content.replyPhotoIds.length) }}</span></h4>
          <small v-if="!photos.length">请向原合集追加图片。支持 Telegram 图片和不超过 10 MiB 的 JPG、PNG 文档。</small>
          <template v-else>
            <small v-if="!commentEnabled">主图按选择顺序发送。回复按入库顺序发送，同组图片和视频一起发，单条仍单发。</small>
            <small v-if="!content.direct">仅「图文混排」模板回复图片，超出主帖上限的图片也会放入回复。</small>
            <div v-if="photos.length > 1 && !commentEnabled" class="media-tools">
              <el-button link type="primary" @click="splitPhotos(1)">首图发主帖，其余回复</el-button>
              <el-button link type="primary" @click="splitPhotos(10)">{{ photos.length > 10 ? '前 10 张发主帖，其余回复' : '图片全放主帖' }}</el-button>
            </div>
            <div class="photo-options">
              <div v-for="item in photos.slice(0, photoLimit)" :key="item.ID" class="photo-card" :data-role="photoRole(item.ID)">
                <div class="photo-thumb" :title="item.name">
                  <img v-if="thumbnails[item.ID]" :src="thumbnails[item.ID]" :alt="item.name" />
                  <span v-else>{{ thumbnails[item.ID] === '' ? '图片 #' + item.position : '加载中' }}</span>
                  <b v-if="photoRole(item.ID)">{{ photoRole(item.ID) === 'photoIds' ? '主帖 ' + (content.photoIds.indexOf(item.ID) + 1) : '回复' }}</b>
                </div>
                <div class="photo-roles">
                  <button v-for="role in availableRoles" :key="role.key" type="button" :aria-label="'图片 ' + item.position + ' ' + role.label"
                    :aria-pressed="photoRole(item.ID) === role.key" :disabled="saving || (!!role.key && photoRole(item.ID) !== role.key && content[role.key].length >= role.limit)"
                    @click="assignPhoto(item.ID, role.key)">{{ role.label }}</button>
                </div>
              </div>
            </div>
            <el-button v-if="photos.length > photoLimit" link type="primary" @click="morePhotos">更多图片</el-button>
          </template>
          <template v-if="videos.length && !commentEnabled">
            <h4>回复视频 <span>已选 {{ content.videoIds.length }} / {{ videos.length }}</span></h4>
            <el-select v-model="content.videoIds" multiple filterable collapse-tags :max-collapse-tags="2" :multiple-limit="1000" placeholder="可选，保留入库时的顺序和分组">
              <el-option v-for="item in videos" :key="item.ID" :value="item.ID" :label="label(item)" />
            </el-select>
            <div class="media-tools">
              <el-button link type="primary" @click="content.videoIds = videos.slice(0, 1000).map(item => item.ID)">按原顺序选取</el-button>
              <el-button link @click="content.videoIds = []">不发视频</el-button>
            </div>
          </template>
          <el-button v-if="content.direct && !commentEnabled && (content.videoIds.length || content.replyPhotoIds.length)" link type="primary" @click="clearReplies">只发主帖，清空回复</el-button>
        </el-form>
      </section>
      <section class="compose-targets" aria-label="目标预览">
        <h3>选择发布目标 <span>已选 {{ chosen.length }} / {{ available.length }}</span></h3>
        <small v-if="available.length > 100">每次最多选择 100 个目标，可分批提交。</small>
        <p v-if="invalidKeyword" class="blocked">请先填写有效的评论关键词。</p>
        <p v-else-if="failed" role="alert">预览失败，请检查内容。<el-button link type="primary" @click="review(false)">重试</el-button></p>
        <p v-else-if="!content.title.trim()">请填写发布标题。</p>
        <p v-else-if="!fresh && displayed !== composition" role="status">正在重新匹配目标…</p>
        <p v-else-if="!plan.routes.length && content.direct" class="route-empty">请在「发布目标」中为这个 Bot 添加并启用频道或群组。</p>
        <p v-else-if="!plan.routes.length" class="route-empty">{{ content.categoryIds.length ? '没有匹配的订阅，请检查该 Bot 的分发规则。' : '先选择资源分类，查看会发到哪些群组和频道。' }}</p>
        <template v-else>
          <article v-for="r in plan.routes" :key="r.targetId" class="route-preview" :class="{ selected: chosen.includes(r.targetId) }">
            <el-checkbox :model-value="chosen.includes(r.targetId)" :disabled="!!r.blocked || !!conflict(r) || saving || (!chosen.includes(r.targetId) && chosen.length >= 100)" @change="toggleTarget(r.targetId, $event)">
              <ChatLabel :group="publishChat(r)" :size="26" wrap />
            </el-checkbox>
            <small>{{ r.discussionId ? '频道' : '群组' }} {{ r.chatId }} · {{ content.direct ? '直接发布' : r.templateName }}{{ !content.direct && r.categories?.length ? ' · ' + r.categories.join('、') : '' }}</small>
            <p v-if="r.blocked" class="blocked">{{ r.blocked }}</p>
            <p v-else-if="conflict(r)" class="blocked">已选「{{ conflict(r).targetTitle }}」，请勿重复投递同一讨论组。</p>
            <template v-else>
              <div class="album">
                <div v-for="id in r.photoIds" :key="id"><img v-if="thumbnails[id]" :src="thumbnails[id]" alt="" /><span v-else>图 #{{ byId[id]?.position }}</span></div>
              </div>
              <div class="caption">{{ r.caption }}</div>
              <details v-if="r.videoIds?.length || r.replyPhotoIds?.length" :open="expanded[r.targetId]" @toggle="expanded[r.targetId] = $event.target.open">
                <summary><GroupAvatar v-if="r.discussionId" :group="r.discussion" :size="20" aria-hidden="true" />{{ r.discussionId ? '讨论组「' + r.discussionTitle + '」评论' : '群内回复主帖' }} · {{ replySummary(r) }}</summary>
                <template v-if="expanded[r.targetId]">
                  <div v-for="(batch, index) in replyBatches(r)" :key="batch[0]" class="reply-batch">
                    <strong>第 {{ index + 1 }} 次回复 · {{ batch.length > 1 ? '相册' : '单发' }}</strong>
                    <div v-for="id in batch" :key="id">{{ FILE_KINDS[byId[id]?.kind] }} {{ label(byId[id]) }}</div>
                  </div>
                </template>
              </details>
              <small v-else-if="r.mode === 'comment'">评论私发 · 关键词「{{ r.commentKeyword }}」 · 不公开领取链接</small>
              <small v-else>{{ r.mode === 'link' ? '仅发布预览图和分享链接' : '只发图文主帖，无回复' }}</small>
            </template>
          </article>
        </template>
      </section>
    </div>
    <template #footer>
      <div class="publish-controls">
        <el-date-picker v-model="scheduledAt" popper-class="publish-date" :disabled="saving" type="datetime" format="YYYY-MM-DD HH:mm" placeholder="立即发布或选择时间" :editable="false" />
        <el-button :loading="saving" :disabled="!fresh" @click="save(false)">仅保存编排</el-button>
        <el-button type="primary" :loading="saving" :disabled="!fresh || !chosen.length" @click="save(true)">{{ scheduledAt ? '定时发布' : '确认发布' }}（{{ chosen.length }}）</el-button>
      </div>
    </template>
  </el-dialog>
</template>

<script setup>
  import CommentKeyword from './comment-keyword.vue'
  import { computed, onBeforeUnmount, ref, watch } from 'vue'
  import { ElMessage } from 'element-plus'
  import { confirmFileAction, FILE_KINDS, fileSize } from '../utils/file-library'
  import { mediaCounts, replyBatches, replyFormat, validCommentKeyword } from '../utils/publish-replies'
  import { onChatSync } from '../utils/chat-sync'
  import { chatMessage, publishChat } from '../utils/chat-display'
  import ChatLabel from './chat-label.vue'
  import GroupAvatar from './group-avatar.vue'
  import { previewTgPublish, getTgPublishThumbnail, saveTgPublishSelection, submitTgPublish } from '../api/tg-publish'

  defineOptions({ name: 'TgPublishComposer' })
  const emit = defineEmits(['submitted', 'saved'])
  const visible = ref(false), saving = ref(false), failed = ref(false)
  const resourceId = ref(), bot = ref(''), plan = ref(), content = ref(), scheduledAt = ref()
  const thumbnails = ref({}), photoLimit = ref(12), checked = ref(''), displayed = ref('')
  const expanded = ref({})
  const commentEnabled = ref(false)
  const invalidKeyword = computed(() => commentEnabled.value && !validCommentKeyword(content.value?.commentKeyword))
  function toggleComment(enabled) {
    commentEnabled.value = enabled
    content.value.commentKeyword = enabled ? '领取' : ''
  }
  function changeMode() {
    content.value.targetIds = []
    toggleComment(false)
  }
  const chosen = computed(() => content.value?.targetIds || [])
  // 只修改目标时保留当前预览卡片，仍要等后端签发本次选择的版本才可提交。
  const composition = computed(() => JSON.stringify({ ...content.value, targetIds: undefined }))
  const media = computed(() => plan.value?.media || [])
  const photos = computed(() => media.value.filter(item => item.kind === 'photo'))
  const videos = computed(() => media.value.filter(item => item.kind === 'video'))
  const byId = computed(() => Object.fromEntries(media.value.map(item => [item.ID, item])))
  const available = computed(() => plan.value?.routes.filter(r => !r.blocked).map(r => r.targetId) || [])
  const selectedRoutes = computed(() => plan.value?.routes.filter(r => chosen.value.includes(r.targetId)) || [])
  function conflict(route) {
    if (!content.value.direct) return
    return selectedRoutes.value.find(other => other.targetId !== route.targetId && (route.discussionId || route.chatId) === (other.discussionId || other.chatId))
  }
  const fresh = computed(() => !!checked.value && checked.value === JSON.stringify(content.value) && !failed.value)
  const label = item => item ? '#' + item.position + ' ' + item.name + ' · ' + fileSize(item.fileSize) : '文件已变更'
  const roles = [
    { key: 'photoIds', label: '主帖', limit: 10 },
    { key: 'replyPhotoIds', label: '回复', limit: 1000 },
    { key: '', label: '不发', limit: Infinity }
  ]
  const availableRoles = computed(() => commentEnabled.value ? roles.filter(r => r.key !== 'replyPhotoIds') : roles)
  let seq = 0, session = 0, timer, botRecordId
  onChatSync(id => {
    if (!visible.value || botRecordId !== id || saving.value || !content.value?.title.trim()) return
    clearTimeout(timer)
    review(false)
  })
  function stop() {
    seq++
    session++
    clearTimeout(timer)
  }
  onBeforeUnmount(stop)
  function open(row, name) {
    stop()
    bot.value = name
    botRecordId = row.botRecordId
    resourceId.value = row.ID
    checked.value = ''
    plan.value = content.value = scheduledAt.value = undefined
    thumbnails.value = {}
    expanded.value = {}
    displayed.value = ''
    photoLimit.value = 12
    visible.value = true
    review(true)
  }
  async function fetchPhotos(ids) {
    const current = session
    const queue = [...new Set(ids)].filter(id => thumbnails.value[id] === undefined)
    async function next() {
      while (queue.length && current === session) {
        const id = queue.shift()
        thumbnails.value[id] = null
        try {
          const res = await getTgPublishThumbnail({ id })
          if (current === session) thumbnails.value[id] = res.code === 0 && res.data ? 'data:image/jpeg;base64,' + res.data : ''
        } catch {
          if (current === session) thumbnails.value[id] = ''
        }
      }
    }
    await Promise.all([next(), next(), next()])
  }
  function morePhotos() {
    photoLimit.value += 12
    fetchPhotos(photos.value.slice(0, photoLimit.value).map(item => item.ID))
  }
  function toggleTarget(id, enabled) {
    content.value.targetIds = enabled ? [...chosen.value, id] : chosen.value.filter(value => value !== id)
  }
  function photoRole(id) {
    if (content.value.photoIds.includes(id)) return 'photoIds'
    if (!commentEnabled.value && content.value.replyPhotoIds.includes(id)) return 'replyPhotoIds'
    return ''
  }
  function assignPhoto(id, role) {
    const previous = photoRole(id)
    if (previous === role) return
    if (previous) content.value[previous] = content.value[previous].filter(value => value !== id)
    if (role === 'photoIds' && commentEnabled.value) content.value.replyPhotoIds = content.value.replyPhotoIds.filter(value => value !== id)
    if (role) content.value[role].push(id)
  }
  function splitPhotos(mainCount) {
    const ids = photos.value.map(item => item.ID)
    content.value.photoIds = ids.slice(0, mainCount)
    content.value.replyPhotoIds = ids.slice(mainCount, mainCount + 1000)
    if (ids.length > mainCount + 1000) ElMessage.warning('最多选择 1000 张回复图片，超出的图片暂不发送')
  }
  function clearReplies() {
    content.value.replyPhotoIds = []
    content.value.videoIds = []
  }
  function replySummary(route) {
    const photos = route.replyPhotoIds?.length || 0
    const videos = route.videoIds?.length || 0
    return replyFormat(route) + '（' + mediaCounts(photos, videos) + '）'
  }
  async function review(initial) {
    if (!initial && invalidKeyword.value) return
    const current = ++seq
    failed.value = false
    checked.value = ''
    try {
      const res = await previewTgPublish({ resourceId: resourceId.value, content: initial ? undefined : JSON.parse(JSON.stringify(content.value)) })
      if (current !== seq) return
      if (res.code !== 0) throw new Error('预览失败')
      plan.value = res.data
      const data = plan.value.content
      if (initial) {
        commentEnabled.value = !!data.direct && !!data.commentKeyword
        content.value = JSON.parse(JSON.stringify(data))
      }
      // 只保留已存或手动勾选、且仍通过本次核验的目标，不因新匹配而增选。
      content.value.targetIds = chosen.value.filter(id => data.targetIds.includes(id) && available.value.includes(id))
      if (selectedRoutes.value.some(conflict)) {
        content.value.targetIds = []
        ElMessage.warning('已清除重复投递同一讨论组的选择，请重新勾选目标')
      }
      fetchPhotos([...content.value.photoIds, ...photos.value.slice(0, photoLimit.value).map(item => item.ID)])
      if (chosen.value.length !== data.targetIds.length) return
      checked.value = JSON.stringify(content.value)
      displayed.value = composition.value
    } catch {
      if (current === seq) failed.value = true
    }
  }
  watch(content, value => {
    if (!value || !visible.value || fresh.value) return
    seq++
    checked.value = ''
    failed.value = false
    clearTimeout(timer)
    if (!invalidKeyword.value && value.title.trim()) timer = setTimeout(() => review(false), 300)
  }, { deep: true })
  async function save(submit) {
    if (!fresh.value || saving.value) return
    const date = scheduledAt.value
    if (submit && date && date.getTime() <= Date.now()) return ElMessage.warning('请选择未来的发布时间')
    if (submit && (!chosen.value.length || chosen.value.length > 100)) return ElMessage.warning('请勾选 1 至 100 个可发布的目标')
    saving.value = true
    try {
      const payload = { resourceId: resourceId.value, content: plan.value.content, version: plan.value.version }
      if (submit) {
        const message = chatMessage(date ? date.toLocaleString() : '立即排队', selectedRoutes.value)
        if (!await confirmFileAction('确认发布到 ' + chosen.value.length + ' 个目标', message, '确认发布')) return
        payload.targetIds = [...chosen.value]
        if (date) payload.scheduledAt = date.toISOString()
      }
      const result = await (submit ? submitTgPublish : saveTgPublishSelection)(payload)
      if (result.code !== 0) {
        await review(false)
        return
      }
      ElMessage.success(submit ? '已加入发布队列' : '已保存，未发送消息')
      visible.value = false
      emit(submit ? 'submitted' : 'saved')
    } finally { saving.value = false }
  }
  defineExpose({ open })
</script>

<style scoped>
  :global(.el-dialog.mg-dialog.publish-composer) { width: min(940px, 100vw - 24px) }
  :global(.publish-date .el-date-picker) { max-width: calc(100vw - 16px) }
  :global(.publish-date .el-date-picker .el-picker-panel__content) { width: auto }
  .publish-loading { padding: 60px 0; text-align: center }
  .publish-layout { display: grid; grid-template-columns: minmax(0, 1fr) minmax(0, 1.05fr); gap: 20px; font-size: 13px; overflow-wrap: anywhere; line-height: 1.55 }
  .publish-layout section { min-width: 0; overflow: auto; max-height: min(68vh, 720px); padding: 0 5px }
  .publish-layout h3 { color: var(--el-text-color-primary); margin: 0 0 14px; font-size: 14px; font-weight: 600 }
  .publish-layout h3, .publish-layout h4 { display: flex; justify-content: space-between; gap: 6px; align-items: baseline; flex-wrap: wrap }
  .publish-layout h3 span, .publish-layout h4 span { font-size: 12px; font-weight: 400; color: var(--mg-muted) }
  .publish-layout h4 { margin: 14px 0 6px; font-size: 13px; font-weight: 600; color: var(--mg-title) }
  .publish-layout small { display: block; color: var(--el-text-color-secondary); font-size: 12px; line-height: 1.6 }
  .publish-layout .el-form-item { margin-bottom: 10px }
  .publish-mode { width: 100%; margin-bottom: 4px }
  .publish-mode .el-radio-button { flex: 1 }
  .publish-mode :deep(.el-radio-button__inner) { width: 100%; font-size: 13px; padding-inline: 5px }
  .publish-mode :deep(.el-radio-button.is-active .el-radio-button__inner) { color: var(--mg-panel); background: var(--mg-accent); border-color: var(--mg-accent) }
  .source-text summary { color: var(--mg-muted); cursor: pointer; margin: 6px 0 10px; font-size: 12px }
  .photo-options, .album { display: grid; gap: 8px; margin: 8px 0; grid-template-columns: repeat(auto-fill, minmax(122px, 1fr)) }
  .photo-card { border: 1px solid var(--mg-line); border-radius: 7px; overflow: hidden; background: var(--mg-subtle) }
  .photo-thumb, .album > div { display: grid; position: relative; place-items: center; aspect-ratio: 1.6; overflow: hidden; background: var(--mg-hover); color: var(--mg-muted); font-size: 12px }
  .photo-card[data-role=''] .photo-thumb { opacity: .55 }
  .photo-roles { display: flex }
  .photo-roles button { flex: 1; height: 30px; cursor: pointer; padding: 0; color: var(--mg-muted); font-size: 12px; background: transparent; border: 0 }
  .photo-roles button:hover { background: var(--mg-hover) }
  .photo-roles button:focus-visible { outline: 2px solid var(--mg-title); outline-offset: -3px }
  .photo-roles button:disabled { cursor: default; opacity: .55 }
  .photo-roles button[aria-pressed=true] { color: var(--mg-panel); background: var(--mg-muted) }
  .photo-card[data-role='photoIds'] button[aria-pressed=true] { background: var(--mg-accent) }
  .photo-card[data-role='replyPhotoIds'] button[aria-pressed=true] { background: var(--mg-success) }
  .photo-options b { position: absolute; top: 5px; left: 5px; padding: 0 5px; background: #152337e6; color: #fff; border-radius: 4px; font-weight: 500; line-height: 18px }
  .photo-options img, .album img { position: absolute; width: 100%; height: 100%; object-fit: cover }
  .media-tools { display: flex; flex-wrap: wrap; justify-content: space-between; gap: 6px; margin: 6px 0 }
  .compose-settings .el-button { font-size: 12px; margin: 0 }
  .compose-settings .el-button.is-link:not(:disabled) { color: var(--mg-accent) }
  .compose-settings .el-button.is-link:hover { text-decoration: underline }
  .route-preview { padding: 12px; border: 1px solid var(--el-border-color); border-radius: 10px; margin-bottom: 12px }
  .route-preview.selected { border-color: var(--el-color-primary-light-5); background: var(--el-fill-color-extra-light) }
  .route-preview .el-checkbox { height: auto; white-space: normal; margin: 0 0 4px; display: flex }
  .route-preview :deep(.el-checkbox__label) { min-width: 0; line-height: 1.5; font-weight: 500 }
  .route-preview .album { grid-template-columns: repeat(auto-fit, minmax(80px, 1fr)); margin: 12px 0; gap: 3px }
  .route-preview .album > div { aspect-ratio: 1.25; max-height: 195px; width: 100%; border-radius: 6px }
  .route-preview .caption { white-space: pre-wrap; color: var(--el-text-color-primary); margin: 10px 0 }
  .route-preview details { font-size: 12px; border-top: 1px solid var(--el-border-color-lighter); padding-top: 8px }
  .route-preview summary { cursor: pointer; color: var(--el-color-primary) }
  .route-preview summary .chat-avatar { vertical-align: middle; margin-right: 5px }
  .reply-batch { margin-top: 8px; padding-left: 9px; border-left: 2px solid var(--mg-line); color: var(--mg-muted) }
  .reply-batch strong { font-weight: 500; color: var(--mg-title) }
  .route-preview .blocked { color: var(--el-color-warning); margin: 8px 0 0 }
  .route-empty { margin-top: 40px; color: var(--el-text-color-secondary) }
  .publish-controls { display: flex; gap: 8px; align-items: center; flex-wrap: wrap; justify-content: flex-end; width: 100% }
  .publish-controls :deep(.el-date-editor) { margin-right: auto; max-width: 100% }
  @media (max-width: 720px) {
    .publish-layout { display: block }
    .publish-layout section { max-height: none; overflow: visible; padding: 0 2px }
    .publish-layout .compose-targets { margin-top: 16px; padding-top: 16px; border-top: 1px solid var(--el-border-color) }
    .publish-controls :deep(.el-date-editor) { width: 100% }
    .publish-controls .el-button { padding-inline: 10px }
  }
</style>
