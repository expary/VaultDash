<template>
  <FileList ref="list" :title="title" :columns="columns" :description="config.hint" :request="config.list" :states="config.toggle ? ENABLED_STATUS : undefined"
    :placeholder="config.search" :empty="'还没有' + title" :icon="config.icon">
    <template #action="{ bots }">
      <el-button type="primary" :icon="Plus" @click="editor.open(bots)">新增{{ title }}</el-button>
    </template>
    <template #empty><p>{{ config.empty }}</p></template>
    <template #name="{ row, bot }"><ShortName :name="name(row)" @click="show(row, bot)" /></template>
    <template #kind="{ row, bot }"><span class="mg-clip" :title="kind(row, bot)">{{ kind(row, bot) }}</span></template>
    <template #status="{ row }">
      <span v-if="config.toggle" class="mg-status" :data-type="row.enabled ? 'success' : 'info'">{{ row.enabled ? '已启用' : '已停用' }}</span>
      <span v-else-if="section === 'templates'">{{ row.mode === 'video' ? '回复视频' : '分享链接' }}</span>
      <span v-else class="mg-clip" :title="'#' + row.name">#{{ row.name }}</span>
    </template>
    <template #count="{ row }"><span class="mg-clip" :title="plan(row) || metric(row)">{{ metric(row) }}</span></template>
    <template #actions="{ row, bot }">
      <RecordActions :name="name(row)" :disabled="busy" @detail="show(row, bot)" @command="operate(row, $event)">
        <el-dropdown-item command="edit">{{ section === 'targets' ? '核验与设置' : '编辑' }}</el-dropdown-item>
        <el-dropdown-item v-if="config.toggle" command="toggle">{{ row.enabled ? '停用' : '启用' }}</el-dropdown-item>
        <el-dropdown-item command="remove" divided><span class="tg-file-danger">删除</span></el-dropdown-item>
      </RecordActions>
    </template>
  </FileList>
  <RecordDetail ref="detail" />
  <PublishEditor ref="editor" :section="section" :title="title" :save="config.save" @saved="list.load()" />
</template>

