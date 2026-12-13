<template>
  <section class="mg-list" :aria-label="title">
    <header v-if="$slots.heading || $slots.action" class="mg-heading">
      <slot name="heading"><h2>{{ title }}</h2></slot>
      <div v-if="$slots.action" class="mg-tools"><slot name="action" /></div>
    </header>
    <div class="mg-panel">
      <form class="mg-filters" role="search" :aria-label="title" @submit.prevent="emit('search')">
        <slot name="filters" />
        <el-button class="mg-refresh" :icon="Refresh" aria-label="刷新列表" :title="refreshTitle" :loading="loading" @click="emit('refresh')" />
        <div v-if="$slots.advanced" class="mg-advanced"><slot name="advanced" /></div>
      </form>
      <slot name="notice" />
      <div v-loading="loading" class="mg-results" :aria-busy="loading">
        <div v-if="failed" class="mg-empty" role="alert">
          <el-icon><Warning /></el-icon>
          <strong>列表加载失败</strong>
          <el-button size="small" @click="emit('retry')">重新加载</el-button>
        </div>
        <table v-else-if="rows.length" class="mg-table" :aria-label="title">
          <thead>
            <tr><th v-for="(label, key) in columns" :key="key" scope="col">{{ label }}</th></tr>
          </thead>
          <tbody>
            <tr v-for="row in rows" :key="row.ID" class="mg-row">
              <td v-for="(label, key) in columns" :key="key" :aria-label="label">
                <slot :name="key" :row="row" />
              </td>
            </tr>
          </tbody>
        </table>
        <div v-else-if="!loading" class="mg-empty" role="status">
          <el-icon><component :is="filtered ? Search : icon" /></el-icon>
          <strong>{{ filtered ? '没有符合条件的记录' : empty }}</strong>
          <el-button v-if="filtered" size="small" @click="emit('reset')">重置筛选</el-button>
          <slot v-else name="empty" />
        </div>
      </div>
      <footer v-if="total && !failed" class="mg-footer">
        <span aria-live="polite">共 {{ total }} 条</span>
        <el-pagination v-if="total > pageSize" :current-page="page" :total="total" :page-size="pageSize" size="small" layout="prev, pager, next" :pager-count="5" @current-change="emit('page', $event)" />
      </footer>
    </div>
    <slot name="note" />
  </section>
</template>

<script setup>
  import { Refresh, Search, Warning } from '@element-plus/icons-vue'

  // 共享列表只负责展示。调用方持有搜索条件、请求生命周期、分页和权限。
  defineOptions({ name: 'ManagementList' })
  defineProps({
    title: { type: String, required: true },
    columns: { type: Object, required: true, validator: value => Object.keys(value).length === 5 },
    rows: { type: Array, required: true },
    loading: Boolean, failed: Boolean, filtered: Boolean, icon: Object, empty: String,
    total: Number, page: Number, pageSize: { type: Number, default: 10 },
    refreshTitle: { type: String, default: '刷新列表' }
  })
  const emit = defineEmits(['search', 'refresh', 'reset', 'retry', 'page'])
</script>

