<template>
  <ManagementPage title="Telegram 运营看板" class="tg-dashboard">
    <div class="board">
      <header class="board-header mg-heading">
        <div>
          <h2>Telegram 运营看板</h2>
          <div class="subtitle" aria-live="polite">
            <span v-if="loading">正在读取看板…</span>
            <span v-else-if="progress">正在同步频道 {{ progress }}</span>
            <span v-else-if="data">更新于 {{ dateTime(data.asOf) }} · 北京时间</span>
          </div>
        </div>
        <div class="tools">
          <el-select v-model="botId" aria-label="筛选 Bot" filterable @change="changeBot">
            <el-option :value="0" label="全部 Bot" />
            <el-option v-for="bot in bots" :key="bot.ID" :label="bot.name || bot.username || 'Bot ' + bot.ID" :value="bot.ID" />
          </el-select>
          <el-button type="primary" :icon="Refresh" :loading="busy" @click="refresh()">刷新</el-button>
        </div>
      </header>
      <p v-if="error" class="warning" role="alert">{{ error }}</p>
      <el-skeleton v-if="!data && loading" :rows="6" animated />
      <template v-if="data">
        <section class="overview" aria-label="运营概览">
          <div v-for="card in overview" :key="card.label" class="box stat">
            <div class="stat-title"><span>{{ card.label }}</span><el-icon :class="card.tone"><component :is="card.icon" /></el-icon></div>
            <strong>{{ number(card.value) }}</strong>
            <div class="subtitle">{{ card.note }}</div>
          </div>
        </section>
        <DashboardChannels :channels="data.channels" :issues="issues" :syncing="syncing" :busy="busy" @sync="refresh" />
        <div class="bottom">
          <DashboardTrend :trend="data.trend" />
          <section class="box operations" aria-label="Bot 与资源">
            <h3>Bot 与资源</h3>
            <div class="operation-list">
              <div v-for="item in operations" :key="item.label" class="operation">
                <span>{{ item.label }}</span>
                <router-link v-if="item.to" :to="item.to" :class="{ warning: item.alert }">
                  {{ item.value }}<el-icon><ArrowRight /></el-icon>
                </router-link>
                <b v-else :class="{ warning: item.alert }">{{ item.value }}</b>
              </div>
            </div>
          </section>
        </div>
      </template>
    </div>
  </ManagementPage>
</template>

