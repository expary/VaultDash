<template>
  <FileList ref="list" class="tg-compact tg-resources" title="资源管理" description="按收录顺序整理图文与文件，多份内容可通过一个链接领取。"
    placeholder="标题、描述或资源编号" :icon="Files" :states="RESOURCE_STATUS" :request="getTgResourceList"
    :filters="filters" empty="还没有资源合集" @reset="reset" @change-bot="loadWarehouses">
    <template #action><el-button :icon="QuestionFilled" @click="guide = true">如何收录</el-button></template>
    <template #filters>
      <el-select v-model="warehouseId" placeholder="全部仓库" aria-label="仓库筛选" clearable filterable>
        <el-option v-for="w in warehouses" :key="w.ID" :value="w.ID" :label="w.name" />
      </el-select>
      <el-select v-model="kind" placeholder="全部类型" aria-label="文件类型" clearable>
        <el-option v-for="(label, key) in FILE_KINDS" :key="key" :label="label" :value="key" />
      </el-select>
      <el-date-picker v-model="dates" type="daterange" start-placeholder="开始日期" end-placeholder="结束日期" :editable="false" class="tg-date-range" />
    </template>
    <template #empty>
      <p>在已绑定的私密群组或 Bot 私聊中发送 /new，添加文件后用 /done 保存。</p>
      <el-button link type="primary" @click="copyFileText('/new', '收录命令')">复制收录命令</el-button>
    </template>
    <template #default="{ row, bot }">
      <div class="tg-identity">
        <el-avatar class="uploader-avatar" :size="32" :src="row.uploaderAvatar ? 'data:image/jpeg;base64,' + row.uploaderAvatar : ''"
          :title="'上传者 ' + uploaderInfo(row)" :alt="uploaderName(row) + ' 的头像'">
          <el-icon><UserFilled /></el-icon>
        </el-avatar>
        <div class="min-w-0">
          <div class="flex items-center gap-2">
            <button type="button" class="tg-label tg-title" :title="row.title" @click="detail.open(row)">{{ row.title }}</button>
            <el-tag size="small" :type="row.status === 'ready' ? 'success' : 'info'">{{ RESOURCE_STATUS[row.status] }}</el-tag>
          </div>
          <div class="tg-subline">
            <span>#{{ row.ID }}</span>
            <span class="truncate" :title="bot + ' / ' + row.warehouseName">{{ bot }} / {{ row.warehouseName }}</span>
            <span class="truncate" :title="'上传者 ' + uploaderInfo(row)">上传者 {{ uploaderName(row) }}</span>
          </div>
        </div>
      </div>
      <div class="tg-facts">
        <span>{{ row.fileCount }} 个文件 · {{ fileSize(row.totalSize) }}</span>
        <span title="完整发放次数">{{ row.claims }} 次领取</span>
        <span class="tg-time">创建于 {{ fileDate(row.createdAt) }}</span>
      </div>
      <div class="tg-controls">
        <el-button link type="primary" @click="detail.open(row)">查看目录</el-button>
        <el-button v-if="row.status === 'ready'" link type="primary" @click="editor.open(row)">分享</el-button>
        <el-dropdown trigger="click" :disabled="pending" @command="operate(row, $event)">
          <el-button link type="primary">更多<el-icon><ArrowDown /></el-icon></el-button>
          <template #dropdown><el-dropdown-menu>
            <el-dropdown-item v-if="row.status !== 'draft'" command="append">复制追加命令</el-dropdown-item>
            <el-dropdown-item v-if="row.status !== 'draft'" command="toggle">{{ row.status === 'ready' ? '暂停发放' : '恢复发放' }}</el-dropdown-item>
            <el-dropdown-item command="delete"><span class="tg-file-danger">删除索引</span></el-dropdown-item>
          </el-dropdown-menu></template>
        </el-dropdown>
      </div>
    </template>
    <template #note><p v-if="loadFailed" class="tg-muted mt-2">仓库筛选项加载失败，请刷新重试。</p></template>
  </FileList>
  <ResourceDetail ref="detail" @saved="list.load()" />
  <ShareEditor ref="editor" @saved="list.load()" />
  <el-dialog v-model="guide" width="min(480px,94vw)" title="收录资源" append-to-body>
    <ol class="tg-guide">
      <li>在「文件仓库」绑定 Bot 所管理的私密群组。</li>
      <li>在「文件仓库」的接收设置中选择默认仓库并启用接收，再审批上传申请或复制免审加入命令。</li>
      <li>管理员在群组或私聊发送 <code>/new 合集名称</code>，按顺序添加图文与文件。</li>
      <li>发送 <code>/preview</code> 核对目录，再发送 <code>/done</code> 获取链接。取消则发送 <code>/cancel</code>。</li>
      <li>追加时在「更多」中复制追加命令，发送 <code>/append 分享ID</code>，再发送文件和 <code>/done</code>。分享 ID 是链接中 <code>start=</code> 后以 <code>R_</code> 开头的完整内容。</li>
    </ol>
    <p class="tg-file-hint mt-4">开启自动收录后，单个文件或同一相册可直接生成合集。上传多组文件时，先发送 /new。</p>
  </el-dialog>
</template>
<script setup>
  import { computed, ref } from 'vue'
  import { ElMessage } from 'element-plus'
  import { Files, ArrowDown, QuestionFilled, UserFilled } from '@element-plus/icons-vue'
  import { getTgResourceList, getTgWarehouseList, getTgShareList, updateTgResource, deleteTgResource } from '../api/tg-file'
  import { FILE_KINDS, RESOURCE_STATUS, fileOptions, fileSize, fileDate, uploaderName, uploaderInfo, copyFileText, copyAppendCommand, confirmFileAction } from '../utils/file-library'
  import FileList from '../components/file-list.vue'
  import ShareEditor from '../form/share-editor.vue'
  import ResourceDetail from '../components/resource-detail.vue'
  defineOptions({ name: 'TelegramResources' })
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
      const options = await fileOptions(getTgWarehouseList, { botRecordId: botRecordId || undefined }, ({ ID, name }) => ({ ID, name }))
      if (seq !== current) return
      warehouses.value = options
      if (!options.some(w => w.ID === warehouseId.value)) warehouseId.value = undefined
    } catch { if (seq === current) loadFailed.value = true }
  }
  async function operate(row, action) {
    if (pending.value) return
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
    if (removing && !await confirmFileAction('删除资源索引', '删除「' + title + '」的本地目录和所有分享链接。Telegram 群组中的原始消息会保留。')) return
    pending.value = true
    try {
      const save = removing ? deleteTgResource({ id }) : updateTgResource({ id, title, description, updatedAt, status: row.status === 'ready' ? 'paused' : 'ready' })
      const res = await save.catch(() => null)
      if (res?.code === 0) {
        ElMessage.success(removing ? '资源索引已删除' : '发放状态已更新')
        await list.value?.load()
      }
    } finally { pending.value = false }
  }
  loadWarehouses()
</script>
<style scoped>
  .uploader-avatar { flex: none; color: var(--el-color-primary); background: var(--el-color-primary-light-9); font-size: 16px }
  .tg-title { background: transparent; border: 0; padding: 0; text-align: left; cursor: pointer }
  .tg-title:hover { color: var(--el-color-primary) }
  .tg-guide { padding-left: 20px; list-style: decimal; line-height: 1.8 }
  .tg-guide li + li { margin-top: 8px }
  :deep(.tg-date-range) { min-width: 210px; max-width: 270px; flex: 1 1 240px }
</style>
