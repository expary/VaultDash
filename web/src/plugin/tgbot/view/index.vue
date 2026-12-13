<template>
  <section class="bot-page text-slate-900 dark:text-slate-100">
    <header class="flex flex-wrap items-center justify-between gap-4 mb-5">
      <div>
        <h1 class="text-xl font-semibold">Bot 管理</h1>
        <p class="mt-1.5 text-sm text-slate-500 dark:text-slate-400">
          已绑定文件仓库的 Bot 会标记为「已占用」，解绑后可重新选择。
        </p>
      </div>
      <el-button type="primary" :icon="Plus" @click="editor.open()"
        >添加 Bot</el-button
      >
    </header>
    <div
      class="bot-panel bg-white dark:bg-slate-900 border border-solid border-slate-200 dark:border-slate-700 rounded-xl overflow-hidden"
    >
      <div class="toolbar flex flex-wrap items-center justify-between gap-3">
        <h2 class="text-sm font-semibold flex items-center gap-2">
          {{ query ? '搜索结果' : '已暂存'
          }}<span class="count" aria-live="polite">{{ total }}</span>
        </h2>
        <div class="search flex items-center gap-2">
          <el-input
            v-model="keyword"
            :prefix-icon="Search"
            clearable
            maxlength="64"
            placeholder="搜索名称、用户名、ID 或备注"
            aria-label="搜索 Bot"
            @input="scheduleSearch"
            @keydown.enter.prevent="search"
            @clear="search"
          />
          <el-button
            :icon="Refresh"
            aria-label="刷新列表"
            title="刷新列表并重新检测当前页"
            :loading="loading"
            @click="load(true)"
          />
        </div>
      </div>
      <div v-loading="loading" class="list-area">
        <div v-if="failed" class="placeholder">
          <el-icon :size="36"><Warning /></el-icon>
          <h3>列表加载失败</h3>
          <el-button @click="load()">重新加载</el-button>
        </div>
        <div v-else-if="!items.length && !loading" class="placeholder">
          <template v-if="query">
            <el-icon :size="40"><Search /></el-icon>
            <h3>没有匹配的 Bot</h3>
            <el-button @click="clearSearch">清空搜索</el-button>
          </template>
          <template v-else>
            <svg
              width="148"
              height="106"
              viewBox="0 0 148 106"
              aria-hidden="true"
              fill="none"
            >
              <ellipse
                cx="74"
                cy="94"
                rx="53"
                ry="5"
                fill="#388fef"
                opacity=".09"
              />
              <circle cx="73" cy="51" r="44" fill="#388fef" opacity=".08" />
              <path
                d="M19 65C-5 38 43 24 92 31s61 32 33 44"
                stroke="#68a6e7"
                stroke-dasharray="3 5"
                stroke-linecap="round"
              />
              <g stroke="#6aa9ed" stroke-width="2" stroke-linecap="round">
                <path d="M25 23h8m-4-4v8m94 49h6m-3-3v6M72 20v13" />
                <circle cx="72" cy="16" r="4" fill="#d8edff" />
                <rect
                  x="33"
                  y="47"
                  width="78"
                  height="20"
                  rx="8"
                  fill="#a9d4ff"
                />
                <rect
                  x="41"
                  y="32"
                  width="62"
                  height="51"
                  rx="15"
                  fill="#eff7ff"
                />
              </g>
              <rect
                x="48"
                y="42"
                width="48"
                height="26"
                rx="10"
                fill="#2563a8"
              />
              <path
                d="M61 52v6m22-6v6M67 74h10"
                stroke="#9fe6ff"
                stroke-width="4"
                stroke-linecap="round"
              />
              <circle cx="105" cy="32" r="17" fill="#229ed9" />
              <path
                d="M94 31.5 114 24l-3.5 16-7-5.3 6.2-6.4-9.4 5.2z"
                fill="white"
                stroke="white"
                stroke-linejoin="round"
              />
            </svg>
            <h3>还没有暂存的 Bot</h3>
            <p>从 BotFather 获取 Token 后，添加你的第一个 Bot。</p>
            <el-button type="primary" plain :icon="Plus" @click="editor.open()"
              >添加第一个 Bot</el-button
            >
          </template>
        </div>
        <ul v-else class="bot-list">
          <li v-for="item in items" :key="item.ID" class="bot-row">
            <div class="identity flex gap-3 items-center min-w-0">
              <button
                type="button"
                class="avatar"
                :aria-label="'查看 ' + displayName(item) + ' 的详情'"
                @click="showDetails(item)"
              >
                <img
                  v-if="item.avatar"
                  :src="'data:image/jpeg;base64,' + item.avatar"
                  alt=""
                />
                <el-icon v-else :size="21"><Promotion /></el-icon>
              </button>
              <div class="min-w-0">
                <div class="flex items-center gap-2">
                  <h3
                    class="font-medium truncate text-base"
                    :title="displayName(item)"
                  >
                    {{ displayName(item) }}
                  </h3>
                  <el-tag v-if="item.apiMode === 'local'" size="small" type="primary">本地 API</el-tag>
                  <span
                    class="health"
                    :data-status="health(item).key"
                    :title="health(item).hint"
                    role="status"
                  >
                    <span class="status-dot" aria-hidden="true"></span
                    >{{ health(item).label }}
                  </span>
                </div>
                <div
                  v-if="item.username"
                  class="handle truncate"
                  :title="'@' + item.username"
                >
                  @{{ item.username }}
                </div>
                <div class="bot-id">ID {{ item.botId }}</div>
              </div>
            </div>
            <div class="local-info min-w-0">
              <p
                v-if="alias(item) && alias(item) !== displayName(item)"
                class="alias truncate"
                :title="alias(item)"
              >
                {{ alias(item) }}
              </p>
              <p class="note" :title="item.note">
                {{ item.note || '暂无备注' }}
              </p>
            </div>
            <div
              class="updated"
              :title="'资料更新于 ' + formatDate(item.UpdatedAt)"
            >
              <span>最近检测</span>
              {{ item.checkedAt ? formatDate(item.checkedAt) : '—' }}
            </div>
            <div class="actions">
              <el-button link type="primary" @click="showDetails(item)"
                >详情</el-button
              >
              <el-button
                link
                type="primary"
                :disabled="item.checking"
                @click="check(item)"
                >检测</el-button
              >
              <el-button link type="primary" @click="fileConfig.open(item)">文件设置</el-button>
              <el-button link type="primary" @click="editor.open(item)"
                >编辑</el-button
              >
              <el-button link type="danger" @click="confirmRemove(item)"
                >移除</el-button
              >
            </div>
          </li>
        </ul>
      </div>
      <div v-if="total > PAGE_SIZE" class="flex justify-end px-4 py-4">
        <el-pagination
          :current-page="page"
          :page-size="PAGE_SIZE"
          :total="total"
          :pager-count="5"
          layout="prev, pager, next"
          @current-change="changePage"
        />
      </div>
    </div>
    <p class="privacy flex gap-1.5 items-center mt-3">
      <el-icon><Lock /></el-icon>仅当前账号可见，Token 加密保存且不回显。
    </p>
    <BotEditor ref="editor" @saved="onSaved" />
    <FileConfig ref="fileConfig" />
    <el-drawer
      v-model="detailsVisible"
      title="Bot 详情"
      size="min(540px, 100vw)"
      append-to-body
      destroy-on-close
    >
      <div v-if="selected" class="profile">
        <div class="profile-summary">
          <div class="avatar profile-avatar">
            <img
              v-if="selected.avatar"
              :src="'data:image/jpeg;base64,' + selected.avatar"
              :alt="displayName(selected) + ' 的头像'"
            />
            <el-icon v-else :size="36"><Promotion /></el-icon>
          </div>
          <div class="profile-identity">
            <h2>{{ displayName(selected) }}</h2>
            <a
              v-if="selected.username"
              :href="'https://t.me/' + selected.username"
              target="_blank"
              rel="noopener noreferrer"
              class="profile-link"
            >
              @{{ selected.username }} <el-icon><TopRight /></el-icon>
            </a>
            <span v-else class="profile-muted">{{
              selected.checking ? '正在获取用户名…' : '暂无用户名'
            }}</span>
            <div class="profile-muted">
              Bot ID <span>{{ selected.botId }}</span>
            </div>
          </div>
        </div>
        <el-tabs v-model="detailTab" stretch>
          <el-tab-pane label="Bot 资料" name="info">
            <p v-if="profileMessage" class="profile-message" role="status">
              {{ profileMessage }}
            </p>
            <dl class="profile-text">
              <div>
                <dt>Bot 简介</dt>
                <dd>{{ descriptionText(selected.shortDescription) }}</dd>
              </div>
              <div>
                <dt>详细描述</dt>
                <dd>{{ descriptionText(selected.description) }}</dd>
              </div>
            </dl>
            <p
              v-if="
                !selected.checking &&
                selected.status === 'available' &&
                !selected.descriptionsCurrent
              "
              class="profile-muted mt-2"
            >
              部分文字资料暂未更新，已保留上次同步的内容。
            </p>
            <h3 class="profile-heading">功能与权限</h3>
            <BotCapabilities :bot="selected" />
            <h3 class="profile-heading">本地信息</h3>
            <dl class="profile-fields">
              <div>
                <dt>本地别名</dt>
                <dd>{{ alias(selected) || '未设置' }}</dd>
              </div>
              <div>
                <dt>备注</dt>
                <dd>{{ selected.note || '暂无备注' }}</dd>
              </div>
              <div>
                <dt>添加时间</dt>
                <dd>{{ formatDate(selected.CreatedAt) }}</dd>
              </div>
              <div>
                <dt>资料同步时间</dt>
                <dd>
                  {{
                    selected.profileSyncedAt
                      ? formatDate(selected.profileSyncedAt)
                      : '尚未同步'
                  }}
                </dd>
              </div>
              <div>
                <dt>最近检测</dt>
                <dd>
                  {{
                    selected.checkedAt
                      ? formatDate(selected.checkedAt)
                      : '尚未检测'
                  }}
                </dd>
              </div>
            </dl>
          </el-tab-pane>
          <el-tab-pane name="groups">
            <template #label>
              群聊与频道<span v-if="groupCount > 0" class="count ml-2">{{
                groupCount
              }}</span>
            </template>
            <BotGroups
              :key="selected.ID"
              :id="selected.ID"
              :active="detailsVisible && detailTab === 'groups'"
              @count="groupCount = $event"
            />
          </el-tab-pane>
        </el-tabs>
      </div>
      <template v-if="detailTab === 'info'" #footer>
        <el-button
          v-if="selected"
          type="primary"
          :icon="Refresh"
          :loading="selected.checking"
          @click="check(selected)"
        >
          {{ selected.checking ? '正在同步' : '同步资料' }}
        </el-button>
      </template>
    </el-drawer>
  </section>
