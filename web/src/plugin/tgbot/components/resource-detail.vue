<template>
  <el-drawer class="mg-drawer mg-wide" v-model="visible" size="var(--mg-drawer-width)" append-to-body destroy-on-close
    :title="'资源详情 #' + id" :before-close="beforeClose" :close-on-click-modal="false">
    <el-skeleton v-if="loading" animated :rows="8" />
    <div v-else-if="!resource" class="tg-file-hint">无法读取资源信息 <el-button link type="primary" @click="reload">重试</el-button></div>
    <div v-else class="resource-detail">
      <header class="mg-summary" :class="{ editing: tab === 'info' && !readOnly }">
        <div class="mg-summary-main">
          <h3 class="mg-summary-title" v-if="tab !== 'info' || readOnly">{{ form.title || '资源 #' + resource.ID }}</h3>
          <p class="mg-caption stats">
            <span class="mg-status" :data-type="readOnly ? 'warning' : resource.status === 'ready' ? 'success' : 'info'">{{ RESOURCE_STATUS[resource.status] }}</span>
            <span>{{ count }} 个文件 · {{ fileSize(size) }}</span><span>成功领取 {{ resource.claims }} 次</span>
          </p>
        </div>
        <div v-if="!readOnly && tab === 'catalog'" class="catalog-tools">
          <el-button v-if="shares.length" link type="primary" aria-label="复制追加命令" title="复制追加命令" @click="copyAppendCommand(shares[0].code)"><el-icon><CopyDocument /></el-icon><span class="copy-label">复制追加命令</span></el-button>
          <el-popover trigger="click" placement="bottom-end" :width="248">
            <template #reference><el-button text circle :icon="QuestionFilled" aria-label="目录操作说明" /></template>
            拖动或使用箭头调整顺序，点文件名查看全文。
            <template v-if="shares.length">将追加命令发给 Bot，上传后发送 /done。{{ shares.length > 1 ? '默认使用最新的分享 ID，追加会更新此合集的所有分享。' : '' }}</template>
            <template v-else>请先在「分享链接」新建分享，再复制追加命令。</template>
          </el-popover>
        </div>
      </header>
      <el-tabs v-model="tab" class="mg-tabs">
        <el-tab-pane name="catalog">
          <template #label>内容目录<span class="mg-count">{{ items.length }}</span></template>
          <p v-if="draft" class="mg-caption">请在 Telegram 中继续收录或完成保存。</p>
          <p v-if="deleting" class="mg-caption">此前删除未完成。可返回列表清理后台记录，Telegram 消息会保留。</p>
          <div v-if="items.length" class="catalog">
            <div class="file-grid file-header" aria-hidden="true">
              <span>#</span><span>文件名 / 内容</span><span>类型</span><span class="bytes">大小</span>
              <span v-if="albums.size" class="album">相册</span><span v-if="!readOnly" class="item-actions">操作</span>
            </div>
            <ol class="item-list">
              <li v-for="(item, i) in items" :key="item.ID" :draggable="!readOnly && !saving" :class="{ over: dragOver === i }"
                @dragstart="begin($event, i)" @dragover.prevent="drag != null && (dragOver = i)" @drop.prevent="move(drag, i)" @dragend="end">
                <div class="file-grid">
                  <span class="item-number">{{ i + 1 }}</span>
                  <button type="button" class="item-label" :title="label(item)" :aria-expanded="expanded === item.ID"
                    @click="expanded = expanded === item.ID ? null : item.ID">
                    <span>{{ label(item) }}</span><el-icon v-if="item.caption && item.fileName" aria-label="有说明"><ChatDotSquare /></el-icon>
                  </button>
                  <FileKind :kinds="[item.kind]" />
                  <span class="bytes">{{ item.kind === 'text' ? '—' : fileSize(item.fileSize) }}</span>
                  <span v-if="albums.size" class="album">{{ albums.get(item.mediaGroupId) || '—' }}</span>
                  <div v-if="!readOnly" class="item-actions">
                    <el-button :icon="ArrowUp" text size="small" title="上移" :disabled="!i || saving" aria-label="上移" @click="move(i, i-1)" />
                    <el-button :icon="ArrowDown" text size="small" title="下移" :disabled="i === items.length-1 || saving" aria-label="下移" @click="move(i, i+1)" />
                    <el-button :icon="Delete" text size="small" title="移除内容" type="danger" :disabled="items.length < 2 || saving" aria-label="移除内容" @click="items.splice(i, 1)" />
                  </div>
                </div>
                <div v-if="expanded === item.ID" class="item-info">
                  <p>{{ label(item) }}</p>
                  <p v-if="item.caption && item.fileName">{{ item.caption }}</p>
                  <p class="mg-caption">{{ FILE_KINDS[item.kind] || item.kind }}<template v-if="item.kind !== 'text'"> · {{ fileSize(item.fileSize) }}</template><template v-if="item.mediaGroupId"> · 相册 {{ albums.get(item.mediaGroupId) }}</template></p>
                </div>
              </li>
            </ol>
          </div>
          <p v-else class="mg-caption">等待管理员发送文件。</p>
        </el-tab-pane>
        <el-tab-pane v-if="!readOnly" name="shares">
          <template #label>分享链接<span class="mg-count">{{ shares.length }}</span></template>
          <div class="share-heading">
            <span class="mg-caption">{{ dirty ? '请先保存修改，再新建分享。' : shares.length ? '预览领取会计入领取次数。' : '此合集尚无分享链接。' }}</span>
            <el-button size="small" type="primary" :disabled="dirty || resource.status !== 'ready'" @click="editor.open(resource)">新建分享</el-button>
          </div>
          <div v-for="share in shares" :key="share.ID" class="share-row">
            <span class="share-code" :title="share.url">{{ share.code }}</span>
            <span class="mg-status" :data-type="shareState(share).type">{{ shareState(share).label }}</span>
            <el-button link type="primary" :disabled="!share.url" @click="copyFileText(share.url)">复制链接</el-button>
            <a v-if="share.url && shareState(share).type === 'success' && resource.status === 'ready'" :href="share.url" target="_blank" rel="noopener noreferrer" @click.prevent="preview(share)">预览领取</a>
          </div>
        </el-tab-pane>
        <el-tab-pane label="合集资料" name="info">
          <el-form v-if="!readOnly" label-position="top" :disabled="saving" @submit.prevent="save">
            <el-form-item label="合集名称" required><el-input v-model="form.title" maxlength="128" show-word-limit /></el-form-item>
            <el-form-item label="资源描述"><el-input v-model="form.description" :rows="3" type="textarea" maxlength="1000" show-word-limit placeholder="选填，领取时随合集信息展示" /></el-form-item>
          </el-form>
          <p v-else class="draft-description">{{ resource.description }}</p>
          <RecordFields :fields="[
            ['所属 Bot', botName], ['所属仓库', resource.warehouseName], ['上传者', uploaderInfo(resource)],
            ['创建时间', fileDate(resource.createdAt)], ['文件类型', kindNames(resource.kinds), 'wide']
          ]">
            <template #所属仓库="{ value }"><ChatLabel :group="warehouse?.group" :label="value" wrap /></template>
          </RecordFields>
        </el-tab-pane>
      </el-tabs>
    </div>
    <template #footer>
      <span v-if="dirty" class="dirty" role="status">{{ form.title?.trim() ? '有未保存的修改' : '请填写合集名称' }}</span>
      <el-button :disabled="saving" @click="beforeClose(() => visible = false)">关闭</el-button>
      <el-button v-if="resource && !readOnly" type="primary" :loading="saving" :disabled="!dirty || !form.title.trim()" @click="save">保存修改</el-button>
    </template>
  </el-drawer>
  <ShareEditor ref="editor" @saved="reload" />
