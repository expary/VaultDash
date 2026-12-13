<template>
  <el-drawer class="mg-drawer" v-model="visible" size="min(660px, 100vw)" append-to-body destroy-on-close
    title="资源详情" :before-close="beforeClose" :close-on-click-modal="false">
    <el-skeleton v-if="loading" animated :rows="8" />
    <div v-else-if="!resource" class="tg-file-hint">无法读取资源信息 <el-button link type="primary" @click="reload">重试</el-button></div>
    <div v-else class="resource-detail">
      <h3 class="resource-name">{{ resource.title || '资源 #' + resource.ID }}</h3>
      <dl class="summary">
        <div><dt>资源编号</dt><dd>#{{ resource.ID }} · {{ RESOURCE_STATUS[resource.status] }}</dd></div>
        <div><dt>所属仓库</dt><dd>{{ botName }} / {{ resource.warehouseName }}</dd></div>
        <div><dt>上传者</dt><dd>{{ uploaderInfo(resource) }}</dd></div>
        <div><dt>文件类型</dt><dd>{{ kindNames(resource.kinds) }}</dd></div>
        <div><dt>收录统计</dt><dd>{{ count }} 个文件，{{ fileSize(size) }} · 成功领取 {{ resource.claims }} 次</dd></div>
        <div><dt>创建时间</dt><dd>{{ fileDate(resource.createdAt) }}</dd></div>
      </dl>
      <el-form label-position="top" :disabled="draft || saving" @submit.prevent="save">
        <el-form-item label="合集名称"><el-input v-model="form.title" maxlength="128" show-word-limit /></el-form-item>
        <el-form-item label="资源描述"><el-input v-model="form.description" :rows="2" type="textarea" maxlength="1000" show-word-limit placeholder="选填，领取时随合集信息展示" /></el-form-item>
      </el-form>
      <div class="heading">
        <h3>内容目录</h3>
        <el-button v-if="!draft" link type="primary" :disabled="!shares.length" @click="copyAppendCommand(shares[0]?.code)">复制追加命令</el-button>
      </div>
      <p v-if="draft" class="tg-file-hint mb-2">请在 Telegram 中继续收录或完成保存。</p>
      <p v-else class="tg-file-hint mb-2">
        拖动或使用箭头调整发送顺序。
        <template v-if="shares.length">上传管理员将追加命令发给 Bot，再发送文件和 /done。{{ shares.length > 1 ? '默认复制最新创建的分享 ID，追加会更新此合集的所有分享。' : '' }}</template>
        <template v-else>请先在下方新建分享，再复制追加命令。</template>
      </p>
      <ol class="item-list">
        <li v-for="(item, i) in items" :key="item.ID" :draggable="!draft && !saving" :class="{ over: dragOver === i }"
          @dragstart="begin($event, i)" @dragover.prevent="dragOver = i" @drop.prevent="move(drag, i)" @dragend="end">
          <span class="item-number">{{ i + 1 }}</span>
          <div class="min-w-0 flex-1">
            <p class="item-label" :title="label(item)">{{ label(item) }}</p>
            <div class="tg-file-hint flex flex-wrap gap-x-2">
              <span>{{ FILE_KINDS[item.kind] || item.kind }}</span>
              <span v-if="item.kind !== 'text'">{{ fileSize(item.fileSize) }}</span>
              <span v-if="item.mediaGroupId">相册 {{ albums.get(item.mediaGroupId) }}</span>
            </div>
            <p v-if="item.caption && item.fileName" class="tg-file-hint caption">{{ item.caption }}</p>
          </div>
          <div v-if="!draft" class="item-actions">
            <el-button :icon="ArrowUp" text size="small" :disabled="!i || saving" aria-label="上移" @click="move(i, i-1)" />
            <el-button :icon="ArrowDown" text size="small" :disabled="i === items.length-1 || saving" aria-label="下移" @click="move(i, i+1)" />
            <el-button :icon="Delete" text size="small" type="danger" :disabled="items.length < 2 || saving" aria-label="移除内容" @click="items.splice(i, 1)" />
          </div>
        </li>
      </ol>
      <p v-if="!items.length" class="tg-file-hint">等待管理员发送文件。</p>
      <template v-if="!draft">
        <div class="heading mt-5">
          <h3>分享链接</h3>
          <el-button link type="primary" :disabled="dirty || resource.status !== 'ready'" @click="editor.open(resource)">新建分享</el-button>
        </div>
        <div v-for="share in shares" :key="share.ID" class="share-row">
          <span class="truncate flex-1" :title="share.url">{{ share.code }}</span>
          <el-tag :type="shareState(share).type" size="small">{{ shareState(share).label }}</el-tag>
          <el-button link type="primary" :disabled="!share.url" @click="copyFileText(share.url)">复制链接</el-button>
          <a v-if="share.url && shareState(share).type === 'success' && resource.status === 'ready'" :href="share.url" target="_blank" rel="noopener noreferrer" @click.prevent="preview(share)">预览领取</a>
        </div>
        <p v-if="!shares.length" class="tg-file-hint">此合集尚无分享链接。</p>
      </template>
    </div>
    <template #footer>
      <el-button :disabled="saving" @click="beforeClose(() => visible = false)">关闭</el-button>
      <el-button v-if="resource && !draft" type="primary" :loading="saving" :disabled="!dirty || !form.title.trim()" @click="save">保存修改</el-button>
    </template>
  </el-drawer>
  <ShareEditor ref="editor" @saved="reload" />
