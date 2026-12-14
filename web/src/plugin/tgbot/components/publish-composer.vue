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
          <el-form-item label="资源分类">
            <el-select v-model="content.categoryIds" filterable multiple :multiple-limit="100" placeholder="选择分类以匹配目标">
              <el-option v-for="c in plan.categories" :key="c.ID" :label="c.name" :value="c.ID" />
            </el-select>
            <small v-if="!plan.categories.length">请先在「资源分类」为这个 Bot 创建分类。</small>
          </el-form-item>
          <el-form-item label="发布标题"><el-input v-model="content.title" maxlength="128" show-word-limit /></el-form-item>
          <el-form-item label="描述"><el-input v-model="content.description" type="textarea" :rows="2" maxlength="1000" show-word-limit /></el-form-item>
          <h4>预览图 · {{ content.photoIds.length }} / 10</h4>
          <small>支持 Telegram 图片和不超过 10 MiB 的 JPG、PNG 文档。</small>
          <small v-if="!photos.length">没有可用的预览图，请先向原合集追加图片。</small>
          <template v-else>
            <small>依次点击图片设置顺序。取消后再选可移至末尾。</small>
            <div class="photo-options">
              <button v-for="item in photos.slice(0, photoLimit)" :key="item.ID" type="button" :aria-label="'预览图 ' + item.position" :title="item.name"
                :aria-pressed="content.photoIds.includes(item.ID)" :disabled="saving || (!content.photoIds.includes(item.ID) && content.photoIds.length >= 10)" @click="togglePhoto(item.ID)">
                <img v-if="thumbnails[item.ID]" :src="thumbnails[item.ID]" alt="" />
                <span v-else>{{ thumbnails[item.ID] === '' ? '图片 #' + item.position : '加载中' }}</span>
                <b v-if="content.photoIds.includes(item.ID)">{{ content.photoIds.indexOf(item.ID) + 1 }}</b>
              </button>
            </div>
            <el-button v-if="photos.length > photoLimit" link type="primary" @click="morePhotos">更多预览图</el-button>
          </template>
          <h4>回复视频 · {{ content.videoIds.length }} / {{ videos.length }}</h4>
          <small>支持 Telegram 视频和不超过 2000 MiB 的 MP4 文档。</small>
          <el-select v-if="videos.length" v-model="content.videoIds" multiple filterable collapse-tags :max-collapse-tags="2" :multiple-limit="1000" placeholder="按选择顺序回复视频">
            <el-option v-for="item in videos" :key="item.ID" :value="item.ID" :label="label(item)" />
          </el-select>
          <small v-else>没有可回复的视频，仍可使用链接模板。</small>
          <div v-if="videos.length" class="video-tools">
            <el-button link type="primary" @click="content.videoIds = videos.slice(0, 1000).map(item => item.ID)">按原顺序选取</el-button>
            <el-button link @click="content.videoIds = []">清空</el-button>
          </div>
        </el-form>
      </section>
      <section class="compose-targets" aria-label="目标预览">
        <h3>目标预览 <span>已选 {{ chosen.length }} / {{ available.length }}</span></h3>
        <small v-if="available.length > 100">每次最多选择 100 个目标，可分批提交。</small>
        <p v-if="failed" role="alert">预览失败，请检查内容。<el-button link type="primary" @click="review(false)">重试</el-button></p>
        <p v-else-if="!content.title.trim()">请填写发布标题。</p>
        <p v-else-if="!fresh" role="status">正在重新匹配目标…</p>
        <p v-else-if="!plan.routes.length" class="route-empty">{{ content.categoryIds.length ? '没有匹配的订阅，请检查该 Bot 的分发规则。' : '先选择资源分类，查看会发到哪些群组和频道。' }}</p>
        <template v-else>
          <article v-for="r in plan.routes" :key="r.targetId" class="route-preview" :class="{ selected: chosen.includes(r.targetId) }">
            <el-checkbox :model-value="chosen.includes(r.targetId)" :disabled="!!r.blocked || saving || (!chosen.includes(r.targetId) && chosen.length >= 100)" @change="toggleTarget(r.targetId, $event)">{{ r.targetTitle }}</el-checkbox>
            <small>{{ r.discussionId ? '频道' : '群组' }} {{ r.chatId }} · {{ r.templateName }} · {{ r.categories.join('、') }}</small>
            <p v-if="r.blocked" class="blocked">{{ r.blocked }}</p>
            <template v-else>
              <div class="album">
                <div v-for="id in r.photoIds" :key="id"><img v-if="thumbnails[id]" :src="thumbnails[id]" alt="" /><span v-else>图 #{{ byId[id]?.position }}</span></div>
              </div>
              <div class="caption">{{ r.caption }}</div>
              <details v-if="r.videoIds.length">
                <summary>{{ r.discussionId ? '讨论组「' + r.discussionTitle + '」评论' : '群内回复预览图' }} · {{ r.videoIds.length }} 个视频</summary>
                <div v-for="id in r.videoIds" :key="id">{{ label(byId[id]) }}</div>
              </details>
              <small v-else>仅发布预览图和分享链接</small>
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
  import { computed, onBeforeUnmount, ref, watch } from 'vue'
  import { ElMessage } from 'element-plus'
  import { confirmFileAction, fileSize } from '../utils/file-library'
  import { previewTgPublish, getTgPublishThumbnail, saveTgPublishSelection, submitTgPublish } from '../api/tg-publish'

  defineOptions({ name: 'TgPublishComposer' })
  const emit = defineEmits(['submitted', 'saved'])
  const visible = ref(false), saving = ref(false), failed = ref(false)
  const resourceId = ref(), bot = ref(''), plan = ref(), content = ref(), scheduledAt = ref()
  const chosen = ref([]), thumbnails = ref({}), photoLimit = ref(12), checked = ref('')
  const media = computed(() => plan.value?.media || [])
  const photos = computed(() => media.value.filter(item => item.kind === 'photo'))
  const videos = computed(() => media.value.filter(item => item.kind === 'video'))
  const byId = computed(() => Object.fromEntries(media.value.map(item => [item.ID, item])))
  const available = computed(() => plan.value?.routes.filter(r => !r.blocked).map(r => r.targetId) || [])
  const fresh = computed(() => !!checked.value && checked.value === JSON.stringify(content.value) && !failed.value)
  const label = item => item ? '#' + item.position + ' ' + item.name + ' · ' + fileSize(item.fileSize) : '文件已变更'
  let seq = 0, session = 0, timer
  function stop() {
    seq++
    session++
    clearTimeout(timer)
  }
  onBeforeUnmount(stop)
  function open(row, name) {
    stop()
    bot.value = name
    resourceId.value = row.ID
    checked.value = ''
    plan.value = content.value = scheduledAt.value = undefined
    thumbnails.value = {}
    chosen.value = []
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
    chosen.value = enabled ? [...chosen.value, id] : chosen.value.filter(value => value !== id)
  }
  function togglePhoto(id) {
    const ids = content.value.photoIds
    const i = ids.indexOf(id)
    if (i >= 0) ids.splice(i, 1)
    else if (ids.length < 10) ids.push(id)
  }
  async function review(initial) {
    const current = ++seq
    failed.value = false
    checked.value = ''
    try {
      const res = await previewTgPublish({ resourceId: resourceId.value, content: initial ? undefined : content.value })
      if (current !== seq) return
      if (res.code !== 0) throw new Error('预览失败')
      plan.value = res.data
      const data = plan.value.content
      if (initial) {
        content.value = { ...data, photoIds: data.photoIds || [], videoIds: data.videoIds || [], categoryIds: data.categoryIds || [] }
        fetchPhotos([...content.value.photoIds, ...photos.value.slice(0, photoLimit.value).map(item => item.ID)])
      }
      chosen.value = initial ? available.value.slice(0, 100) : chosen.value.filter(id => available.value.includes(id))
      checked.value = JSON.stringify(content.value)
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
    if (value.title.trim()) timer = setTimeout(() => review(false), 300)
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
        const names = plan.value.routes.filter(r => chosen.value.includes(r.targetId)).map(r => r.targetTitle).join('、')
        if (!await confirmFileAction('确认发布到 ' + chosen.value.length + ' 个目标', (date ? date.toLocaleString() : '立即排队') + ' · ' + names, '确认发布')) return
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
  .publish-layout h3 span { float: right; font-size: 12px; font-weight: 400; color: var(--el-text-color-secondary) }
  .publish-layout h4 { margin: 16px 0 6px; font-size: 13px; font-weight: 500 }
  .publish-layout small { display: block; color: var(--el-text-color-secondary); font-size: 12px; line-height: 1.6 }
  .photo-options, .album { display: grid; gap: 5px; margin: 8px 0; grid-template-columns: repeat(auto-fill, minmax(70px, 1fr)) }
  .photo-options button, .album > div { display: grid; position: relative; place-items: center; aspect-ratio: 1.3; border: 0; border-radius: 6px; padding: 0; overflow: hidden; background: var(--el-fill-color); color: var(--el-text-color-secondary); font-size: 12px }
  .photo-options button { cursor: pointer }
  .photo-options button:disabled { cursor: default; opacity: .6 }
  .photo-options button[aria-pressed=true] { outline: 2px solid var(--el-color-primary); outline-offset: -2px }
  .photo-options b { position: absolute; top: 4px; right: 4px; padding: 0 5px; background: #19263c; color: #fff; border-radius: 6px; font-weight: 500; line-height: 18px }
  .photo-options img, .album img { position: absolute; width: 100%; height: 100%; object-fit: cover }
  .video-tools { display: flex; justify-content: space-between; margin: 5px 0 }
  .video-tools .el-button { font-size: 12px }
  .route-preview { padding: 12px; border: 1px solid var(--el-border-color); border-radius: 10px; margin-bottom: 12px }
  .route-preview.selected { border-color: var(--el-color-primary-light-5); background: var(--el-fill-color-extra-light) }
  .route-preview .el-checkbox { height: auto; white-space: normal; margin: 0 0 4px; display: flex }
  .route-preview :deep(.el-checkbox__label) { min-width: 0; line-height: 1.5; font-weight: 500 }
  .route-preview .album { grid-template-columns: repeat(auto-fit, minmax(80px, 1fr)); margin: 12px 0; gap: 3px }
  .route-preview .album > div { aspect-ratio: 1.25; max-height: 195px; width: 100% }
  .route-preview .caption { white-space: pre-wrap; color: var(--el-text-color-primary); margin: 10px 0 }
  .route-preview details { font-size: 12px; border-top: 1px solid var(--el-border-color-lighter); padding-top: 8px }
  .route-preview summary { cursor: pointer; color: var(--el-color-primary) }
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
