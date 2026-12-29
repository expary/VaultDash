<template>
  <FileList ref="list" class="tg-resources" :columns="columns" title="资源管理" description="点击名称查看目录、调整顺序或管理分享。"
    placeholder="标题、描述或资源编号" :icon="Files" :states="RESOURCE_STATUS" :request="getTgResourceList"
    :filters="filters" empty="还没有资源合集" :batch-delete="deleteTgResource" :busy="pending"
    delete-message="将删除资源目录及所有分享链接，无法恢复。Telegram 仓库及私聊中的消息会保留。" @reset="reset" @change-bot="loadWarehouses">
    <template #action><el-button :icon="QuestionFilled" @click="guide = true">如何收录</el-button></template>
    <template #advanced>
      <ChatSelect v-model="warehouseId" kind="warehouse" :items="warehouses" placeholder="全部仓库" aria-label="仓库筛选" clearable />
      <el-select v-model="kind" placeholder="全部类型" aria-label="文件类型" clearable>
        <el-option v-for="(label, key) in FILE_KINDS" :key="key" :label="label" :value="key" />
      </el-select>
      <el-date-picker v-model="dates" type="daterange" start-placeholder="开始日期" end-placeholder="结束日期" :editable="false" class="tg-date-range" />
    </template>
    <template #empty>
      <p>在已绑定的私密群组或 Bot 私聊中发送 /new，添加文件后用 /done 保存。</p>
      <el-button link type="primary" @click="copyFileText('/new', '收录命令')">复制收录命令</el-button>
    </template>
    <template #name="{ row, bot }">
      <ShortName :name="row.title || '资源 #' + row.ID" @click="detail.open(row, bot)">
        <el-avatar class="uploader-avatar" :size="28" :src="row.uploaderAvatar ? 'data:image/jpeg;base64,' + row.uploaderAvatar : ''"
          :title="'上传者 ' + uploaderInfo(row)" :alt="uploaderName(row) + ' 的头像'">
          <el-icon><UserFilled /></el-icon>
        </el-avatar>
      </ShortName>
    </template>
    <template #kind="{ row }"><FileKind :kinds="row.kinds" /></template>
    <template #status="{ row }"><span class="mg-status" :data-type="row.status === 'ready' ? 'success' : ['draft', 'deleting'].includes(row.status) ? 'warning' : 'info'">{{ RESOURCE_STATUS[row.status] }}</span></template>
    <template #count="{ row }">{{ row.fileCount }} 个文件</template>
    <template #actions="{ row, bot }">
      <RecordActions :name="'资源 ' + row.ID" :disabled="pending || list?.deleting" @detail="detail.open(row, bot)" @command="operate(row, $event)">
        <el-dropdown-item v-if="row.status === 'ready'" command="share">创建分享</el-dropdown-item>
        <el-dropdown-item v-if="['ready', 'paused'].includes(row.status)" command="append">复制追加命令</el-dropdown-item>
        <el-dropdown-item v-if="['ready', 'paused'].includes(row.status)" command="toggle">{{ row.status === 'ready' ? '暂停发放' : '恢复发放' }}</el-dropdown-item>
        <el-dropdown-item command="delete" :divided="['ready', 'paused'].includes(row.status)"><span class="tg-file-danger">删除资源</span></el-dropdown-item>
      </RecordActions>
    </template>
    <template #note><p v-if="loadFailed" class="mg-note">仓库筛选项加载失败，请刷新重试。</p></template>
  </FileList>
  <ResourceDetail ref="detail" :warehouses="warehouses" @saved="list.load()" />
  <ShareEditor ref="editor" @saved="list.load()" />
  <el-dialog class="mg-dialog" align-center v-model="guide" title="收录资源" append-to-body>
    <ol class="tg-guide">
      <li>在「文件仓库」绑定 Bot 所管理的私密群组。</li>
      <li>在「文件仓库 → 操作 → 接收设置」中选择默认仓库并启用接收，再审批上传申请或复制免审加入命令。</li>
      <li>管理员在群组或私聊发送 <code>/new 合集名称</code>，按顺序添加图文与文件。</li>
      <li>发送 <code>/preview</code> 核对目录，再发送 <code>/done</code> 获取链接。取消则发送 <code>/cancel</code>。</li>
      <li>追加时在「操作」中复制追加命令，发送 <code>/append 分享ID</code>，再发送文件和 <code>/done</code>。分享 ID 是链接中 <code>start=</code> 后以 <code>R_</code> 开头的完整内容。</li>
    </ol>
    <p class="tg-file-hint mt-4">开启自动收录后，单个文件或同一相册可直接生成合集。上传多组文件时，先发送 /new。</p>
  </el-dialog>
