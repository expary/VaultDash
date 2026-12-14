<template>
  <FileList ref="list" :columns="columns" title="待发布" description="从仓库中选一个合集，确认各个目标实际收到的内容。" :states="states" :request="getTgPublishResourceList"
    :icon="Files" empty="没有符合条件的已保存合集" placeholder="合集标题、描述或编号">
    <template #action><el-button :icon="QuestionFilled" @click="guide = true">如何分发</el-button></template>
    <template #empty><p>在 Bot 私聊中用 /new 新建合集，上传图片后发送 /done。可同时上传视频。</p></template>
    <template #name="{ row, bot }"><ShortName :name="row.title" @click="composer.open(row, bot)" /></template>
    <template #kind="{ row }"><span class="mg-clip" :title="row.categories?.join('、')">{{ row.categories?.join('、') || '未分类' }}</span></template>
    <template #status="{ row }"><span class="mg-status" :data-type="row.taskCount ? 'success' : 'info'">{{ row.taskCount ? '已提交 ' + row.taskCount : '待发布' }}</span></template>
    <template #count="{ row }">{{ row.fileCount }} 个文件</template>
    <template #actions="{ row, bot }"><el-button link type="primary" @click="composer.open(row, bot)">编排与发布</el-button></template>
  </FileList>
  <PublishComposer ref="composer" @saved="list.load()" @submitted="submitted" />
  <el-dialog v-model="guide" title="从一个仓库分发到多个目标" class="mg-dialog" append-to-body align-center>
    <ol class="publish-guide">
      <li>选择同一个 Bot。在「发布目标」中添加已核验的群组或频道。频道需要一个绑定的讨论组和运行中的文件接收器。</li>
      <li>只发一次时，在「编排与发布」里选「直接选目标」，填写主帖文案，给每张图选「主帖」「回复」或「不发」。主帖放 1 至 10 张图片，回复图片和视频都可省略。</li>
      <li>勾选频道或群组并核对预览。时间留空立即排队，也可以预约。「仅保存编排」会保留目标和内容，稍后再发。</li>
      <li>自动发布时，在「分发规则」中为各目标设置分类、模板和发布时间。「图文混排」模板支持纯图片。每组图文计 1 帖，图片和视频回复不占名额。</li>
      <li>管理员私聊 Bot 发送 <code>/new 海岛日记</code>，可设置主帖图片、主帖文案和发布目标，或用 <code>#旅行</code> 匹配订阅。用 <code>/done</code> 保存合集，点「仅入库」跳过本次自动发布。</li>
    </ol>
  </el-dialog>
</template>

<script setup>
  import { ref } from 'vue'
  import { Files, QuestionFilled } from '@element-plus/icons-vue'
  import ShortName from '@/components/management/short-name.vue'
  import FileList from './file-list.vue'
  import PublishComposer from './publish-composer.vue'
  import { getTgPublishResourceList } from '../api/tg-publish'

  defineOptions({ name: 'TgPublishPending' })
  defineProps({ section: String, title: String })
  const emit = defineEmits(['navigate'])
  const columns = { name: '合集名称', kind: '资源分类', status: '发布状态', count: '文件数量', actions: '操作' }
  const states = { pending: '尚未提交', submitted: '已有任务' }
  const list = ref(), composer = ref(), guide = ref(false)
  function submitted() {
    list.value.load()
    emit('navigate', 'queue')
  }
</script>

<style scoped>
  .publish-guide { margin: 0; padding-left: 20px; font-size: 14px; line-height: 1.7; overflow-wrap: anywhere }
  .publish-guide li + li { margin-top: 12px }
</style>
