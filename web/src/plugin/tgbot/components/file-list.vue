<template>
  <section class="tg-file-page text-slate-900 dark:text-slate-100">
    <header class="flex flex-wrap items-center justify-between gap-4 mb-5">
      <div>
        <h1 class="text-xl font-semibold">{{ title }}</h1>
        <p class="mt-1.5 text-sm text-slate-500 dark:text-slate-400">{{ description }}</p>
      </div>
      <slot name="action" :bots="bots" />
    </header>
    <div class="bg-white dark:bg-slate-900 border border-solid border-slate-200 dark:border-slate-700 rounded-xl overflow-hidden">
      <form class="tg-filters" @submit.prevent="search">
        <el-input v-model="keyword" class="tg-search" :prefix-icon="Search" :placeholder="placeholder" :aria-label="placeholder" maxlength="64" clearable @clear="search" @input="debounce" />
        <el-select v-model="botRecordId" filterable clearable placeholder="全部 Bot" aria-label="所属 Bot" @change="changeBot">
          <el-option v-for="bot in bots" :key="bot.ID" :label="bot.label" :value="bot.ID" />
        </el-select>
        <slot name="filters" :bot-id="botRecordId" />
        <el-select v-if="states" v-model="status" clearable placeholder="全部状态" aria-label="状态筛选" @change="search">
          <el-option v-for="(label, key) in states" :key="key" :value="key" :label="label" />
        </el-select>
        <el-button v-if="filtered" link type="primary" @click="reset">重置</el-button>
        <el-button :icon="Refresh" aria-label="刷新列表" title="刷新列表" :loading="loading" @click="refresh" />
      </form>
      <div v-if="optionsFailed" class="tg-options-failed">Bot 名称加载失败 <el-button link type="primary" @click="loadBots">重试</el-button></div>
      <div v-loading="loading" class="tg-results">
        <div v-if="failed" class="tg-empty">
          <el-icon :size="36"><Warning /></el-icon>
          <h3>列表加载失败</h3>
          <el-button @click="load">重新加载</el-button>
        </div>
        <ul v-else-if="rows.length" class="tg-rows">
          <li v-for="row in rows" :key="row.ID" class="tg-row">
            <slot :row="row" :bot="botNames[row.botRecordId] || 'Bot 记录 ' + row.botRecordId" />
          </li>
        </ul>
        <div v-else-if="!loading" class="tg-empty">
          <el-icon :size="39"><component :is="filtered ? Search : icon" /></el-icon>
          <h3>{{ filtered ? '没有符合条件的记录' : empty }}</h3>
          <el-button v-if="filtered" @click="reset">重置筛选</el-button>
          <slot v-else name="empty" :bots="bots" />
        </div>
      </div>
      <footer v-if="total && !failed" class="flex flex-wrap items-center justify-between gap-2 px-4 py-3">
        <span class="tg-muted" aria-live="polite">共 {{ total }} 条</span>
        <el-pagination v-if="total > 10" :current-page="page" :total="total" :page-size="10" layout="prev, pager, next" :pager-count="5" @current-change="changePage" />
      </footer>
    </div>
    <slot name="note" />
  </section>
</template>

