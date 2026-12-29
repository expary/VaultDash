<template>
  <ManagementList :title="title" :columns="columns" :rows="rows" :total="total" :page="page" :loading="loading"
    :failed="failed" :empty="empty" :filtered="filtered" :icon="icon" @page="changePage" @search="search"
    @refresh="refresh" @reset="reset" @retry="load()">
    <template #heading>
      <p v-if="description">{{ description }}</p>
      <h2 v-else>{{ title }}</h2>
    </template>
    <template v-if="$slots.action || batchDelete" #action>
      <el-button v-if="batchDelete" :disabled="deleting || busy" @click="toggleBatch">{{ batchMode ? '取消批量' : '批量操作' }}</el-button>
      <slot name="action" :bots="bots" />
    </template>
    <template #filters>
      <el-input v-model="keyword" class="mg-search" :prefix-icon="Search" :placeholder="placeholder" :aria-label="placeholder" maxlength="64" clearable @clear="search" @input="debounce" />
      <el-select v-model="botRecordId" filterable clearable placeholder="全部 Bot" aria-label="所属 Bot" @change="changeBot">
        <el-option v-for="bot in bots" :key="bot.ID" :label="bot.label" :value="bot.ID" />
      </el-select>
      <slot name="filters" :bot-id="botRecordId" />
      <el-select v-if="states" v-model="status" clearable placeholder="全部状态" aria-label="状态筛选" @change="search">
        <el-option v-for="(label, key) in states" :key="key" :value="key" :label="label" />
      </el-select>
      <el-button v-if="$slots.advanced" :icon="Filter" :aria-expanded="expanded" :type="expanded || advancedActive ? 'primary' : 'default'" plain @click="expanded = !expanded">筛选</el-button>
      <el-button v-if="filtered" link type="primary" @click="reset">重置</el-button>
    </template>
    <template v-if="expanded && $slots.advanced" #advanced><slot name="advanced" /></template>
    <template #notice>
      <div v-if="optionsFailed" class="tg-options-failed">Bot 名称加载失败 <el-button link type="primary" @click="loadBots">重试</el-button></div>
      <div v-if="batchMode" class="tg-batch-tools" role="group" :aria-label="title + '批量操作'">
        <el-checkbox :model-value="allSelected" :indeterminate="selectedIDs.length > 0 && !allSelected"
          :disabled="loading || deleting || busy || !selectableRows.length || failed" @change="selectPage">本页全选</el-checkbox>
        <span aria-live="polite">已选 {{ selectedIDs.length }} 项</span>
        <el-button type="danger" plain :disabled="!selectedIDs.length || loading || busy || failed" :loading="deleting" @click="removeSelected">批量删除</el-button>
        <span v-if="selectionHint" class="tg-batch-hint">{{ selectionHint }}</span>
      </div>
    </template>
    <template v-for="(_label, key) in columns" :key="key" #[key]="{ row }">
      <div v-if="key === 'name' && batchMode" class="tg-batch-name">
        <el-checkbox :model-value="selectedIDs.includes(row.ID)" :aria-label="'选择记录 ' + row.ID"
          :disabled="deleting || busy || loading || !selectable(row)" @change="selectRow(row.ID, $event)" />
        <div class="tg-batch-label"><slot :name="key" :row="row" :bot="botNames[row.botRecordId] || 'Bot 记录 ' + row.botRecordId" /></div>
      </div>
      <slot v-else :name="key" :row="row" :bot="botNames[row.botRecordId] || 'Bot 记录 ' + row.botRecordId" />
    </template>
    <template #empty><slot name="empty" :bots="bots" /></template>
    <template #note><slot name="note" /></template>
  </ManagementList>
</template>

