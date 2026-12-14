<template>
  <FileList ref="list" :columns="columns" title="待发布" description="从仓库中选一个合集，确认各个目标实际收到的内容。" :states="states" :request="getTgPublishResourceList"
    :icon="Files" empty="没有符合条件的已保存合集" placeholder="合集标题、描述或编号">
    <template #action><el-button :icon="QuestionFilled" @click="guide = true">如何分发</el-button></template>
    <template #empty><p>在 Bot 私聊中用 /new 新建合集，上传预览图和视频后发送 /done。</p></template>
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
      <li>创建资源分类和发布模板。在「分发规则」中为每个目标选择模板，订阅指定分类或全部分类。未分类的合集不会自动发布。</li>
      <li>自动发布可选「立即发布」或「定时定量」。每个目标可分别设置每天的北京时间和主帖数。多张预览图加文案算 1 帖，视频随帖回复，不占主帖数。模板的视频上限设为 0 可回复全部所选视频。</li>
      <li>在 Bot 中发送 <code>/new 海岛日记</code>，点「选择分类」或在标题中写 <code>#旅行 #摄影</code>。上传预览图与视频后用 <code>/done</code> 保存。点「仅入库」可跳过本次自动发布。</li>
      <li>已有合集可点「编排与发布」选择分类、检查文案，选择目标后立即排队或定时发布。同一目标命中多次只发一份。自动发布仅对明确启用的订阅生效。</li>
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
