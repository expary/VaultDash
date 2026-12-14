<template>
  <FileList class="tg-deliveries" :columns="columns" title="领取记录" description="每位用户在同一链接下仅显示最近一次领取。" placeholder="搜索合集、用户 ID 或链接标识" :request="getTgDeliveryList" :states="DELIVERY_STATUS" :icon="DocumentChecked" empty="还没有领取记录">
    <template #empty><p>用户通过分享链接领取文件后，可在此查看发送进度。</p></template>
    <template #name="{ row, bot }"><ShortName :name="resourceName(row)" @click="showDetails(row, bot)" /></template>
    <template #user="{ row }"><span class="mg-clip" :title="row.userId">{{ row.userId || '—' }}</span></template>
    <template #status="{ row }"><span class="mg-status" :data-type="row.waiting ? 'warning' : tags[row.status]" :title="row.lastError">{{ statusLabel(row) }}</span></template>
    <template #time="{ row }"><time :title="fileDate(row.createdAt)">{{ shortDate(row.createdAt) }}</time></template>
    <template #actions="{ row, bot }">
      <RecordActions :name="'领取记录 ' + row.ID" @detail="showDetails(row, bot)" />
    </template>
  </FileList>
  <RecordDetail ref="details" />
</template>
<script setup>
  import { DocumentChecked } from '@element-plus/icons-vue'
  import RecordActions from '@/components/management/record-actions.vue'
  import ShortName from '@/components/management/short-name.vue'
  import RecordDetail from '@/components/management/record-detail.vue'
  import { ref } from 'vue'
  import FileList from '../components/file-list.vue'
  import { getTgDeliveryList } from '../api/tg-file'
  import { DELIVERY_STATUS, SEND_MODES, fileDate, resourceName, shortDate } from '../utils/file-library'
  defineOptions({ name: 'TelegramDeliveries' })
  const columns = { name: '资源名称', user: '领取用户', status: '发送状态', time: '领取时间', actions: '操作' }
  const details = ref()
  const statusLabel = row => row.waiting ? '等待续领' : DELIVERY_STATUS[row.status] || row.status
  function showDetails(row, bot) {
    details.value.open('领取详情 #' + row.ID, resourceName(row), [
      ['领取用户', row.userId], ['发送状态', statusLabel(row)], row.lastError && ['异常说明', row.lastError, 'wide'],
      ['文件进度', row.sentFiles + ' / ' + row.totalFiles], ['消息进度', row.sentCount + ' / ' + row.totalCount],
      ['所属 Bot', bot], ['资源编号', row.resourceId], ['分享标识', row.shareCode || '原链接已移除', 'wide'],
      ['发放方式', SEND_MODES[row.mode], 'wide'], ['领取时间', fileDate(row.createdAt)], ['更新于', fileDate(row.updatedAt)]
    ])
  }
  const tags = { sending: 'primary', success: 'success', partial: 'warning', failed: 'danger' }
</script>
<style scoped>
  .tg-deliveries { --mg-category: clamp(108px, 19cqi, 210px); --mg-actions: 52px }
</style>