<script setup>
  import { ref } from 'vue'
  import { ElMessage } from 'element-plus'
  import { CollectionTag, Connection, Document, Plus, Position } from '@element-plus/icons-vue'
  import ShortName from '@/components/management/short-name.vue'
  import RecordActions from '@/components/management/record-actions.vue'
  import RecordDetail from '@/components/management/record-detail.vue'
  import FileList from './file-list.vue'
  import PublishEditor from './publish-editor.vue'
  import * as api from '../api/tg-publish'
  import { ENABLED_STATUS, confirmFileAction, fileDate, shortDate } from '../utils/file-library'
  import { dailyPosts, scheduleDescription } from '../utils/publish-schedule'

  defineOptions({ name: 'TgPublishConfig' })
  const props = defineProps({ section: String, title: String })
  const list = ref(), detail = ref(), editor = ref(), busy = ref(false)
  const config = {
    categories: {
      list: api.getTgPublishCategoryList, save: api.saveTgPublishCategory, remove: api.deleteTgPublishCategory, icon: CollectionTag,
      hint: '在 Bot 中点「选择分类」，或在标题中用空格分隔标签，例如「海岛日记 #旅行 #摄影」。', empty: '先为收录文件的 Bot 创建分类，再让各个目标订阅。', search: '分类名称或编号',
      columns: ['分类名称', '所属 Bot', '上传标签', '创建时间']
    },
    templates: {
      list: api.getTgPublishTemplateList, save: api.saveTgPublishTemplate, remove: api.deleteTgPublishTemplate, icon: Document,
      hint: '各目标可以使用不同文案、预览图数量和视频上限。', empty: '新建一个模板，为预览图添加文案，并选择视频或分享链接。', search: '模板名称或文案',
      columns: ['模板名称', '所属 Bot', '发布方式', '预览图上限']
    },
    targets: {
      list: api.getTgPublishTargetList, save: api.saveTgPublishTarget, remove: api.deleteTgPublishTarget, icon: Position, toggle: true,
      hint: '频道需绑定讨论组。保存和每次发送前都会核验 Bot 权限。', empty: '在 Bot 管理中核验群组或频道后，将它加入发布目标。', search: '目标、讨论组或聊天 ID',
      columns: ['目标名称', '类型', '状态', '视频回复位置']
    },
    rules: {
      list: api.getTgPublishRuleList, save: api.saveTgPublishRule, remove: api.deleteTgPublishRule, icon: Connection, toggle: true,
      hint: '每个目标可单独设置订阅分类、发布时间和主帖数。视频回复不占主帖数。', empty: '为同一个 Bot 添加目标、分类和模板后，即可创建订阅。', search: '目标名称、聊天 ID 或模板',
      columns: ['订阅目标', '资源分类', '状态', '发布时机']
    }
  }[props.section]
  const [nameLabel, kindLabel, stateLabel, metricLabel] = config.columns
  const columns = { name: nameLabel, kind: kindLabel, status: stateLabel, count: metricLabel, actions: '操作' }
  const name = row => row.name || row.title || row.targetTitle
  function kind(row, bot) {
    if (props.section === 'rules') return row.allCategories ? '全部分类' : row.categories.join('、')
    if (props.section === 'targets') return row.type === 'channel' ? '频道' : '群组'
    return bot
  }
  function plan(row) {
    return row.automatic && row.schedule?.length ? '每天（北京时间）' + scheduleDescription(row.schedule) : ''
  }
  function metric(row) {
    if (props.section === 'rules') {
      if (!row.automatic) return '人工确认'
      return row.schedule?.length ? '每日 ' + dailyPosts(row.schedule) + ' 帖' : '立即发布'
    }
    if (props.section === 'templates') return row.photoCount + ' 张'
    if (props.section === 'targets') return row.discussionTitle || '群内回复'
    return shortDate(row.createdAt)
  }
  function show(row, bot) {
    detail.value.open(props.title + '详情', name(row), [
      ['所属 Bot', bot], row.chatId && ['聊天 ID', row.chatId], row.discussionId && ['讨论组', row.discussionTitle + ' · ' + row.discussionId],
      config.toggle && ['状态', row.enabled ? '已启用' : '已停用'], row.templateName && ['发布模板', row.templateName],
      row.categories && ['订阅分类', row.allCategories ? '全部分类（含以后新增的分类）' : kind(row, bot), 'wide'], [metricLabel, metric(row)], row.body && ['文案', row.body, 'wide'],
      plan(row) && ['定时定量', plan(row) + '。每个合集的图文计 1 帖，随帖回复不计数。', 'wide'],
      row.body && ['回复视频', row.mode === 'link' ? '只发链接' : row.videoLimit ? '前 ' + row.videoLimit + ' 个' : '全部所选视频'],
      row.body && ['发送间隔', row.intervalSeconds + ' 秒'], row.body && ['内容保护', row.protect ? '已开启' : '已关闭'],
      ['更新时间', fileDate(row.updatedAt)]
    ])
  }
  async function operate(row, command) {
    if (command === 'edit') return editor.value.open(list.value.bots, row)
    const remove = command === 'remove'
    const action = remove ? '删除' : row.enabled ? '停用' : '启用'
    const notice = row.automatic && !row.enabled && !remove ? '符合规则的新合集将自动发布。' + plan(row) : ''
    if (!await confirmFileAction(action + props.title, '确认' + action + '「' + name(row) + '」？' + notice)) return
    busy.value = true
    try {
      const res = remove ? await config.remove({ id: row.ID }) : await config.save({ ...row, id: row.ID, enabled: !row.enabled })
      if (res.code === 0) {
        ElMessage.success('已' + action)
        list.value.load()
      }
    } finally { busy.value = false }
  }
</script>
