<template>
  <FileList ref="list" title="分享管理" description="每个链接可单独设置发放方式、领取次数和有效期。" placeholder="搜索合集或链接标识" :request="getTgShareList" :states="states" :icon="Link" empty="还没有分享链接">
    <template #action><el-button type="primary" :icon="Plus" @click="editor.open()">创建分享</el-button></template>
    <template #empty><p>收录合集后，可在此创建新链接或管理 Bot 生成的链接。</p></template>
    <template #default="{ row, bot }">
      <div class="tg-identity">
        <div class="tg-icon"><el-icon><Link /></el-icon></div>
        <div class="min-w-0">
          <div class="flex items-center gap-2">
            <span class="tg-label" :title="row.resourceTitle">{{ row.resourceTitle || '资源编号 ' + row.resourceId }}</span>
            <el-tag size="small" :type="shareState(row).type">{{ shareState(row).label }}</el-tag>
          </div>
          <div class="tg-muted truncate" :title="bot">{{ bot }}</div>
          <div class="tg-muted truncate" :title="row.url || row.code">{{ row.code }}</div>
        </div>
      </div>
      <div class="tg-meta">{{ SEND_MODES[row.mode] }}<div class="tg-muted">已领取 {{ row.claims }} 次，{{ row.maxClaims ? '限 ' + row.maxClaims + ' 次' : '不限次数' }}</div>
        <div v-if="row.requiredChatId || row.protect" class="flex flex-wrap gap-1 mt-1"><el-tag v-if="row.requiredChatId" size="small" type="info">验证成员</el-tag><el-tag v-if="row.protect" size="small" type="info">内容保护</el-tag></div>
      </div>
      <div class="tg-moment">{{ row.expiresAt ? fileDate(row.expiresAt) + ' 到期' : '永久有效' }}<div class="tg-muted">创建于 {{ fileDate(row.createdAt).slice(0,10) }}</div></div>
      <div class="tg-controls">
        <el-button link type="primary" :disabled="!row.url || !!pending" @click="copyFileText(row.url)">复制链接</el-button>
        <el-button link type="primary" :disabled="!!pending" @click="editor.open(null, row)">编辑</el-button>
        <el-button link type="primary" :disabled="!!pending" @click="operate(row,'toggle')">{{ row.enabled ? '暂停' : '恢复' }}</el-button>
        <el-dropdown trigger="click" :disabled="!!pending" @command="operate(row,$event)">
          <el-button type="primary" link>更多<el-icon><ArrowDown /></el-icon></el-button>
          <template #dropdown><el-dropdown-menu>
            <el-dropdown-item command="append">复制追加命令</el-dropdown-item>
            <el-dropdown-item command="reset">重置链接</el-dropdown-item>
            <el-dropdown-item command="remove" divided><span class="tg-file-danger">删除链接</span></el-dropdown-item>
          </el-dropdown-menu></template>
        </el-dropdown>
      </div>
    </template>
  </FileList>
  <ShareEditor ref="editor" @saved="list.load()" />
</template>
<script setup>
  import { ref } from 'vue'
  import { ElMessage } from 'element-plus'
  import { Plus, Link, ArrowDown } from '@element-plus/icons-vue'
  import { getTgShareList, updateTgShare, resetTgShare, deleteTgShare } from '../api/tg-file'
  import { SEND_MODES, fileDate, shareInput, shareState, confirmFileAction, copyFileText, copyAppendCommand } from '../utils/file-library'
  import FileList from '../components/file-list.vue'
  import ShareEditor from '../form/share-editor.vue'
  defineOptions({ name: 'TelegramShares' })
  const list = ref(), editor = ref(), pending = ref()
  const states = { enabled: '已启用', disabled: '已暂停', expired: '已过期', exhausted: '已领完' }
  async function operate(row, action) {
    if (pending.value) return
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