</template>

<script setup>
  import { computed, onBeforeUnmount, ref } from 'vue'
  import { ElMessage, ElMessageBox } from 'element-plus'
  import { Plus, Refresh, Search, TopRight } from '@element-plus/icons-vue'
  import { formatDate } from '@/utils/format'
  import { checkTgBot, getTgBotList, deleteTgBot } from '../api/tg-bot'
  import BotCapabilities from '../components/bot-capabilities.vue'
  import BotGroups from '../components/bot-groups.vue'
  import BotEditor from '../form/bot-editor.vue'
  import FileConfig from '../form/file-config.vue'

  defineOptions({ name: 'TelegramBots' })
  const editor = ref()
  const fileConfig = ref()
  const items = ref([])
  const detailsVisible = ref(false)
  const detailTab = ref('info')
  const groupCount = ref(0)
  const selectedId = ref(null)
  const selected = computed(() =>
    items.value.find((item) => item.ID === selectedId.value)
  )
  const alias = (item) => (item.name === 'Bot ' + item.botId ? '' : item.name)
  const displayName = (item) => item.telegramName || item.name
  const profileMessage = computed(() => {
    const item = selected.value
    if (!item || item.checking) return ''
    if (item.status !== 'available') {
      const reason =
        item.status === 'invalid'
          ? 'Token 不可用，请编辑并更换 Token。'
          : '暂时无法连接 Telegram，请稍后重试。'
      return reason + (item.profileSyncedAt ? '当前显示上次同步的资料。' : '')
    }
    if (item.avatarStatus === 'unknown')
      return item.avatar
        ? '头像暂时无法更新，已保留上次的头像。'
        : '头像暂时无法获取，请稍后重试。'
    if (item.avatarStatus === 'none') return '此 Bot 暂未设置 Telegram 头像。'
    return ''
  })
  function descriptionText(text) {
    if (text == null) return selected.value?.checking ? '正在获取…' : '暂未获取'
    return text || '未设置'
  }
  function showDetails(item) {
    detailTab.value = 'info'
    groupCount.value = 0
    if (item.status === 'available' && !item.descriptionsCurrent) check(item)
    selectedId.value = item.ID
    detailsVisible.value = true
  }
  const total = ref(0)
  const page = ref(1)
  const PAGE_SIZE = 10
  const CHECK_INTERVAL_MS = 60000
  const STATUS_MAX_AGE_MS = 300000
  const keyword = ref('')
  const query = ref('')
  const loading = ref(false)
  const failed = ref(false)
  let timer
  let requestId = 0

  const BOT_STATUSES = {
    occupied: {
      key: 'occupied',
      label: '已占用',
      hint: '已绑定文件仓库，解绑后可重新选择'
    },
    unchecked: { key: 'unchecked', label: '待检测', hint: '尚未检测此 Token' },
    checking: {
      key: 'checking',
      label: '检测中',
      hint: '正在向 Telegram 确认 Token'
    },
    available: {
      key: 'available',
      label: '可用',
      hint: 'Telegram 已确认 Token 有效，不代表 Bot 正在运行'
    },
    invalid: {
      key: 'invalid',
      label: '不可用',
      hint: 'Telegram 未接受此 Token，请检查或更换 Token'
    },
    unknown: {
      key: 'unknown',
      label: '待确认',
      hint: '暂时无法确认，请稍后重新检测'
    }
  }
  function health(item) {
    if (item.occupied) return BOT_STATUSES.occupied
    return item.checking
      ? BOT_STATUSES.checking
      : BOT_STATUSES[item.status] || BOT_STATUSES.unchecked
  }
  async function check(item) {
    if (item.checking) return
    item.checking = true
    try {
      const res = await checkTgBot({ id: item.ID })
      if (res.code === 0) {
        Object.assign(item, res.data)
      } else item.status = 'unknown'
    } catch {
      item.status = 'unknown'
    } finally {
      item.checking = false
    }
  }
  function checkVisible(force = false) {
    if (document.hidden || failed.value) return
    for (const item of items.value) {
      const needsProfile = item.status === 'available' && !item.profileSyncedAt
      if (
        force ||
        needsProfile ||
        !item.checkedAt ||
        Date.now() - Date.parse(item.checkedAt) >= STATUS_MAX_AGE_MS
      )
        check(item)
    }
  }
  async function load(force = false) {
    const id = ++requestId
    loading.value = true
    failed.value = false
    try {
      const res = await getTgBotList({
        keyword: query.value,
        page: page.value,
        pageSize: PAGE_SIZE
      })
      if (id !== requestId) return
      if (res.code !== 0) {
        failed.value = true
        return
      }
      total.value = res.data.total
      const lastPage = Math.max(1, Math.ceil(total.value / PAGE_SIZE))
      if (page.value > lastPage) return changePage(lastPage)
      items.value = res.data.list || []
      checkVisible(force)
    } catch {
      if (id === requestId) failed.value = true
    } finally {
      if (id === requestId) loading.value = false
    }
  }
  function scheduleSearch() {
    clearTimeout(timer)
    timer = setTimeout(search, 300)
  }
  function search() {
    clearTimeout(timer)
    const input = keyword.value.trim()
    if (/[0-9]+:[A-Za-z0-9_-]{12,}/.test(input)) {
      keyword.value = ''
      ElMessage.warning('请用 Bot ID 搜索，不要输入 Token')
    }
    query.value = keyword.value.trim()
    changePage(1)
  }
  function clearSearch() {
    keyword.value = ''
    search()
  }
  function changePage(value) {
    page.value = value
    return load()
  }
  function onSaved(editing) {
    if (editing) changePage(1)
    else clearSearch()
  }
  async function confirmRemove(item) {
    const confirmed = await ElMessageBox.confirm(
      '将从 VaultDash 永久移除「' +
        displayName(item) +
        '」及其 Token、配置和领取记录。若有关联仓库，请先解绑。Telegram 上的 Bot 和原件会保留。',
      '移除 Bot',
      {
        type: 'warning',
        confirmButtonText: '确认移除',
        cancelButtonText: '取消',
        confirmButtonClass: 'el-button--danger'
      }
    ).catch(() => false)
    if (!confirmed) return
    const res = await deleteTgBot({ id: item.ID }).catch(() => null)
    if (res?.code === 0) {
      ElMessage.success('已移除 Bot')
      await load()
    }
  }
  function refreshStale() {
    if (!loading.value) checkVisible()
  }
  const interval = setInterval(refreshStale, CHECK_INTERVAL_MS)
  document.addEventListener('visibilitychange', refreshStale)
  onBeforeUnmount(() => {
    requestId++
    clearTimeout(timer)
    clearInterval(interval)
    document.removeEventListener('visibilitychange', refreshStale)
  })
  load()
