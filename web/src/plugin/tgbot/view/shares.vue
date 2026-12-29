<template>
  <FileList ref="list" follow-chats :columns="columns" title="分享管理" description="同一链接，每位成功领取的用户只计一次。" placeholder="搜索合集或链接标识" :request="getTgShareList" :states="states" :icon="Link" empty="还没有分享链接"
    :batch-delete="deleteTgShare" :busy="!!pending" delete-message="选中的分享链接将永久失效，资源及其他分享会保留。">
    <template #action><el-button type="primary" :icon="Plus" @click="editor.open()">创建分享</el-button></template>
    <template #empty><p>收录合集后，可在此创建新链接或管理 Bot 生成的链接。</p></template>
    <template #name="{ row, bot }">
      <div class="share-name">
        <span class="share-id" :title="'分享编号 ' + row.ID">#{{ row.ID }}</span>
        <ShortName :name="resourceName(row)" @click="showDetails(row, bot)" />
      </div>
    </template>
    <template #kind="{ row }"><FileKind :kinds="row.kinds" /></template>
    <template #status="{ row }"><span class="mg-status" :data-type="shareState(row).type">{{ shareState(row).label }}</span></template>
    <template #count="{ row }">{{ row.recipientCount ?? '—' }} 人领取</template>
    <template #actions="{ row, bot }">
      <RecordActions :name="'分享 ' + row.ID" :disabled="!!pending || list?.deleting" @detail="showDetails(row, bot)" @command="operate(row, $event)">
        <el-dropdown-item command="copy" :disabled="!row.url">复制链接</el-dropdown-item>
        <el-dropdown-item command="append">复制追加命令</el-dropdown-item>
        <el-dropdown-item command="edit" divided>编辑分享</el-dropdown-item>
        <el-dropdown-item command="toggle">{{ row.enabled ? '暂停分享' : '恢复分享' }}</el-dropdown-item>
        <el-dropdown-item command="reset">重置链接</el-dropdown-item>
        <el-dropdown-item command="remove" divided><span class="tg-file-danger">删除链接</span></el-dropdown-item>
      </RecordActions>
    </template>
  </FileList>
  <RecordDetail ref="details">
    <template v-if="selected?.requiredChatId" #成员验证>
      <ChatLabel :group="selected.requiredGroup" :label="[selected.requiredGroup?.title, selected.requiredChatId].filter(Boolean).join(' · ')" wrap />
    </template>
  </RecordDetail>
  <ShareEditor ref="editor" @saved="list.load()" />
</template>
<script setup>
  import { ref } from 'vue'
  import { ElMessage } from 'element-plus'
  import { Plus, Link } from '@element-plus/icons-vue'
  import { getTgShareList, updateTgShare, resetTgShare, deleteTgShare } from '../api/tg-file'
  import { SEND_MODES, fileDate, kindNames, resourceName, shareInput, shareState, confirmFileAction, copyFileText, copyAppendCommand } from '../utils/file-library'
  import RecordActions from '@/components/management/record-actions.vue'
  import ShortName from '@/components/management/short-name.vue'
  import RecordDetail from '@/components/management/record-detail.vue'
  import FileKind from '../components/file-kind.vue'
  import { useDetailRow } from '../utils/chat-display'
  import FileList from '../components/file-list.vue'
  import ChatLabel from '../components/chat-label.vue'
  import ShareEditor from '../form/share-editor.vue'
  defineOptions({ name: 'TelegramShares' })
  const list = ref(), editor = ref(), pending = ref()
  const columns = { name: '分享名称', kind: '类型', status: '状态', count: '领取人数', actions: '操作' }
  const details = ref()
  const selected = useDetailRow(list)
  function showDetails(row, bot) {
    selected.value = row
    details.value.open('分享详情 #' + row.ID, resourceName(row), [
      ['所属 Bot', bot], ['资源编号', row.resourceId], ['文件类型', kindNames(row.kinds)], ['状态', shareState(row).label],
      ['分享链接', row.url || row.code, 'wide'], ['发放方式', SEND_MODES[row.mode]], ['内容保护', row.protect ? '开启' : '关闭'],
      ['当前链接领取', (row.recipientCount ?? '—') + ' 人'], ['累计领取次数', row.claims + ' / ' + (row.maxClaims || '不限')],
      ['有效期', row.expiresAt ? fileDate(row.expiresAt) : '永久有效'], ['创建时间', fileDate(row.createdAt)],
      ['成员验证', row.requiredChatId || '不限制', 'wide']
    ])
  }
  const states = { enabled: '已启用', disabled: '已暂停', expired: '已过期', exhausted: '已领完' }
  async function operate(row, action) {
    if (pending.value || list.value?.deleting) return
    if (action === 'copy') return copyFileText(row.url)
    if (action === 'edit') return editor.value.open(null, row)
    if (action === 'append') return copyAppendCommand(row.code)
    const id = row.ID
    if (action !== 'toggle' && !await confirmFileAction(action === 'reset' ? '重置链接' : '删除链接', '当前链接「' + row.code + '」将永久失效，其他分享和合集原件会保留。')) return
    const operations = {
      reset: () => resetTgShare({ id }), remove: () => deleteTgShare({ id }),
      toggle: () => updateTgShare({ ...shareInput(row), enabled: !row.enabled })
    }
    pending.value = id
    try {
      const res = await operations[action]().catch(() => null)
      if (res?.code !== 0) return
      ElMessage.success({ reset: '链接已重置，请重新复制', remove: '已删除分享链接', toggle: row.enabled ? '分享已暂停' : '分享已恢复' }[action])
      await list.value?.load()
    } finally { pending.value = null }
  }
</script>
<style scoped>
  .share-name { display: flex; min-width: 0; align-items: center; gap: 8px }
  .share-id { color: var(--mg-muted); font-size: 12px; min-width: 4ch; flex: none }
</style>
