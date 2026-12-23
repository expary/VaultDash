<template>
  <el-dialog v-model="visible" class="mg-dialog" :title="(form.id ? '编辑' : '新增') + title" append-to-body align-center destroy-on-close
    :close-on-click-modal="false" :close-on-press-escape="!saving" :show-close="!saving" @closed="seq++">
    <el-form label-position="top" class="publish-form" :class="{ 'rule-form': section === 'rules' }" :disabled="saving" @submit.prevent="submit">
      <el-form-item label="所属 Bot" required>
        <el-select v-model="form.botRecordId" filterable placeholder="选择收录文件的 Bot" :disabled="!!form.id" @change="resetBot">
          <el-option v-for="b in bots" :key="b.ID" :label="b.label" :value="b.ID" />
        </el-select>
      </el-form-item>
      <p v-if="failed" class="tg-file-danger" role="alert">加载选项失败 <el-button link type="primary" @click="load">重试</el-button></p>
      <template v-if="section === 'targets'">
        <el-form-item label="群组或频道" required>
          <ChatSelect v-model="form.chatId" :items="groups" :loading="loading" placeholder="选择已核验的群或频道" :disabled="!!form.id" />
        </el-form-item>
        <p>仅显示此 Bot 已核验的聊天。频道请先绑定讨论组，并确保 Bot 在讨论组能收消息、发图片和视频。建议设为讨论组管理员。保存后可在详情查看绑定结果和目标编号。</p>
      </template>
      <el-form-item v-if="['categories', 'templates'].includes(section)" :label="section === 'categories' ? '分类名称' : '模板名称'" required>
        <el-input v-model.trim="form.name" :maxlength="section === 'categories' ? 32 : 64" :placeholder="section === 'categories' ? '例如 摄影，无需输入 #' : '例如 频道精选'" show-word-limit />
      </el-form-item>
      <p v-if="section === 'categories'">支持文字、数字、下划线和短横线。重命名后，新上传的合集需使用新标签。</p>
      <template v-if="section === 'templates'">
        <el-form-item label="发布方式">
          <el-radio-group v-model="form.mode" class="rule-timing template-mode">
            <el-radio-button value="media">图文混排</el-radio-button>
            <el-radio-button value="video">回复视频</el-radio-button>
            <el-radio-button value="link">分享链接</el-radio-button>
            <el-radio-button value="comment">评论私发</el-radio-button>
          </el-radio-group>
          <small v-if="form.mode === 'media'">可只发图文。超出主帖上限的图片、指定回复的图片和视频按入库顺序跟帖。同一相册的图片和视频一起发，单条仍单发。</small>
          <small v-if="form.mode === 'video'">主帖下仅回复视频，至少需要一个视频。所选视频保留入库时的顺序和分组。</small>
        </el-form-item>
        <CommentKeyword v-if="form.mode === 'comment'" v-model="form.commentKeyword" />
        <el-form-item label="主帖文案" required>
          <el-input v-model="form.body" type="textarea" :rows="4" maxlength="1024" show-word-limit />
          <div class="variables"><el-button v-for="tag in availableTags" :key="tag" link type="primary" @click="form.body += tag">{{ tag }}</el-button></div>
        </el-form-item>
        <p>用 {纯标题} 可隐藏标题中已识别的分类标签，保留其他文字。</p>
        <p v-if="form.mode === 'link'">文案需要包含 {链接}。使用合集最近创建且可领取的分享链接，不会在下方回复视频。</p>
        <p v-if="form.mode === 'comment' && form.body.includes('{链接}')" class="tg-file-danger" role="alert">请从主帖文案中删除 {链接}，避免公开分享。</p>
        <div class="limits">
          <el-form-item label="主帖图片上限"><el-input-number v-model="form.photoCount" :min="1" :max="10" :precision="0" /></el-form-item>
          <el-form-item v-if="['media', 'video'].includes(form.mode)" label="视频上限，0 为全部"><el-input-number v-model="form.videoLimit" :min="0" :max="1000" :precision="0" /></el-form-item>
          <el-form-item label="发送间隔（秒）"><el-input-number v-model="form.intervalSeconds" :min="1" :max="3600" :precision="0" /></el-form-item>
        </div>
        <el-checkbox v-model="form.protect">开启 Telegram 内容保护</el-checkbox>
      </template>
      <template v-if="section === 'rules'">
        <el-form-item label="发布目标" required>
          <ChatSelect v-model="form.targetId" kind="target" :items="targets" :loading="loading" :disabled="!!form.id" placeholder="每个目标可设置一条订阅" />
        </el-form-item>
        <el-form-item label="订阅分类" required>
          <el-checkbox v-model="form.allCategories">订阅全部分类（含以后新增的分类）</el-checkbox>
          <small v-if="form.allCategories">未分类的合集不会匹配此订阅。</small>
          <el-select v-else v-model="form.categoryIds" multiple filterable :multiple-limit="100" :loading="loading" placeholder="选择一个或多个分类，命中任意一个即可">
            <el-option v-for="opt in categories" :key="opt.ID" :label="opt.name" :value="opt.ID" />
          </el-select>
        </el-form-item>
        <el-form-item label="发布模板" required>
          <el-select v-model="form.templateId" filterable :loading="loading" placeholder="选择发布模板">
            <el-option v-for="opt in templates" :key="opt.ID" :label="opt.name" :value="opt.ID" />
          </el-select>
        </el-form-item>
        <p v-if="commentRule" :class="{ 'tg-file-danger': invalidTarget }">{{ invalidTarget ? '评论私发仅支持已绑定讨论组的频道。' : replyHint }}</p>
        <el-form-item label="发布时机">
          <el-radio-group v-model="timing" class="rule-timing">
            <el-radio-button value="manual">人工确认</el-radio-button>
            <el-radio-button value="immediate">立即发布</el-radio-button>
            <el-radio-button value="daily">定时定量</el-radio-button>
          </el-radio-group>
        </el-form-item>
        <p v-if="timing === 'manual'">在「待发布」中选择合集，确认后再发。</p>
        <template v-else>
          <section v-if="timing === 'daily'" class="schedule" aria-label="每日发布计划">
            <div class="slot headings"><span>每天（北京时间）</span><span>主帖数</span></div>
            <div v-for="(slot, i) in slots" :key="i" class="slot">
              <el-time-picker v-model="slot.time" format="HH:mm" value-format="HH:mm" placeholder="选择时间" :clearable="false" :aria-label="'发布时间 ' + (i + 1)" />
              <el-input-number v-model="slot.count" :min="1" :max="1000" :precision="0" controls-position="right" :aria-label="'主帖数 ' + (i + 1)" />
              <el-button link :icon="Delete" :disabled="slots.length === 1" :aria-label="'移除时间 ' + (i + 1)" @click="slots.splice(i, 1)" />
            </div>
            <div class="schedule-tools">
              <el-button link type="primary" :icon="Plus" :disabled="slots.length >= 24" @click="slots.push({ time: '', count: 1 })">添加时间</el-button>
              <span v-if="!invalidSchedule">每天最多 {{ dailyPosts(slots) }} 个主帖</span>
            </div>
            <div v-if="invalidSchedule" role="alert" class="tg-file-danger">{{ invalidSchedule }}</div>
            <small>一组预览图和文案算 1 帖，超出的合集顺延。{{ replyHint }}</small>
          </section>
          <p>新合集按上传时指定的目标或订阅分类自动发布。「仅入库」和历史合集除外。</p>
        </template>
      </template>
      <el-checkbox v-if="['targets', 'rules'].includes(section)" v-model="form.enabled">启用{{ title }}</el-checkbox>
    </el-form>
    <template #footer>
      <el-button :disabled="saving" @click="visible = false">取消</el-button>
      <el-button type="primary" :loading="saving" :disabled="loading || failed || !valid" @click="submit">{{ section === 'targets' && (!form.id || form.enabled) ? '核验并保存' : '保存' }}</el-button>
    </template>
  </el-dialog>