<script setup>
  import { computed, onActivated, onBeforeUnmount, onDeactivated, onMounted, ref, shallowRef } from 'vue'
  import { useRouter } from 'vue-router'
  import { ArrowRight, Finished, Promotion, Refresh, User, View } from '@element-plus/icons-vue'
  import ManagementPage from '@/components/management/management-page.vue'
  import { fileSize } from '@/plugin/tgbot/utils/file-library'
  import { getTgDashboard, syncTgDashboardChannel } from '@/plugin/tgbot/api/tg-dashboard'
  import DashboardTrend from './components/dashboard-trend.vue'
  import DashboardChannels from './components/dashboard-channels.vue'
  import { dateTime, measure, number } from './metrics'

  defineOptions({ name: 'Dashboard' })
  const router = useRouter()
  const data = shallowRef(null)
  const bots = shallowRef([])
  const botId = ref(0)
  const error = ref('')
  const loading = ref(false)
  const syncing = ref('')
  const progress = ref('')
  const issues = ref({})
  const busy = computed(() => loading.value || !!syncing.value)
  let generation = 0
  let active = false

  const overview = computed(() => {
    const { channels, published, recipients, claims, trend } = data.value
    const posts = channels.flatMap((ch) => ch.posts)
    const members = measure(channels, 'memberCount')
    const views = measure(posts, 'views')
    const today = trend.at(-1)
    return [
      { label: '频道订阅合计', value: members.value, icon: User, tone: 'blue',
        note: channels.length ? '已统计 ' + members.count + ' / ' + channels.length + ' 个频道' : '尚未绑定频道' },
      { label: '主帖浏览量', value: views.value, icon: View, tone: 'purple',
        note: posts.length ? '已统计 ' + views.count + ' / ' + posts.length + ' 条主帖' : '暂无已知主帖' },
      { label: '已发布主帖', value: published, icon: Promotion, tone: 'orange', note: '含群帖 · 今日 ' + number(today?.published) },
      { label: '成功领取', value: claims, icon: Finished, tone: 'green', note: number(recipients) + ' 人 · 今日 ' + number(today?.claims) + ' 次' }
    ]
  })

  function target(name, tab) {
    const route = router.getRoutes().find((r) => r.name === name)
    if (!route || (tab && !route.meta.btns?.[tab])) return null
    return { name, hash: tab ? '#' + tab : '' }
  }
  const operations = computed(() => {
    const d = data.value
    const list = d.bots.filter((b) => !botId.value || b.ID === botId.value)
    const available = list.filter((b) => b.status === 'available').length
    const receivers = list.filter((b) => b.receiver === 'running').length
    return [
      { label: '可用 Bot', value: available + ' / ' + list.length + ' · 接收中 ' + receivers, to: target('TelegramBots') },
      { label: '群组 / 仓库', value: number(d.groups) + ' / ' + number(d.warehouses), to: target('TelegramFiles', 'warehouses') },
      { label: '资源合集', value: number(d.resources) + ' 个 · ' + number(d.files) + ' 份文件', to: target('TelegramFiles', 'resources') },
      { label: '文件总量', value: fileSize(d.bytes) },
      { label: '有效分享', value: number(d.activeShares) + ' / ' + number(d.shares), to: target('TelegramFiles', 'shares') },
      { label: '发布队列', value: number(d.queue) + ' 条 · 待核对 ' + number(d.attention), alert: d.attention > 0, to: target('TelegramPublishing', 'queue') }
    ]
  })

  async function readSnapshot(id) {
    const response = await getTgDashboard(botId.value)
    if (generation !== id) return false
    if (response?.code !== 0 || !response.data) throw new Error('读取失败')
    data.value = response.data
    bots.value = response.data.bots
    return true
  }

  function syncIssue(results, manual, previous) {
    const failed = '同步未成功，已保留原数据'
    const cached = '30 秒内使用上次同步结果'
    if (results.length === 1) {
      const { status, countCurrent, updated, requested } = results[0]
      if (status === 'cached') return previous || (manual ? cached : '')
      if (!countCurrent && !updated) return failed
      if (!countCurrent) return '订阅人数未更新'
      if (updated < requested) return updated ? '部分主帖未更新' : '暂时无法读取主帖指标'
      return ''
    }
    // 同一频道可能有多个 Bot，只汇总本轮结果，避免某个 Bot 的失败掩盖已更新的数据。
    const statuses = new Set(results.map((result) => result.status))
    const updated = statuses.has('ok') || statuses.has('no_posts')
    if (statuses.has('partial') || (updated && statuses.has('unavailable'))) return '部分数据同步成功'
    if (statuses.has('unavailable')) return statuses.has('cached') ? '部分 Bot 同步失败，其余使用上次同步结果' : failed
    if (statuses.has('cached')) return updated ? '部分 Bot 已同步，其余使用上次同步结果' : cached
    return ''
  }

  // 首屏直接显示本地数据。逐个频道同步，切换范围后丢弃旧响应。
  async function refresh(chatId) {
    const id = ++generation
    error.value = ''
    loading.value = true
    syncing.value = ''
    progress.value = ''
    try {
      if (!await readSnapshot(id)) return
      loading.value = false
      const channels = data.value.channels.filter((ch) => !chatId || ch.chatId === chatId)
      for (const [i, ch] of channels.entries()) {
        syncing.value = ch.chatId
        progress.value = (i + 1) + ' / ' + channels.length
        const results = []
        for (const bot of ch.botRecordIds) {
          try {
            const result = await syncTgDashboardChannel(bot, ch.chatId)
            if (result?.code !== 0 || !result.data) throw new Error('同步失败')
            results.push(result.data)
          } catch {
            results.push({ status: 'unavailable' })
          }
          if (generation !== id) return
        }
        issues.value[ch.chatId] = syncIssue(results, !!chatId, issues.value[ch.chatId])
      }
      if (channels.length) await readSnapshot(id)
    } catch {
      if (generation === id) error.value = data.value ? '刷新失败，正在显示上次的数据。' : '无法读取看板，请检查权限或稍后刷新。'
    } finally {
      if (generation === id) {
        loading.value = false
        syncing.value = ''
        progress.value = ''
      }
    }
  }
  function changeBot() {
    data.value = null
    issues.value = {}
    refresh()
  }
  function activate() {
    if (active) return
    active = true
    refresh()
  }
  function deactivate() {
    active = false
    generation++
  }
  onMounted(activate)
  onActivated(activate)
  onDeactivated(deactivate)
  onBeforeUnmount(deactivate)