<style>
  .mg-list { min-width: 0; container: mg-list / inline-size }
  .mg-list .mg-heading, .mg-list .mg-tools, .mg-list .mg-filters, .mg-list .mg-advanced, .mg-list .mg-footer {
    display: flex;
    align-items: center;
    flex-wrap: wrap;
    gap: var(--mg-gap);
  }
  .mg-list .mg-heading { min-height: 30px; margin: 0 0 var(--mg-gap); justify-content: space-between }
  .mg-list .mg-heading h2 { margin: 0; font-size: 14px; font-weight: 600; color: var(--mg-title) }
  .mg-list .mg-heading p { margin: 0; font-size: 12px; color: var(--mg-muted) }
  .mg-list .mg-panel { border: 1px solid var(--mg-line); border-radius: 8px; overflow: hidden; background: var(--mg-panel) }
  .mg-list .mg-filters { padding: 10px var(--mg-inset); border-bottom: 1px solid var(--mg-line) }
  .mg-list .mg-search { flex: 1 1 120px; min-width: 0; width: auto }
  .mg-list .mg-filters .el-select { width: clamp(110px, 18cqi, 170px) }
  .mg-list .mg-filters .el-button, .mg-list .mg-tools .el-button { margin: 0; padding-inline: 10px }
  .mg-list .mg-filters .el-button.is-link { padding-inline: 0 }
  .mg-list .mg-filters .el-button.is-plain.el-button--primary { background: var(--mg-subtle); color: var(--mg-accent); border-color: var(--mg-accent) }
  .mg-list .mg-filters .mg-refresh { width: 32px; padding: 0 }
  .mg-list .mg-advanced { flex: 1 0 100%; min-width: 0 }
  .mg-list .mg-advanced .el-select { flex: 1 1 110px }
  .mg-list .mg-advanced .el-date-editor { flex: 1.5 1 230px; min-width: 0; max-width: 100% }
  .mg-list .mg-results { min-height: var(--mg-row) }
  .mg-list .mg-empty {
    display: flex;
    align-items: center;
    justify-content: center;
    flex-direction: column;
    gap: 5px;
    text-align: center;
    color: var(--mg-muted);
    padding: 20px var(--mg-inset);
    font-size: 12px;
  }
  .mg-list .mg-empty strong { color: var(--mg-text); font-weight: 500; font-size: 14px }
  .mg-list .mg-empty > .el-icon { font-size: 22px }
  .mg-list .mg-empty p { margin: 0 }
  .mg-list .mg-footer { justify-content: space-between; color: var(--mg-muted); padding: 7px var(--mg-inset); border-top: 1px solid var(--mg-line); font-size: 12px }
  .mg-list .mg-footer .el-pagination { margin: 0 0 0 auto; max-width: 100%; --el-pagination-bg-color: transparent; --el-pagination-button-disabled-bg-color: transparent }
  .mg-list .mg-table { display: block; width: 100%; text-align: left; border-spacing: 0; font-size: 13px; font-variant-numeric: tabular-nums }
  .mg-list .mg-table :is(thead, tbody) { display: block }
  .mg-list .mg-table tr {
    display: grid;
    align-items: center;
    grid-template-columns: minmax(0, 1fr) var(--mg-category, clamp(68px, 13cqi, 200px)) clamp(76px, 15cqi, 205px) clamp(90px, 17cqi, 240px) var(--mg-actions, 100px);
    column-gap: var(--mg-gap);
    padding: 0 var(--mg-inset);
    min-height: var(--mg-row);
    box-sizing: border-box;
    border-top: 1px solid var(--mg-line);
  }
  .mg-list .mg-table thead tr { min-height: 33px; background: var(--mg-subtle); color: var(--mg-muted); font-size: 12px; border: 0 }
  .mg-list .mg-table :is(th,td) { min-width: 0; padding: 0; text-align: left; font-weight: 400; overflow-wrap: anywhere }
  .mg-list .mg-table :is(th,td):last-child { text-align: right }
  .mg-list .mg-row:is(:hover,:focus-within) { background: var(--mg-hover) }
  .mg-list .mg-footer .el-pager li { margin-inline: 2px; background: transparent; color: var(--mg-muted); font-size: 12px }
  .mg-list .mg-footer .el-pager li.is-active { color: var(--mg-accent); border-color: var(--mg-accent) }
  .mg-list .mg-footer .el-pagination button { color: var(--mg-text) }
  .mg-list .mg-footer .el-pagination button:disabled { color: var(--mg-muted); opacity: 0.55 }
  @container mg-list (max-width: 560px) {
    .mg-list .mg-filters { gap: 6px }
    .mg-list .mg-search { order: -2; flex: 1 1 calc(100% - 155px) }
    .mg-list .mg-filters > .el-button { order: -1 }
    .mg-list .mg-filters > .el-select { flex: 1 1 40% }
    .mg-list .mg-heading p { flex: 1 1 120px }
    .mg-list .mg-table thead { position: absolute; clip-path: inset(50%); width: 1px; height: 1px; overflow: hidden }
    .mg-list .mg-table .mg-row {
      grid-template-columns: minmax(0, 1.3fr) minmax(70px, 1fr) minmax(96px, 1fr);
      grid-template-areas: 'name name actions' 'category status metric';
      row-gap: 4px;
      padding-block: 7px 9px;
      font-size: 12px;
    }
    .mg-list .mg-row:first-child { border-top: 0 }
    .mg-list .mg-row td:first-child { grid-area: name; font-size: 13px }
    .mg-list .mg-row td:nth-child(2) { grid-area: category }
    .mg-list .mg-row td:nth-child(3) { grid-area: status }
    .mg-list .mg-row td:nth-child(4) { grid-area: metric; text-align: right }
    .mg-list .mg-row td:last-child { grid-area: actions }
  }
</style>
