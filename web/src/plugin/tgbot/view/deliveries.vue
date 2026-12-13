<template>
  <FileList class="tg-compact tg-deliveries" title="领取记录" description="同一用户在每个分享链接下只显示最新一次领取。进度按 Bot 发送结果统计。" placeholder="搜索合集、用户 ID 或链接标识" :request="getTgDeliveryList" :states="DELIVERY_STATUS" :icon="DocumentChecked" empty="还没有领取记录">
    <template #empty><p>用户通过分享链接领取文件后，可在此查看发送进度。</p></template>
    <template #default="{ row, bot }">
      <div class="tg-identity">
        <div class="min-w-0">
          <div class="flex items-center gap-2">
            <span class="tg-label" :title="row.resourceTitle">{{ row.resourceTitle || '资源编号 ' + row.resourceId }}</span>
            <el-tag size="small" :type="tags[row.status] || 'info'">{{ row.waiting ? '等待续领' : DELIVERY_STATUS[row.status] || row.status }}</el-tag>
          </div>
          <div class="tg-subline">
            <span class="truncate" :title="bot">{{ bot }}</span>
            <span class="truncate" :title="row.shareCode">{{ row.shareCode || '原链接已移除' }}</span>
          </div>
        </div>
      </div>
      <div class="tg-facts">
        <span>用户 {{ row.userId }}</span>
        <span>{{ SEND_MODES[row.mode] }}</span>
        <span>{{ row.totalFiles ? '文件 ' + row.sentFiles + ' / ' + row.totalFiles : '消息 ' + row.sentCount + ' / ' + row.totalCount }}</span>
        <span class="tg-time" title="领取时间">{{ fileDate(row.createdAt) }}</span>
      </div>
      <p v-if="row.lastError" class="tg-delivery-error">{{ row.lastError }}</p>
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