</script>

<style scoped>
  .board { display: grid; grid-template-columns: minmax(0, 1fr); gap: 14px; font-variant-numeric: tabular-nums; padding: 4px 0 12px }
  .board-header, .tools, .stat-title, .operation { display: flex; align-items: center; justify-content: space-between; gap: 10px }
  h2, h3, p { margin: 0; color: var(--mg-title) }
  h2 { font-size: 21px; line-height: 1.5; font-weight: 650 }
  h3 { font-size: 15px; font-weight: 600 }
  .tools .el-select { width: 184px; min-width: 0 }
  .subtitle { color: var(--mg-muted); font-size: 12px; margin-top: 3px }
  .board .box { min-width: 0; border: 1px solid var(--mg-line); border-radius: 10px; background: var(--mg-panel); padding: 16px 18px }
  .overview, .bottom { display: grid; gap: 12px; grid-template-columns: repeat(4, minmax(0, 1fr)) }
  .stat-title { color: var(--mg-text); font-size: 13px }
  .stat-title .el-icon { border-radius: 8px; font-size: 17px; width: 30px; height: 30px; background: color-mix(in srgb, currentColor 11%, transparent); flex-shrink: 0 }
  .blue { color: #299de0 }
  .purple { color: #9680ef }
  .orange { color: var(--mg-warning) }
  .green { color: var(--mg-success) }
  .stat strong { display: block; font-size: clamp(22px, 3.2cqw, 30px); font-weight: 650; margin: 4px 0; line-height: 1.25; color: var(--mg-title); overflow-wrap: anywhere }
  .bottom { grid-template-columns: minmax(0, 2fr) minmax(292px, 1fr) }
  .operations { display: flex; flex-direction: column; gap: 8px }
  .operation-list { flex: 1; display: grid }
  .operation { color: var(--mg-muted); min-height: 34px; flex-wrap: wrap; padding: 4px 0 }
  .operation + .operation { border-top: 1px solid var(--mg-line) }
  .operation b, .operation a { color: var(--mg-title); font-weight: 500; display: inline-flex; gap: 5px; align-items: center; text-decoration: none }
  .operation a:hover { color: var(--mg-accent) }
  .operation .el-icon { color: var(--mg-muted) }
  .warning, .operation .warning { color: var(--mg-warning) }
  @container mg-page (max-width: 740px) {
    .bottom { grid-template-columns: minmax(0, 1fr) }
    .overview { grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 8px }
    .board .box { padding: 12px }
  }
  @container mg-page (max-width: 520px) {
    .board { gap: 10px }
    .board-header { align-items: stretch; flex-direction: column }
    .tools .el-select { flex: 1 }
    .stat-title { gap: 2px }
    .stat-title .el-icon { width: 22px; height: 22px; font-size: 14px }
    .stat .subtitle { font-size: 11px }
  }
</style>
