<template>
  <FileList ref="list" follow-chats :columns="columns" title="文件仓库" description="在「操作 → 接收设置」中启用收件或审批上传。" placeholder="仓库名称、群名或群组 ID" :request="getTgWarehouseList" :states="ENABLED_STATUS" :icon="FolderOpened" empty="还没有文件仓库">
    <template #action>
      <el-button type="primary" :icon="Plus" :loading="opening" @click="openBinding">绑定仓库</el-button>
    </template>
    <template #empty>
      <p>将 Bot 设置为私密群管理员，在 Bot 详情中核验群组后即可绑定。</p>
    </template>
    <template #name="{ row, bot }">
      <div class="warehouse-name">
        <div class="warehouse-titles">
          <ShortName :name="row.name" @click="showDetails(row, bot)"><GroupAvatar :group="row.group" :size="28" aria-hidden="true" /></ShortName>
          <span v-if="row.group?.title && row.group.title !== row.name" class="mg-clip" :title="row.group.title">{{ row.group.title }}</span>
        </div>
        <el-button v-if="row.pendingApplications" link type="warning" :disabled="!!pending || !findBot(row)" @click="fileConfig.open(findBot(row), 'permissions')">{{ row.pendingApplications }} 待审</el-button>
      </div>
    </template>
    <template #enabled="{ row }"><span class="mg-status" :data-type="row.enabled ? 'success' : 'info'">{{ row.enabled ? '已启用' : '已停用' }}</span></template>
    <template #receiver="{ row }"><span class="mg-status" :data-type="receiverTag(row.receiverStatus)">{{ RECEIVER_STATUS[row.receiverStatus] || '未启动' }}</span></template>
    <template #count="{ row }">{{ row.resourceCount }} 个合集</template>
    <template #actions="{ row, bot }">
      <RecordActions :name="row.name" :disabled="!!pending" @detail="showDetails(row, bot)" @command="operate(row, $event)">
        <el-dropdown-item command="config" :disabled="!findBot(row)">接收设置</el-dropdown-item>
        <el-dropdown-item command="edit">编辑仓库</el-dropdown-item>
        <el-dropdown-item command="verify">核验权限</el-dropdown-item>
        <el-dropdown-item command="toggle">{{ row.enabled ? '停用仓库' : '启用仓库' }}</el-dropdown-item>
        <el-dropdown-item command="remove" divided><span class="tg-file-danger">解绑仓库</span></el-dropdown-item>
      </RecordActions>
    </template>
    <template #note>
      <p class="mg-note">文件保存在 Telegram，服务器不另存原件。重要文件请单独备份。</p>
    </template>
  </FileList>
  <RecordDetail ref="details">
    <template #群组><ChatLabel :group="selected?.group" wrap /></template>
  </RecordDetail>
  <WarehouseEditor ref="editor" @saved="refreshBindings" />
  <FileConfig ref="fileConfig" @saved="list.load()" />
</template>
<script setup>
  import { ref } from 'vue'
  import { ElMessage } from 'element-plus'
  import { Plus, FolderOpened } from '@element-plus/icons-vue'
  import { getTgWarehouseList, deleteTgWarehouse, updateTgWarehouse, verifyTgWarehouse } from '../api/tg-file'
  import { confirmFileAction, ENABLED_STATUS, fileDate, fileSize, RECEIVER_STATUS, receiverTag } from '../utils/file-library'
  import RecordActions from '@/components/management/record-actions.vue'
  import ShortName from '@/components/management/short-name.vue'
  import RecordDetail from '@/components/management/record-detail.vue'
  import { useDetailRow } from '../utils/chat-display'
  import FileList from '../components/file-list.vue'
  import GroupAvatar from '../components/group-avatar.vue'
  import ChatLabel from '../components/chat-label.vue'
  import WarehouseEditor from '../form/warehouse-editor.vue'
  import FileConfig from '../form/file-config.vue'

  defineOptions({ name: 'TelegramWarehouses' })
  const list = ref(), editor = ref(), fileConfig = ref(), pending = ref(), opening = ref(false)
  const columns = { name: '仓库名称', enabled: '仓库状态', receiver: 'Bot 接收', count: '资源数量', actions: '操作' }
  const details = ref()
  const selected = useDetailRow(list)
  function showDetails(row, bot) {
    selected.value = row
    details.value.open('仓库详情 #' + row.ID, row.name, [
      ['所属 Bot', bot], ['群组', row.group?.title || '待核验'], ['群组 ID', row.chatId],
      ['仓库状态', row.enabled ? '已启用' : '已停用'], ['Bot 接收', RECEIVER_STATUS[row.receiverStatus] || '未启动'],
      ['待审申请', row.pendingApplications || 0], ['收录统计', row.resourceCount + ' 个合集，' + row.fileCount + ' 个文件'],
      ['文件总大小', fileSize(row.totalSize)], ['最近核验', fileDate(row.verifiedAt)], ['创建时间', fileDate(row.createdAt)]
    ])
  }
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
    if (action === 'config') return fileConfig.value.open(findBot(row))
    if (action === 'edit') return editor.value.open(list.value.bots, row)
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
<style scoped>
  .warehouse-name { display: flex; align-items: center; gap: 8px }
  .warehouse-titles { min-width: 0; display: flex; gap: 8px; align-items: center }
  .warehouse-titles > .mg-clip { font-size: 12px; color: var(--mg-muted); flex: 0 1 auto; max-width: 45% }
  .warehouse-name .el-button { flex: none; font-size: 12px; margin: 0 }
</style>