</template>
<script setup>
  import { ref, computed } from 'vue'
  import { ElMessage } from 'element-plus'
  import { ArrowUp, ArrowDown, Delete, ChatDotSquare, CopyDocument, QuestionFilled } from '@element-plus/icons-vue'
  import { getTgResource, updateTgResource } from '../api/tg-file'
  import { FILE_KINDS, RESOURCE_STATUS, fileSize, fileDate, kindNames, uploaderInfo, copyFileText, copyAppendCommand, confirmFileAction, shareState } from '../utils/file-library'
  import FileKind from './file-kind.vue'
  import RecordFields from '@/components/management/record-fields.vue'
  import ShareEditor from '../form/share-editor.vue'
  import ChatLabel from './chat-label.vue'
  defineOptions({ name: 'TgResourceDetail' })
  const emit = defineEmits(['saved'])
  const botName = ref(''), tab = ref('catalog'), expanded = ref(null)
  const visible = ref(false), loading = ref(false), saving = ref(false), id = ref(), editor = ref()
  const resource = ref(), items = ref([]), shares = ref([]), form = ref({}), original = ref([])
  const props = defineProps({ warehouses: Array })
  const warehouse = computed(() => props.warehouses?.find(w => w.ID === resource.value?.warehouseId))
  const drag = ref(), dragOver = ref()
  const draft = computed(() => resource.value?.status === 'draft')
  const deleting = computed(() => resource.value?.status === 'deleting')
  const readOnly = computed(() => draft.value || deleting.value)
  const count = computed(() => items.value.filter(item => item.kind !== 'text').length)
  const size = computed(() => items.value.reduce((sum, item) => sum + (item.fileSize || 0), 0))
  const albums = computed(() => {
    const groups = new Map()
    for (const item of items.value) if (item.mediaGroupId && !groups.has(item.mediaGroupId)) groups.set(item.mediaGroupId, groups.size + 1)
    return groups
  })
  const changed = computed(() => items.value.length !== original.value.length || items.value.some((item, i) => item.ID !== original.value[i]))
  const dirty = computed(() => !!resource.value && (changed.value || form.value.title !== resource.value.title || form.value.description !== resource.value.description))
  const label = (item) => item.fileName || item.text || item.caption || FILE_KINDS[item.kind] || item.kind
  let seq = 0
  function open(row, bot) {
    tab.value = 'catalog'
    botName.value = bot
    id.value = row.ID
    visible.value = true
    reload()
  }
  async function reload() {
    const current = ++seq
    end()
    expanded.value = null
    resource.value = null
    loading.value = true
    const res = await getTgResource({ id: id.value }).catch(() => null)
    if (seq !== current) return
    loading.value = false
    if (res?.code !== 0) return
    resource.value = res.data.resource
    if (readOnly.value && tab.value === 'shares') tab.value = 'catalog'
    items.value = res.data.items || []
    shares.value = res.data.shares || []
    original.value = items.value.map(item => item.ID)
    form.value = { title: resource.value.title, description: resource.value.description }
  }
  function begin(event, i) {
    drag.value = i
    event.dataTransfer.setData('text/plain', String(i))
    event.dataTransfer.effectAllowed = 'move'
  }
  function end() { drag.value = dragOver.value = undefined }
  function move(from, to) {
    if (Number.isInteger(from) && from !== to && !readOnly.value && !saving.value) items.value.splice(to, 0, items.value.splice(from, 1)[0])
    end()
  }
  async function preview(share) {
    if (await confirmFileAction('打开 Telegram', '在 Bot 中开始领取会实际发送文件，并计入该链接的领取次数。', '继续')) window.open(share.url, '_blank', 'noopener,noreferrer')
  }
  async function beforeClose(done) {
    if (saving.value) return
    if (dirty.value && !await confirmFileAction('放弃修改', '未保存的标题、描述和目录调整将丢失。')) return
    seq++
    done()
  }
  async function save() {
    if (saving.value || readOnly.value || !dirty.value || !form.value.title.trim()) return
    const removed = original.value.length - items.value.length
    if (removed && !await confirmFileAction('移除内容', '将从合集中移除 ' + removed + ' 项，保留仓库原件。')) return
    const data = { ...form.value, title: form.value.title.trim(), id: id.value, status: resource.value.status, updatedAt: resource.value.updatedAt }
    if (changed.value) data.itemIds = items.value.map(item => item.ID)
    saving.value = true
    try {
      const res = await updateTgResource(data).catch(() => null)
      if (res?.code !== 0) return
      ElMessage.success('合集已更新，原分享链接保持有效')
      emit('saved')
      await reload()
    } finally { saving.value = false }
  }
  defineExpose({ open })
