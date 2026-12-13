<template>
  <FileList ref="list" title="文件仓库" description="绑定私密群后，在「接收设置」中启用 Bot，才能回复消息和分发文件。" placeholder="搜索仓库名称或群组 ID" :request="getTgWarehouseList" :states="ENABLED_STATUS" :icon="FolderOpened" empty="还没有文件仓库">
    <template #action>
      <el-button type="primary" :icon="Plus" :loading="opening" @click="openBinding">绑定仓库</el-button>
    </template>
    <template #empty>
      <p>将 Bot 设置为私密群管理员，在 Bot 详情中核验群组后即可绑定。</p>
    </template>
    <template #default="{ row, bot }">
      <div class="tg-identity">
        <GroupAvatar :group="row.group" />
        <div class="min-w-0">
          <div class="flex items-center gap-2"><span class="tg-label" :title="row.name">{{ row.name }}</span><el-tag size="small" :type="row.enabled ? 'success':'info'">{{ row.enabled ? '仓库已启用' : '仓库已停用' }}</el-tag></div>
          <div class="flex items-center gap-2 my-1">
            <span class="tg-muted truncate" :title="bot">{{ bot }}</span>
            <el-tag size="small" :type="receiverTag(row.receiverStatus)">Bot {{ RECEIVER_STATUS[row.receiverStatus] || '未启动' }}</el-tag>
          </div>
          <div class="tg-muted truncate" :title="row.group?.title">{{ row.group?.title || '待核验' }} {{ row.chatId }}</div>
        </div>
      </div>
      <div class="tg-meta">{{ row.resourceCount }} 个合集<div class="tg-muted">{{ row.fileCount }} 个文件，共 {{ fileSize(row.totalSize) }}</div></div>
      <div class="tg-moment">最近核验<div class="tg-muted">{{ fileDate(row.verifiedAt) }}</div><div class="tg-muted">创建于 {{ fileDate(row.createdAt).slice(0,10) }}</div></div>
      <div class="tg-controls">
        <el-button link type="primary" :disabled="!!pending || !findBot(row)" @click="fileConfig.open(findBot(row))">
          接收设置<el-tag v-if="row.pendingApplications" class="ml-1" size="small" type="warning">{{ row.pendingApplications }} 待审</el-tag>
        </el-button>
        <el-button link type="primary" :disabled="!!pending" @click="editor.open(list.bots,row)">编辑</el-button>
        <el-button link type="primary" :disabled="!!pending" :loading="pending === row.ID" @click="operate(row, 'verify')">核验</el-button>
        <el-button link type="primary" :disabled="!!pending" @click="operate(row, 'toggle')">{{ row.enabled ? '停用' : '启用' }}</el-button>
        <el-button link type="danger" :disabled="!!pending" @click="operate(row, 'remove')">解绑</el-button>
      </div>
    </template>
    <template #note>
      <p class="tg-muted mt-3">文件保存在 Telegram，服务器不另存原件。重要文件请单独备份。</p>
    </template>
  </FileList>
  <WarehouseEditor ref="editor" @saved="refreshBindings" />
  <FileConfig ref="fileConfig" @saved="list.load()" />
</template>
<script setup>
  import { ref } from 'vue'
  import { ElMessage } from 'element-plus'
  import { Plus, FolderOpened } from '@element-plus/icons-vue'
  import { getTgWarehouseList, deleteTgWarehouse, updateTgWarehouse, verifyTgWarehouse } from '../api/tg-file'
  import { confirmFileAction, ENABLED_STATUS, fileDate, fileSize, RECEIVER_STATUS, receiverTag } from '../utils/file-library'
  import FileList from '../components/file-list.vue'
  import GroupAvatar from '../components/group-avatar.vue'
  import WarehouseEditor from '../form/warehouse-editor.vue'
  import FileConfig from '../form/file-config.vue'

  defineOptions({ name: 'TelegramWarehouses' })
  const list = ref(), editor = ref(), fileConfig = ref(), pending = ref(), opening = ref(false)
  const findBot = (row) => list.value?.bots.find(bot => bot.ID === row.botRecordId)
  async function openBinding() {
    if (opening.value) return
    opening.value = true
    try {
      const options = await list.value.loadBots()
      if (options) editor.value?.open(options)
    } finally { opening.value = false }
  }
  function refreshBindings() {
    return Promise.all([list.value?.loadBots(), list.value?.load()])
  }
  async function operate(row, action) {
    if (pending.value) return
    if (action === 'remove') {
      if (row.resourceCount) return ElMessage.warning('该仓库仍有关联合集，仅空仓库可解绑')
      if (!await confirmFileAction('解绑仓库', '解除「' + row.name + '」的仓库绑定，保留 Telegram 群组及原始消息。')) return
    }
    if (action === 'toggle' && row.enabled && !await confirmFileAction('停用仓库', '暂停使用「' + row.name + '」，已保存的资源将保留。')) return
    const id = row.ID
    const actions = {
      remove: () => deleteTgWarehouse({ id }),
      verify: () => verifyTgWarehouse({ id }),
      toggle: () => updateTgWarehouse({ id, botRecordId: row.botRecordId, chatId: row.chatId, name: row.name, enabled: !row.enabled })
    }
    pending.value = id
    try {
      const res = await actions[action]().catch(() => null)
      if (res?.code === 0) ElMessage.success({ remove:'已解绑仓库', verify:'已核验仓库权限', toggle:'仓库状态已更新' }[action])
      if (action === 'remove') await refreshBindings()
      else await list.value?.load()
    } finally { pending.value = null }
  }
</script>
