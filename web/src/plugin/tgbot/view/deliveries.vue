<template>
  <FileList title="领取记录" description="这里统计 Bot 成功发送的文件数量，无法判断用户是否已下载。" placeholder="搜索合集、用户 ID 或链接标识" :request="getTgDeliveryList" :states="DELIVERY_STATUS" :icon="DocumentChecked" empty="还没有领取记录">
    <template #empty><p>用户通过分享链接领取文件后，可在此查看发送进度。</p></template>
    <template #default="{ row, bot }">
      <div class="tg-identity">
        <div class="tg-icon"><el-icon><DocumentChecked /></el-icon></div>
        <div class="min-w-0">
          <span class="tg-label" :title="row.resourceTitle">{{ row.resourceTitle || '资源编号 ' + row.resourceId }}</span>
          <div class="tg-muted truncate" :title="bot">{{ bot }}</div>
          <div class="tg-muted truncate" :title="row.shareCode">{{ row.shareCode || '原链接已移除' }}</div>
        </div>
      </div>
      <div class="tg-meta">{{ row.userId }}<div class="tg-muted">Telegram 用户 ID</div></div>
      <div class="tg-meta">{{ row.totalFiles ? '文件 ' + row.sentFiles + ' / ' + row.totalFiles : '消息 ' + row.sentCount + ' / ' + row.totalCount }}<div class="tg-muted">{{ SEND_MODES[row.mode] }}</div></div>
      <div class="tg-meta"><el-tag size="small" :type="tags[row.status] || 'info'">{{ row.waiting ? '等待续领' : DELIVERY_STATUS[row.status] || row.status }}</el-tag>
        <p v-if="row.lastError" class="tg-muted mt-1">{{ row.lastError }}</p>
      </div>
      <div class="tg-moment">领取时间<div class="tg-muted">{{ fileDate(row.createdAt) }}</div></div>
    </template>
  </FileList>
</template>
<script setup>
  import { DocumentChecked } from '@element-plus/icons-vue'
  import FileList from '../components/file-list.vue'
  import { getTgDeliveryList } from '../api/tg-file'
  import { DELIVERY_STATUS, SEND_MODES, fileDate } from '../utils/file-library'
  defineOptions({ name: 'TelegramDeliveries' })
  const tags = { sending: 'primary', success: 'success', partial: 'warning', failed: 'danger' }
</script>