</script>

<style scoped>
  .bot-page {
    padding: 24px 20px;
    --divider: #e5eaf2;
    --subtle: #64748b;
  }
  :global(.dark .bot-page) {
    --divider: #29364a;
    --subtle: #94a3b8;
  }
  .toolbar {
    padding: 17px 21px;
    border-bottom: 1px solid var(--divider);
  }
  .count {
    background: var(--el-fill-color);
    color: var(--el-text-color-regular);
    padding: 2px 8px;
    font-size: 12px;
    line-height: 16px;
    border-radius: 7px;
  }
  .search {
    width: min(100%, 325px);
  }
  .search .el-button {
    width: 34px;
  }
  .list-area {
    min-height: 120px;
  }
  .placeholder {
    min-height: clamp(300px, 47vh, 470px);
    padding: 30px 16px;
    display: flex;
    flex-direction: column;
    align-items: center;
    justify-content: center;
    text-align: center;
    color: var(--subtle);
  }
  .placeholder h3 {
    margin: 16px 0 6px;
    font-size: 17px;
    font-weight: 600;
    color: var(--el-text-color-primary);
  }
  .placeholder p {
    font-size: 14px;
    line-height: 1.6;
  }
  .placeholder .el-button {
    margin-top: 20px;
  }
  .bot-list {
    list-style: none;
    margin: 0;
    padding: 0;
  }
  .bot-row {
    padding: 18px 21px;
    display: grid;
    grid-template-columns: minmax(210px, 1.4fr) minmax(100px, 1fr) 151px 246px;
    gap: 15px;
    align-items: center;
  }
  .bot-row + .bot-row {
    border-top: 1px solid var(--divider);
  }
  .avatar {
    display: grid;
    place-items: center;
    width: 48px;
    height: 48px;
    flex: none;
    color: #229ed9;
    background: #229ed91a;
    border-radius: 50%;
    border: 0;
    padding: 0;
    overflow: hidden;
  }
  button.avatar {
    cursor: pointer;
  }
  .avatar img {
    width: 100%;
    height: 100%;
    object-fit: cover;
  }
  .handle {
    color: var(--el-color-primary);
    font-size: 13px;
    line-height: 1.65;
  }
  .alias {
    font-size: 14px;
    font-weight: 500;
    margin-bottom: 3px;
  }
  .profile {
    --subtle: var(--el-text-color-secondary);
    color: var(--el-text-color-primary);
  }
  .profile :deep(.el-tabs__content) {
    padding-top: 14px;
  }
  .profile-summary {
    display: flex;
    align-items: center;
    padding: 0 2px 17px;
    gap: 16px;
  }
  .profile-avatar {
    width: 72px;
    height: 72px;
  }
  .profile-identity {
    min-width: 0;
    display: grid;
    justify-items: start;
    gap: 4px;
  }
  .profile-text {
    margin: 3px 0 0;
    padding: 13px 15px;
    background: var(--el-fill-color-light);
    border-radius: 10px;
  }
  .profile-text > div {
    display: grid;
    grid-template-columns: 64px minmax(0, 1fr);
    gap: 12px;
    font-size: 14px;
    line-height: 1.65;
  }
  .profile-text > div + div {
    margin-top: 10px;
  }
  .profile-text dt {
    color: var(--el-text-color-regular);
  }
  .profile-text dd {
    margin: 0;
    white-space: pre-wrap;
    overflow-wrap: anywhere;
  }
  .profile-summary h2 {
    max-width: 100%;
    overflow-wrap: anywhere;
    font-weight: 600;
    font-size: 21px;
  }
  .profile-link {
    color: var(--el-color-primary);
    display: inline-flex;
    align-items: center;
    gap: 5px;
    font-size: 14px;
    overflow-wrap: anywhere;
  }
  .profile-link:hover {
    text-decoration: underline;
  }
  .profile-muted {
    font-size: 13px;
    color: var(--subtle);
  }
  .profile-message {
    color: var(--el-text-color-regular);
    background: var(--el-fill-color-light);
    border-radius: 8px;
    padding: 10px 14px;
    font-size: 13px;
    margin: 0 0 16px;
    line-height: 1.6;
  }
  .profile-heading {
    font-size: 15px;
    font-weight: 600;
    margin: 20px 0 9px;
  }
  .profile-fields {
    padding: 0 16px;
    margin: 0;
    border: 1px solid var(--el-border-color-lighter);
    border-radius: 12px;
  }
  .profile-fields > div {
    display: flex;
    justify-content: space-between;
    gap: 16px;
    padding: 10px 0;
    font-size: 13px;
    line-height: 1.5;
  }
  .profile-fields > div + div {
    border-top: 1px solid var(--el-border-color-lighter);
  }
  .profile-fields dt {
    color: var(--el-text-color-regular);
    flex: none;
  }
  .profile-fields dd {
    margin: 0;
    text-align: right;
    overflow-wrap: anywhere;
    white-space: pre-line;
  }
  .bot-id,
  .note,
  .updated {
    color: var(--subtle);
    font-size: 13px;
    line-height: 1.65;
    overflow-wrap: anywhere;
  }
  .bot-id {
    font-size: 12px;
    font-variant-numeric: tabular-nums;
  }
  .health {
    display: inline-flex;
    align-items: center;
    flex: none;
    gap: 5px;
    color: var(--subtle);
    font-size: 12px;
    white-space: nowrap;
  }
  .status-dot {
    width: 8px;
    height: 8px;
    border-radius: 50%;
    background: currentColor;
  }
  .health[data-status='available'] {
    color: #047857;
  }
  .health[data-status='occupied'] {
    color: var(--el-color-warning-dark-2);
  }
  .health[data-status='invalid'] {
    color: #dc2626;
  }
  .health[data-status='unknown'] {
    color: #b45309;
  }
  .dark .health[data-status='available'] {
    color: #34d399;
  }
  .dark .health[data-status='occupied'] {
    color: #fbbf24;
  }
  .dark .health[data-status='invalid'] {
    color: #fb7185;
  }
  .dark .health[data-status='unknown'] {
    color: #fbbf24;
  }
  .health[data-status='checking'] .status-dot {
    background: transparent;
    border: 2px solid currentColor;
    border-right-color: transparent;
    animation: checking 0.8s linear infinite;
  }
  @keyframes checking {
    to {
      transform: rotate(360deg);
    }
  }
  @media (prefers-reduced-motion: reduce) {
    .health[data-status='checking'] .status-dot {
      animation: none;
    }
  }
  .note {
    white-space: pre-line;
    display: -webkit-box;
    -webkit-line-clamp: 2;
    -webkit-box-orient: vertical;
    overflow: hidden;
  }
  .updated span {
    display: block;
    font-size: 12px;
  }
  .actions {
    justify-self: end;
    white-space: nowrap;
  }
  .privacy {
    font-size: 12px;
    color: var(--subtle);
    line-height: 1.6;
  }
  @media (max-width: 1180px) {
    .bot-row {
      grid-template-columns: minmax(0, 1fr) auto;
      gap: 8px;
    }
    .actions {
      grid-row: 1;
      grid-column: 2;
    }
    .local-info,
    .updated {
      grid-column: 1 / -1;
    }
    .updated,
    .updated span {
      display: inline;
      font-size: 12px;
    }
  }
  @media (max-width: 720px) {
    .bot-page {
      padding: 16px 5px;
    }
    .toolbar,
    .bot-row {
      padding: 14px;
    }
    .search {
      width: 100%;
    }
    .bot-row .avatar {
      width: 40px;
      height: 40px;
    }
    .placeholder {
      min-height: 270px;
    }
  }
  @media (max-width: 640px) {
    .bot-row {
      grid-template-columns: minmax(0, 1fr);
    }
    .actions {
      grid-row: auto;
      grid-column: 1;
      justify-self: start;
    }
  }
</style>