<script setup>
  import { computed, ref, onBeforeUnmount, watch } from 'vue'
  import { Search, Refresh, Warning } from '@element-plus/icons-vue'
  import { getTgBotList } from '../api/tg-bot'
  import { botLabel, fileOptions } from '../utils/file-library'

  defineOptions({ name: 'TgFileList' })
  const props = defineProps({
    title: String, description: String, placeholder: String, empty: String,
    icon: Object, states: Object, filters: Object, request: { type: Function, required: true }
  })
  const emit = defineEmits(['reset', 'change-bot'])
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
  const botNames = computed(() => Object.fromEntries(bots.value.map(b => [b.ID, b.label])))
  const filtered = computed(() => !!(keyword.value || status.value || botRecordId.value || Object.values(props.filters || {}).some(Boolean)))
  let timer, seq = 0, botsSeq = 0
  async function loadBots() {
    const current = ++botsSeq
    try {
      const result = await fileOptions(getTgBotList, {}, b => ({ ID: b.ID, label: botLabel(b), username: b.username }))
      if (current === botsSeq) {
        bots.value = result
        optionsFailed.value = false
      }
    } catch {
      if (current === botsSeq) optionsFailed.value = true
    }
  }
  async function load() {
    const current = ++seq
    loading.value = true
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
  function debounce() { clearTimeout(timer); timer = setTimeout(search, 300) }
  function changeBot() { emit('change-bot', botRecordId.value); search() }
  function reset() {
    keyword.value = ''
    botRecordId.value = status.value = undefined
    emit('reset')
    changeBot()
  }
  watch(() => props.filters, search, { deep: true })
  onBeforeUnmount(() => { clearTimeout(timer); seq++; botsSeq++ })
  defineExpose({ load, bots })
  loadBots()
  load()
</script>

<style>
  .tg-file-page { padding: 24px 20px; container-type: inline-size; }
  .tg-file-page .tg-filters { display:flex; align-items:center; flex-wrap:wrap; gap:10px; padding: 17px 20px; border-bottom:1px solid var(--el-border-color-lighter) }
  .tg-file-page .tg-search { width: 252px; flex:1 1 200px; max-width:360px }
  .tg-file-page .tg-filters .el-select { width:145px }
  .tg-file-page .tg-filters .el-button { margin-left:0 }
  .tg-file-page .tg-options-failed { color:var(--el-color-warning); padding:10px 20px; font-size:13px }
  .tg-file-page .tg-results { min-height:130px }
  .tg-file-page .tg-empty { min-height:clamp(245px,41vh,410px); padding:24px 16px; display:flex; flex-direction:column; align-items:center; justify-content:center; gap:12px; color:var(--el-text-color-secondary); font-size:14px; text-align:center; line-height:1.65 }
  .tg-file-page .tg-empty h3 { font-size:16px; font-weight:600; color:var(--el-text-color-primary) }
  .tg-file-page .tg-rows { list-style:none; margin:0;padding:0 }
  .tg-file-page footer, .tg-file-page .tg-row + .tg-row { border-top:1px solid var(--el-border-color-lighter) }
  .tg-file-page .tg-row { padding:18px 20px; display:flex; align-items:center; gap:16px; font-size:14px; line-height:1.5 }
  .tg-file-page .tg-identity { display:flex;align-items:center;gap:12px;flex:1 1 240px;min-width:0 }
  .tg-file-page .tg-icon { flex:none;color:var(--el-color-primary);background:var(--el-color-primary-light-9);height:42px;width:42px;display:grid;place-items:center;border-radius:12px;font-size:21px }
  .tg-file-page .tg-icon img {width:100%;height:100%;object-fit:cover;border-radius:inherit}
  .tg-file-page .tg-label { font-size:15px; font-weight:500; display:block; overflow:hidden; white-space:nowrap; text-overflow:ellipsis; color:var(--el-text-color-primary) }
  .tg-file-page .tg-meta { min-width:0;flex:0.7 1 130px;overflow-wrap:anywhere;font-variant-numeric:tabular-nums }
  .tg-file-page .tg-muted, .tg-file-hint { color:var(--el-text-color-regular); font-size:13px; overflow-wrap:anywhere; line-height:1.6 }
  .tg-file-page .tg-controls {display:flex;flex-wrap:wrap;align-items:center;gap:10px;justify-content:flex-end}
  .tg-file-page .tg-controls .el-button { margin:0 }
  .tg-file-page .tg-controls .el-dropdown {vertical-align:middle}
  .tg-file-page .tg-moment {flex:0 0 145px; font-size:13px;font-variant-numeric:tabular-nums}
  .tg-file-danger {color:var(--el-color-danger)}
  @container (max-width:930px) {
    .tg-file-page .tg-row { display:grid;grid-template-columns:minmax(0,1fr) minmax(0,1fr);gap:11px 15px }
    .tg-file-page .tg-identity {grid-column:1 / -1}
    .tg-file-page .tg-controls {grid-column:1 / -1;justify-content:flex-start}
    .tg-file-page .tg-filters {padding:14px}
  }
  @container (max-width:545px) {
    .tg-file-page .tg-search {max-width:none;flex-basis:100%}
    .tg-file-page .tg-filters .el-select {flex:1 1 calc(50% - 7px);min-width:100px}
    .tg-file-page .tg-row {padding:15px 13px}
    .tg-file-page .tg-moment {grid-column:1/-1;overflow-wrap:anywhere}
  }
  @media(max-width:720px) { .tg-file-page {padding:16px 5px} }
</style>
