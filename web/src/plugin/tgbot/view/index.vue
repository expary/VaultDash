<template>
  <ManagementPage title="Bot 管理" class="bot-page">
    <ManagementList title="Bot 管理" class="bot-list" :columns="columns" :rows="items" :total="total" :page="page"
      :page-size="PAGE_SIZE" :loading="loading" :failed="failed" :filtered="!!query" :icon="Promotion" empty="还没有暂存的 Bot"
      refresh-title="刷新列表并重新检测当前页" @page="changePage" @search="search" @refresh="load(true)" @retry="load()" @reset="clearSearch">
      <template #heading><h2>{{ query ? '搜索结果' : 'Bot 管理' }}</h2></template>
      <template #action><el-button type="primary" :icon="Plus" @click="editor.open()">添加 Bot</el-button></template>
      <template #filters>
        <el-input v-model="keyword" class="mg-search" :prefix-icon="Search" clearable maxlength="64"
          placeholder="搜索名称、用户名、ID 或备注" aria-label="搜索 Bot" @input="scheduleSearch" @clear="search" />
        <el-button v-if="query" link type="primary" @click="clearSearch">重置</el-button>
      </template>
      <template #empty><p>从 BotFather 获取 Token 后，点击「添加 Bot」。</p></template>
      <template #name="{ row }">
        <ShortName :name="displayName(row)" @click="showDetails(row)">
          <span class="avatar">
            <img v-if="row.avatar" :src="'data:image/jpeg;base64,' + row.avatar" alt="" />
            <el-icon v-else :size="16"><Promotion /></el-icon>
          </span>
        </ShortName>
      </template>
      <template #username="{ row }">
        <span class="mg-clip" :title="handle(row)">{{ handle(row) }}</span>
      </template>
      <template #status="{ row }">
        <span class="mg-status" :data-type="statusColors[health(row).key]" :title="health(row).hint" role="status">{{ health(row).label }}</span>
      </template>
      <template #time="{ row }"><time :title="fileDate(row.checkedAt)">{{ shortDate(row.checkedAt) }}</time></template>
      <template #actions="{ row }">
        <RecordActions :name="displayName(row)" @detail="showDetails(row)" @command="operate(row, $event)">
          <el-dropdown-item command="check" :disabled="row.checking">检测连接</el-dropdown-item>
          <el-dropdown-item command="config">文件设置</el-dropdown-item>
          <el-dropdown-item command="edit">编辑 Bot</el-dropdown-item>
          <el-dropdown-item command="remove" divided><span class="text-red-500">移除 Bot</span></el-dropdown-item>
        </RecordActions>
      </template>
      <template #note><p class="mg-note">已占用的 Bot 需解绑仓库后才能重新选择。Token 加密保存，仅当前账号可管理。</p></template>
    </ManagementList>
    <BotEditor ref="editor" @saved="onSaved" />
    <FileConfig ref="fileConfig" />
    <el-drawer
      class="mg-drawer"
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
                <dt>连接状态</dt>
                <dd>{{ (selected.checking ? BOT_STATUSES.checking : BOT_STATUSES[selected.status] || BOT_STATUSES.unchecked).label }}</dd>
              </div>
              <div>
                <dt>文件仓库</dt>
                <dd>{{ selected.occupied ? '已占用' : '未绑定' }}</dd>
              </div>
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
                <dt>更新时间</dt>
                <dd>{{ formatDate(selected.UpdatedAt) }}</dd>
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
  </ManagementPage>
</template>

<script setup>
  import { computed, onBeforeUnmount, ref } from 'vue'
  import { ElMessage, ElMessageBox } from 'element-plus'
  import { Plus, Refresh, Search, TopRight, Promotion } from '@element-plus/icons-vue'
  import { formatDate } from '@/utils/format'
  import { checkTgBot, getTgBotList, deleteTgBot } from '../api/tg-bot'
  import ManagementPage from '@/components/management/management-page.vue'
  import ManagementList from '@/components/management/management-list.vue'
  import ShortName from '@/components/management/short-name.vue'
  import RecordActions from '@/components/management/record-actions.vue'
  import { fileDate, shortDate } from '../utils/file-library'
  import BotCapabilities from '../components/bot-capabilities.vue'
  import BotGroups from '../components/bot-groups.vue'
  import BotEditor from '../form/bot-editor.vue'
  import FileConfig from '../form/file-config.vue'

  defineOptions({ name: 'TelegramBots' })
  const columns = { name: 'Bot 名称', username: '用户名', status: '状态', time: '最近检测', actions: '操作' }
  const statusColors = { available: 'success', occupied: 'warning', unknown: 'warning', invalid: 'danger', checking: 'primary' }
  const handle = item => item.username ? '@' + item.username : 'ID ' + item.botId
  function operate(item, action) {
    if (action === 'check') return check(item)
    if (action === 'config') return fileConfig.value.open(item)
    if (action === 'edit') return editor.value.open(item)
    if (action === 'remove') return confirmRemove(item)
  }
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
  .bot-list { --mg-category: clamp(118px, 23cqi, 280px) }
  .count {
    background: var(--el-fill-color);
    color: var(--el-text-color-regular);
    padding: 2px 8px;
    font-size: 12px;
    line-height: 16px;
    border-radius: 7px;
  }
  .avatar {
    display: grid;
    place-items: center;
    width: 28px;
    height: 28px;
    flex: none;
    color: #229ed9;
    background: #229ed91a;
    border-radius: 50%;
    border: 0;
    padding: 0;
    overflow: hidden;
  }
  .avatar img {
    width: 100%;
    height: 100%;
    object-fit: cover;
  }
  .profile {
    --subtle: var(--el-text-color-secondary);
    color: var(--el-text-color-primary);
  }
  .profile :deep(.el-tabs__content) {
    padding-top: 12px;
  }
  .profile-summary {
    display: flex;
    align-items: center;
    padding: 0 0 12px;
    gap: 12px;
  }
  .profile-avatar {
    width: 56px;
    height: 56px;
  }
  .profile-identity {
    min-width: 0;
    display: grid;
    justify-items: start;
    gap: 4px;
  }
  .profile-text {
    margin: 3px 0 0;
    padding: 12px;
    background: var(--el-fill-color-light);
    border-radius: var(--mg-radius);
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
    font-size: 18px;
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
    padding: 8px 12px;
    font-size: 13px;
    margin: 0 0 16px;
    line-height: 1.6;
  }
  .profile-heading {
    font-size: 15px;
    font-weight: 600;
    margin: var(--mg-section) 0 8px;
  }
  .profile-fields {
    padding: 0 12px;
    margin: 0;
    border: 1px solid var(--el-border-color-lighter);
    border-radius: var(--mg-radius);
  }
  .profile-fields > div {
    display: flex;
    justify-content: space-between;
    gap: 12px;
    padding: 8px 0;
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
</style>