</template>

<script setup>
  import CommentKeyword from './comment-keyword.vue'
  import { validCommentKeyword } from '../utils/publish-replies'
  import { computed, ref } from 'vue'
  import { ElMessage } from 'element-plus'
  import { Delete, Plus } from '@element-plus/icons-vue'
  import { getTgBotGroupList } from '../api/tg-bot'
  import ChatSelect from './chat-select.vue'
  import { chatMessage } from '../utils/chat-display'
  import { onChatSync } from '../utils/chat-sync'
  import { getTgPublishCategoryList, getTgPublishTargetList, getTgPublishTemplateList } from '../api/tg-publish'
  import { confirmFileAction, fileOptions } from '../utils/file-library'
  import { dailyPosts, scheduleDescription, scheduleError } from '../utils/publish-schedule'

  defineOptions({ name: 'TgPublishEditor' })
  const props = defineProps({ section: String, title: String, save: Function })
  const emit = defineEmits(['saved'])
  const visible = ref(false), saving = ref(false), loading = ref(false), failed = ref(false)
  const bots = ref([]), groups = ref([]), targets = ref([]), categories = ref([]), templates = ref([])
  const form = ref({})
  const timing = ref('manual'), slots = ref([])
  const invalidSchedule = computed(() => timing.value === 'daily' && scheduleError(slots.value))
  const commentRule = computed(() => templates.value.find(t => t.ID === form.value.templateId)?.mode === 'comment')
  const invalidTarget = computed(() => commentRule.value && form.value.targetId && !targets.value.find(t => t.ID === form.value.targetId)?.discussionId)
  const replyHint = computed(() => {
    const template = templates.value.find(t => t.ID === form.value.templateId)
    if (commentRule.value) return '在本帖下评论「' + template.commentKeyword + '」后，Bot 私发本人专属链接。'
    if (template?.mode === 'link') return '当前模板只附分享链接。'
    const limit = template?.videoLimit
    const media = template?.mode === 'media' ? '图片和视频' : '视频'
    return media + '按入库顺序和分组回复，不占主帖数。' + (limit ? '当前模板只发前 ' + limit + ' 个视频，视频上限设为 0 可发全部。' : '视频上限为 0 时回复全部所选视频。')
  })
  const tags = ['{标题}', '{纯标题}', '{描述}', '{分类}', '{主图数}', '{回复图片数}', '{视频数}', '{大小}', '{链接}']
  const availableTags = computed(() => form.value.mode === 'comment' ? tags.filter(t => t !== '{链接}') : tags)
  let seq = 0
  const valid = computed(() => {
    const f = form.value
    if (!f.botRecordId) return false
    if (props.section === 'targets') return !!f.chatId && groups.value.some(g => g.chatId === f.chatId)
    if (props.section === 'rules') return !!(targets.value.some(t => t.ID === f.targetId) && (f.allCategories || f.categoryIds?.length) && f.templateId && !invalidTarget.value && !invalidSchedule.value)
    if (f.mode === 'comment' && (!validCommentKeyword(f.commentKeyword) || f.body?.includes('{链接}'))) return false
    if (props.section === 'templates') return !!(f.name && f.body?.trim() && f.photoCount && f.intervalSeconds && (f.mode !== 'link' || f.body.includes('{链接}')))
    return !!f.name
  })
  function open(options, row) {
    if (!options?.length) return ElMessage.warning('请先添加 Bot，或稍后重试')
    bots.value = options
    form.value = row ? { ...row, id: row.ID, commentKeyword: row.commentKeyword || '领取', categoryIds: [...(row.categoryIds || [])] } : {
      botRecordId: options.length === 1 ? options[0].ID : undefined, name: '', enabled: true, automatic: false, allCategories: false, categoryIds: [],
      mode: 'media', commentKeyword: '领取', body: '{标题}\n{描述}', photoCount: 3, videoLimit: 0, intervalSeconds: 3, protect: true
    }
    if (props.section === 'rules') {
      timing.value = !row?.automatic ? 'manual' : row.schedule?.length ? 'daily' : 'immediate'
      slots.value = row?.schedule?.length ? row.schedule.map(slot => ({ ...slot })) : [{ time: '09:00', count: 1 }]
    }
    visible.value = true
    load()
  }
  function resetBot() {
    Object.assign(form.value, { chatId: undefined, targetId: undefined, templateId: undefined, allCategories: false, categoryIds: [] })
    load()
  }
  onChatSync(id => {
    if (visible.value && id === form.value.botRecordId && ['targets', 'rules'].includes(props.section)) load(true)
  })
  async function load(refresh = false) {
    const current = ++seq
    const botRecordId = form.value.botRecordId
    failed.value = loading.value = false
    groups.value = targets.value = categories.value = templates.value = []
    if (!botRecordId) return
    loading.value = true
    try {
      if (props.section === 'targets') {
        if (form.value.id && refresh !== true) {
          groups.value = [form.value]
          return
        }
        const result = await getTgBotGroupList({ id: botRecordId })
        if (result.code !== 0) throw new Error('未能获取目标')
        if (current !== seq) return
        groups.value = result.data || []
        if (form.value.chatId && !groups.value.some(g => g.chatId === form.value.chatId)) {
          if (form.value.id) groups.value = [{ ...form.value, group: null }]
          else form.value.chatId = undefined
        }
      } else if (props.section === 'rules') {
        const choices = await Promise.all([getTgPublishTargetList, getTgPublishCategoryList, getTgPublishTemplateList].map(api => fileOptions(api, { botRecordId }, row => row)))
        if (current === seq) [targets.value, categories.value, templates.value] = choices
      }
    } catch {
      if (current === seq) failed.value = true
    } finally {
      if (current === seq) loading.value = false
    }
  }
  async function submit() {
    if (!valid.value || loading.value || saving.value || failed.value) return
    saving.value = true
    try {
      const f = { ...form.value }
      if (f.mode !== 'comment') delete f.commentKeyword
      if (props.section === 'rules') {
        f.automatic = timing.value !== 'manual'
        f.schedule = timing.value === 'daily' ? [...slots.value].sort((a, b) => a.time.localeCompare(b.time)) : []
        if (f.allCategories) f.categoryIds = []
      }
      if (props.section === 'rules' && f.automatic && f.enabled) {
        const scope = f.allCategories ? '所有已分类的新合集（包括以后新增的分类）' : '匹配所选分类的新合集'
        const when = f.schedule.length ? '按北京时间每天 ' + scheduleDescription(f.schedule) : '入库后立即发布，脚本指定时间时按指定时间发布'
        const target = targets.value.find(t => t.ID === f.targetId)
        const message = chatMessage(scope + '或上传时指定此目标的新合集将自动发往以下目标，无需逐次确认。' + when + '。', [target])
        if (!await confirmFileAction('启用自动发布', message, '启用并保存')) return
      }
      const result = await props.save(f)
      if (result.code !== 0) return
      visible.value = false
      ElMessage.success(props.title + '已保存')
      emit('saved')
    } finally { saving.value = false }
  }
  defineExpose({ open })