</template>
<script setup>
  import { ref, computed } from 'vue'
  import { ElMessage } from 'element-plus'
  import { ArrowUp, ArrowDown, Delete } from '@element-plus/icons-vue'
  import { getTgResource, updateTgResource } from '../api/tg-file'
  import { FILE_KINDS, RESOURCE_STATUS, fileSize, fileDate, kindNames, uploaderInfo, copyFileText, copyAppendCommand, confirmFileAction, shareState } from '../utils/file-library'
  import ShareEditor from '../form/share-editor.vue'
  defineOptions({ name: 'TgResourceDetail' })
  const emit = defineEmits(['saved'])
  const botName = ref('')
  const visible = ref(false), loading = ref(false), saving = ref(false), id = ref(), editor = ref()
  const resource = ref(), items = ref([]), shares = ref([]), form = ref({}), original = ref([])
  const drag = ref(), dragOver = ref()
  const draft = computed(() => resource.value?.status === 'draft')
  const count = computed(() => items.value.filter(item => item.kind !== 'text').length)
  const size = computed(() => items.value.reduce((sum, item) => sum + item.fileSize, 0))
  const albums = computed(() => {
    const groups = new Map()
    for (const item of items.value) if (item.mediaGroupId && !groups.has(item.mediaGroupId)) groups.set(item.mediaGroupId, groups.size + 1)
    return groups
  })
  const changed = computed(() => items.value.length !== original.value.length || items.value.some((item, i) => item.ID !== original.value[i]))
  const dirty = computed(() => !!resource.value && (changed.value || form.value.title !== resource.value.title || form.value.description !== resource.value.description))
  const label = (item) => item.fileName || item.text || item.caption || FILE_KINDS[item.kind] || item.kind
  let seq = 0
  function open(row, bot) { botName.value = bot; id.value = row.ID; visible.value = true; reload() }
  async function reload() {
    const current = ++seq
    resource.value = null
    loading.value = true
    const res = await getTgResource({ id: id.value }).catch(() => null)
    if (seq !== current) return
    loading.value = false
    if (res?.code !== 0) return
    resource.value = res.data.resource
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
    if (Number.isInteger(from) && from !== to && !draft.value && !saving.value) items.value.splice(to, 0, items.value.splice(from, 1)[0])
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
    if (saving.value || draft.value || !dirty.value) return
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
  .resource-detail { font-size:14px; color:var(--el-text-color-primary) }
  .heading,.share-row,.item-list li,.item-actions { display:flex; align-items:center; gap:10px }
  .resource-name { font-size: 15px; font-weight: 600; margin: 0 0 10px; overflow-wrap: anywhere }
  .summary { background: var(--el-fill-color-light); border-radius: 8px; margin: 0 0 16px; padding: 12px; font-size: 13px; overflow-wrap: anywhere }
  .summary > div { display: grid; grid-template-columns: 5em minmax(0, 1fr); gap: 8px; line-height: 1.8 }
  .summary dt { color: var(--el-text-color-regular) }
  .summary dd { margin: 0 }
  .heading { justify-content:space-between; margin-bottom:8px }
  .heading h3 { font-size:15px; font-weight:600 }
  .item-list { list-style:none; padding:0; margin:0 }
  .item-list li,.share-row { border-bottom:1px solid var(--el-border-color-lighter); padding:12px 0 }
  .item-list li[draggable=true] {cursor:grab}
  .item-list li.over { background:var(--el-color-primary-light-9) }
  .item-number { min-width:22px; font-size:13px; color:var(--el-text-color-secondary); font-variant-numeric:tabular-nums }
  .item-actions {gap:0}
  .item-actions .el-button {margin:0; padding:5px}
  .item-label,.caption { overflow-wrap:anywhere; white-space:pre-wrap; max-height:9em; overflow:auto; line-height:1.55 }
  .share-row { flex-wrap:wrap; font-size:13px }
  .share-row a {color:var(--el-color-primary)}
</style>
