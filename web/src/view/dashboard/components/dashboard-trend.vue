<template>
  <section class="box trends" aria-label="业务趋势">
    <div class="trend-header">
      <h3>业务趋势</h3>
      <div class="ranges" role="group" aria-label="统计天数">
        <button v-for="days in [7, 14, 30]" :key="days" type="button" :aria-pressed="range === days" @click="range = days">{{ days }} 天</button>
      </div>
    </div>
    <div class="legend">
      <span v-for="line in series" :key="line.key"><i :style="{ background: line.color }" />{{ line.name }} <b>{{ number(measure(daysShown, line.key).value) }}</b></span>
    </div>
    <VChart class="plot" :option="option" autoresize :init-options="{ renderer: 'svg' }" />
    <details>
      <summary>每日明细 · 北京时间</summary>
      <table>
        <thead><tr><th>日期</th><th v-for="line in series" :key="line.key">{{ line.name }}</th></tr></thead>
        <tbody>
          <tr v-for="day in daysShown.slice().reverse()" :key="day.date">
            <td>{{ day.date.slice(5) }}</td><td v-for="line in series" :key="line.key">{{ number(day[line.key]) }}</td>
          </tr>
        </tbody>
      </table>
    </details>
  </section>
</template>

<script setup>
  import { computed, ref } from 'vue'
  import { use } from 'echarts/core'
  import { LineChart } from 'echarts/charts'
  import { TooltipComponent, GridComponent } from 'echarts/components'
  import { SVGRenderer } from 'echarts/renderers'
  import VChart from 'vue-echarts'
  import { measure, number } from '../metrics'

  defineOptions({ name: 'DashboardTrend' })
  use([LineChart, TooltipComponent, GridComponent, SVGRenderer])
  const props = defineProps({ trend: { type: Array, required: true } })
  const series = [
    { key: 'resources', name: '新增合集', color: '#329bdf' },
    { key: 'published', name: '发布主帖', color: '#9483e7' },
    { key: 'claims', name: '成功领取', color: '#1db490' }
  ]
  const range = ref(7)
  const daysShown = computed(() => props.trend.slice(-range.value))
  const option = computed(() => ({
    animation: false,
    grid: { left: 8, right: 16, top: 12, bottom: 6, containLabel: true },
    tooltip: { trigger: 'axis', confine: true, renderMode: 'richText' },
    xAxis: {
      type: 'category', data: daysShown.value.map((d) => d.date.slice(5).replace('-', '/')),
      axisLabel: { color: 'var(--mg-muted)', hideOverlap: true, fontSize: 11 },
      boundaryGap: false, axisTick: { show: false }, axisLine: { lineStyle: { color: 'var(--mg-line)' } }
    },
    yAxis: {
      type: 'value', minInterval: 1, splitNumber: 4, axisLabel: { color: 'var(--mg-muted)', fontSize: 11 },
      splitLine: { lineStyle: { color: 'var(--mg-line)', type: 'dashed' } }
    },
    series: series.map(({ key, name, color }) => ({
      type: 'line', name, color, symbol: 'circle', symbolSize: 6, showSymbol: range.value === 7,
      data: daysShown.value.map((d) => d[key])
    }))
  }))
</script>

<style scoped>
  .trend-header, .ranges, .legend, .legend span { display: flex; align-items: center }
  .trend-header { justify-content: space-between; flex-wrap: wrap; gap: 6px }
  h3 { margin: 0; color: var(--mg-title); font-size: 15px; font-weight: 600 }
  .ranges { background: var(--mg-subtle); border-radius: 7px; padding: 3px; gap: 2px }
  button { font: inherit; font-size: 12px; cursor: pointer; border: none; background: none; border-radius: 5px; padding: 4px 10px; color: var(--mg-muted) }
  button[aria-pressed=true] { background: var(--mg-panel); box-shadow: 0 1px 3px #0001; color: var(--mg-accent); font-weight: 600 }
  .legend { margin: 12px 0 8px; gap: 6px 16px; flex-wrap: wrap; font-size: 12px; color: var(--mg-muted) }
  .legend span { gap: 5px }
  .legend i { width: 8px; height: 8px; border-radius: 50% }
  .legend b { font-size: 14px; font-weight: 600; color: var(--mg-title) }
  .plot { width: 100%; height: 178px }
  details { font-size: 12px; color: var(--mg-muted); margin-top: 6px }
  summary { cursor: pointer; width: max-content }
  table { width: 100%; border-collapse: collapse; text-align: right; margin-top: 6px }
  th, td { border-bottom: 1px solid var(--mg-line); padding: 5px 0; text-align: right }
  tr > :first-child { text-align: left }
</style>