</script>

<style scoped>
  .publish-form { overflow-wrap: anywhere }
  .publish-form small { display: block; width: 100%; line-height: 1.6; color: var(--mg-muted) }
  .publish-form p { color: var(--el-text-color-secondary); font-size: 12px; line-height: 1.6; margin: 4px 0 12px }
  .publish-form .el-form-item { margin-bottom: 14px }
  .publish-form .variables, .publish-form .limits { display: flex; flex-wrap: wrap; gap: 6px 12px }
  .publish-form .variables { margin-top: 6px }
  .publish-form .variables .el-button { margin: 0; font-size: 12px }
  .publish-form .limits > * { flex: 1 1 134px; min-width: 0 }
  .publish-form .el-input-number { max-width: 100%; width: 100% }
  .publish-form .el-checkbox { display: flex; white-space: normal; height: auto; min-height: 32px }
  .rule-form .el-form-item { margin-bottom: 10px }
  .rule-timing :deep(.el-radio-button__inner) { padding-inline: clamp(8px, 3vw, 16px) }
  .template-mode { margin-bottom: 6px; display: grid; grid-template-columns: repeat(4, 1fr); width: 100% }
  .template-mode :deep(.el-radio-button .el-radio-button__inner) { width: 100%; padding-inline: 2px; font-size: clamp(12px, 3.2vw, 14px) }
  .publish-form p.tg-file-danger { color: var(--el-color-danger) }
  .rule-timing :deep(.el-radio-button.is-active .el-radio-button__inner) { color: var(--mg-panel); background-color: var(--mg-accent); border-color: var(--mg-accent) }
  .schedule { margin-bottom: 10px; padding: 10px; background: var(--mg-subtle); border-radius: var(--mg-radius) }
  .slot { display: grid; grid-template-columns: minmax(0, 1fr) minmax(0, 1fr) 26px; align-items: center; gap: 6px; margin-bottom: 6px }
  .slot.headings { font-size: 12px; color: var(--mg-muted) }
  .slot :deep(.el-date-editor.el-input) { width: 100%; min-width: 0 }
  .slot .el-input-number { min-width: 0 }
  .slot .el-button { height: 32px }
  .schedule-tools { display: flex; align-items: center; justify-content: space-between; flex-wrap: wrap; gap: 4px; margin: 8px 0 }
  .schedule .tg-file-danger { margin-bottom: 6px; font-size: 12px }
  .schedule small { font-size: 12px }
</style>