</template>
<script setup>
  import { computed, ref } from 'vue'
  import { ElMessage } from 'element-plus'
  import { Files, QuestionFilled, UserFilled } from '@element-plus/icons-vue'
  import { getTgResourceList, getTgWarehouseList, getTgShareList, updateTgResource, deleteTgResource } from '../api/tg-file'
  import { FILE_KINDS, RESOURCE_STATUS, fileOptions, uploaderName, uploaderInfo, copyFileText, copyAppendCommand, confirmFileAction } from '../utils/file-library'
  import RecordActions from '@/components/management/record-actions.vue'
  import ShortName from '@/components/management/short-name.vue'
  import FileKind from '../components/file-kind.vue'
  import FileList from '../components/file-list.vue'
  import ChatSelect from '../components/chat-select.vue'
  import { onChatSync } from '../utils/chat-sync'
  import ShareEditor from '../form/share-editor.vue'
  import ResourceDetail from '../components/resource-detail.vue'
  defineOptions({ name: 'TelegramResources' })
  const columns = { name: '资源名称', kind: '类型', status: '状态', count: '文件数量', actions: '操作' }
  const list = ref(), editor = ref(), detail = ref(), warehouseId = ref(), dates = ref(), kind = ref()
  const warehouses = ref([]), guide = ref(false), pending = ref(false), loadFailed = ref(false)
  const filters = computed(() => {
    const result = { warehouseId: warehouseId.value || undefined, kind: kind.value || undefined }
    if (dates.value?.length === 2) {
      result.startCreatedAt = dates.value[0].toISOString()
      const end = new Date(dates.value[1])
      end.setHours(23,59,59,999)
      result.endCreatedAt = end.toISOString()
    }
    return result
  })
  function reset() { warehouseId.value = kind.value = dates.value = undefined }
  let seq = 0
  async function loadWarehouses(botRecordId) {
    const current = ++seq
    loadFailed.value = false
    try {
      const options = await fileOptions(getTgWarehouseList, { botRecordId: botRecordId || undefined }, ({ ID, name, group }) => ({ ID, name, group }))
      if (seq !== current) return
      warehouses.value = options
      if (!options.some(w => w.ID === warehouseId.value)) warehouseId.value = undefined
    } catch { if (seq === current) loadFailed.value = true }
  }
  async function operate(row, action) {
    if (pending.value || list.value?.deleting) return
    if (action === 'share') return editor.value.open(row)
    const { ID: id, title, description, updatedAt } = row
    if (action === 'append') {
      pending.value = true
      try {
        const res = await getTgShareList({ resourceId: id, page: 1, pageSize: 1 }).catch(() => null)
        if (res?.code === 0) await copyAppendCommand(res.data.list?.[0]?.code)
      } finally { pending.value = false }
      return
    }
    const removing = action === 'delete'
    if (removing && !await confirmFileAction('删除资源', '将删除「' + title + '」的资源目录和全部分享链接，无法恢复。Telegram 仓库及私聊中的消息会保留。', '确认删除')) return
    pending.value = true
    try {
      const save = removing ? deleteTgResource({ id }) : updateTgResource({ id, title, description, updatedAt, status: row.status === 'ready' ? 'paused' : 'ready' })
      const res = await save.catch(() => null)
      if (res?.code === 0) {
        ElMessage.success(removing ? '资源目录及分享已删除' : '发放状态已更新')
        await list.value?.load()
      }
    } finally { pending.value = false }
  }
  onChatSync(id => {
    if (!list.value?.botRecordId || list.value.botRecordId === id) loadWarehouses(list.value?.botRecordId)
  })
  loadWarehouses()
</script>
<style scoped>
  .uploader-avatar { flex: none; color: var(--el-color-primary); background: var(--el-color-primary-light-9); font-size: 16px }
  .tg-guide { padding-left: 20px; list-style: decimal; line-height: 1.8 }
  .tg-guide li + li { margin-top: 8px }
</style>