</script>
<style scoped>
  .resource-detail { container-type: inline-size }
  .resource-detail .editing { min-height: 45px }
  .stats, .catalog-tools, .item-actions, .share-heading, .share-row { display: flex; align-items: center; gap: 10px }
  .stats { flex-wrap: wrap; row-gap: 2px }
  .catalog-tools { gap: 2px }
  .copy-label { margin-left: 4px }
  .catalog-tools .el-button { font-size: 13px; margin: 0 }
  .mg-caption + .catalog { margin-top: 8px }
  .catalog { border: 1px solid var(--mg-line); border-radius: var(--mg-radius); overflow: hidden }
  .file-grid {
    display: grid;
    grid-template-columns: 26px minmax(0, 1fr) 48px;
    grid-auto-flow: column;
    grid-auto-columns: max-content;
    align-items: center;
    gap: 10px;
    min-height: 41px;
    padding: 0 10px;
    font-size: 13px;
  }
  .file-header { background: var(--mg-subtle); min-height: 32px; color: var(--mg-muted); font-size: 12px }
  .file-header > :nth-child(3), .album { text-align: center }
  .album { width: 42px }
  .bytes { width: 78px; text-align: right; white-space: nowrap; font-size: 12px }
  .item-list { list-style: none; padding: 0; margin: 0 }
  .item-list li, .share-row { border-top: 1px solid var(--mg-line) }
  .item-list li[draggable=true] { cursor: grab }
  .item-list li:is(:hover, .over) { background: var(--mg-hover) }
  .item-list li.over { box-shadow: inset 0 2px var(--mg-accent) }
  .item-number, .album { font-size: 12px; color: var(--mg-muted) }
  .item-label { display: flex; align-items: center; gap: 5px; cursor: pointer; text-align: left; font: inherit; color: var(--mg-title); background: none; border: 0; padding: 5px 0; min-width: 0 }
  .item-label:is(:hover,[aria-expanded=true]), .share-row a { color: var(--mg-accent) }
  .item-label span { overflow: hidden; text-overflow: ellipsis; white-space: nowrap }
  .item-label .el-icon { flex: none; color: var(--mg-muted) }
  .item-info { padding: 0 12px 10px 46px; white-space: pre-wrap; overflow-wrap: anywhere; user-select: text }
  .item-actions { width: 92px; gap: 1px; justify-content: center }
  .item-actions .el-button { margin: 0; width: 30px; height: 30px; padding: 0; font-size: 14px }
  .item-actions .el-button--danger:not(.is-disabled) { color: var(--mg-danger) }
  .share-row { flex-wrap: wrap; padding: 10px 0 }
  .share-code { flex: 1; min-width: 0; color: var(--mg-title); user-select: text }
  .share-heading { justify-content: space-between; margin-bottom: 12px }
  .draft-description { white-space: pre-wrap; margin-bottom: 12px }
  .dirty { font-size: 12px; color: var(--mg-warning); margin-right: auto }
  @container (max-width: 510px) {
    .album { display: none }
    .file-grid { gap: 6px; padding-inline: 6px }
    .share-code { flex: 1 0 100% }
    .resource-detail .mg-summary { display: grid; grid-template-columns: minmax(0, 1fr) auto; gap: 4px 8px }
    .resource-detail .mg-summary-main { display: contents }
    .resource-detail .stats { grid-column: 1 / -1; grid-row: 2 }
    .catalog-tools { grid-column: 2; grid-row: 1 }
    .catalog-tools .copy-label { display: none }
    .catalog-tools .el-button { width: 30px; height: 30px; font-size: 15px }
  }
  @container (max-width: 415px) {
    .bytes { display: none }
    .file-grid { grid-template-columns: 20px minmax(0, 1fr) 48px; gap: 4px }
    .item-info { padding-left: 30px }
  }
</style>