<script setup>
  import { computed, ref, onBeforeUnmount, watch } from 'vue'
  import { Search, Filter } from '@element-plus/icons-vue'
  import { ElMessage } from 'element-plus'
  import ManagementList from '@/components/management/management-list.vue'
  import { getTgBotList } from '../api/tg-bot'
  import { botLabel, fileOptions, confirmFileAction } from '../utils/file-library'
  import { onChatSync } from '../utils/chat-sync'

  defineOptions({ name: 'TgFileList' })
  const props = defineProps({
    title: String, columns: Object, description: String, placeholder: String, empty: String,
    icon: Object, states: Object, filters: Object, followChats: Boolean, request: { type: Function, required: true },
    batchDelete: Function, deleteMessage: String, busy: Boolean, selectionHint: String,
    selectable: { type: Function, default: () => true }
  })
  const emit = defineEmits(['reset', 'change-bot'])
  const expanded = ref(false)
  const advancedActive = computed(() => Object.values(props.filters || {}).some(Boolean))
  const rows = ref([])
  const bots = ref([])
  const page = ref(1)
  const total = ref(0)
  const loading = ref(false)
  const failed = ref(false)
  const optionsFailed = ref(false)
  const keyword = ref('')
  const botRecordId = ref()
  const status = ref()
  const batchMode = ref(false), selectedIDs = ref([]), deleting = ref(false)
  const selectableRows = computed(() => rows.value.filter(props.selectable))
  const allSelected = computed(() => selectableRows.value.length > 0 && selectableRows.value.every(row => selectedIDs.value.includes(row.ID)))
  function toggleBatch() { batchMode.value = !batchMode.value; selectedIDs.value = [] }
  function selectPage(checked) { selectedIDs.value = checked ? selectableRows.value.map(row => row.ID) : [] }
  function selectRow(id, checked) { selectedIDs.value = checked ? [...new Set([...selectedIDs.value, id])] : selectedIDs.value.filter(value => value !== id) }
  async function removeSelected() {
    if (deleting.value || props.busy || loading.value || failed.value || !selectedIDs.value.length) return
    const ids = [...selectedIDs.value]
    deleting.value = true
    try {
      if (!await confirmFileAction('批量删除', '确定删除选中的 ' + ids.length + ' 项？' + props.deleteMessage, '确认删除')) return
      const result = await props.batchDelete({ ids }).catch(() => null)
      if (result?.code !== 0) return
      ElMessage.success('已删除 ' + ids.length + ' 项')
      await load()
    } finally { deleting.value = false }
  }
  const botNames = computed(() => Object.fromEntries(bots.value.map(b => [b.ID, b.label])))
  const filtered = computed(() => !!(keyword.value || status.value || botRecordId.value || advancedActive.value))
  let timer, seq = 0, botsSeq = 0
  async function loadBots() {
    const current = ++botsSeq
    try {
      const result = await fileOptions(getTgBotList, {}, b => ({ ID: b.ID, label: botLabel(b), username: b.username, occupied: b.occupied }))
      if (current === botsSeq) {
        bots.value = result
        optionsFailed.value = false
        return result
      }
    } catch {
      if (current === botsSeq) optionsFailed.value = true
    }
  }
  async function load(quiet = false) {
    const current = ++seq
    selectedIDs.value = []
    if (quiet !== true) loading.value = true
    failed.value = false
    try {
      const res = await props.request({
        page: page.value, pageSize: 10, keyword: keyword.value.trim() || undefined,
        botRecordId: botRecordId.value || undefined, status: status.value || undefined, ...props.filters
      })
      if (current !== seq) return
      if (res.code !== 0) {
        failed.value = true
        return
      }
      total.value = res.data.total
      const last = Math.max(1, Math.ceil(total.value / 10))
      if (page.value > last) return changePage(last)
      rows.value = res.data.list || []
    } catch {
      if (current === seq) failed.value = true
    } finally {
      if (current === seq) loading.value = false
    }
  }
  function refresh() {
    loadBots()
    load()
    emit('change-bot', botRecordId.value)
  }
  function changePage(next) { page.value = next; return load() }
  function search() { clearTimeout(timer); changePage(1) }
  function debounce() { selectedIDs.value = []; clearTimeout(timer); timer = setTimeout(search, 300) }
  function changeBot() { emit('change-bot', botRecordId.value); search() }
  function reset() {
    keyword.value = ''
    botRecordId.value = status.value = undefined
    emit('reset')
    changeBot()
  }
  watch(() => props.filters, search, { deep: true })
  onChatSync(id => {
    if (props.followChats && (!botRecordId.value || botRecordId.value === id)) load(true)
  })
  onBeforeUnmount(() => { clearTimeout(timer); seq++; botsSeq++ })
  defineExpose({ load, loadBots, bots, rows, loading, search, botRecordId, deleting })
  loadBots()
  load()
</script>

<style>
  .tg-options-failed { color: var(--mg-warning); padding: 8px var(--mg-inset) }
  .tg-file-hint { color: var(--el-text-color-regular); font-size: 13px; overflow-wrap: anywhere; line-height: 1.6 }
  .tg-file-danger { color: var(--el-color-danger) }
  .tg-batch-tools { display: flex; align-items: center; flex-wrap: wrap; gap: 8px 12px; padding: 6px var(--mg-inset); border-bottom: 1px solid var(--mg-line); color: var(--mg-muted); font-size: 12px }
  .tg-batch-tools .el-button { margin: 0 }
  .tg-batch-tools .el-checkbox, .tg-batch-name .el-checkbox { margin: 0; height: 32px }
  .tg-batch-name { display: flex; align-items: center; gap: 8px; min-width: 0 }
  .tg-batch-label { flex: 1; min-width: 0 }
  .tg-batch-label > .mg-name { width: 100% }
  .tg-batch-hint { flex: 1 1 160px }
</style>
