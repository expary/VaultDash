<template>
  <section class="groups">
    <header>
      <h3 v-if="loaded">
        群聊 {{ groups.length - channels }} <span>·</span> 频道 {{ channels }}
      </h3>
      <h3 v-else>群聊与频道</h3>
      <el-button
        :icon="Refresh"
        :disabled="!!busy"
        :loading="busy === 'discover'"
        @click="discover"
        >同步列表</el-button
      >
    </header>
    <p class="hint">{{ guidance }}</p>
    <form class="group-lookup" autocomplete="off" @submit.prevent="verify()">
      <el-input
        v-model="query"
        aria-label="群聊或频道 ID、用户名或消息链接"
        placeholder="ID、@用户名或消息链接"
        clearable
        maxlength="512"
        :disabled="!!busy"
      />
      <el-button
        type="primary"
        native-type="submit"
        :loading="busy === 'lookup'"
        :disabled="!!busy || !query.trim()"
        >核验</el-button
      >
    </form>
    <p v-if="feedback" class="feedback" role="status">{{ feedback }}</p>
    <div v-if="failed" class="empty">
      <p>列表加载失败</p>
      <el-button @click="load">重新加载</el-button>
    </div>
    <el-skeleton
      v-else-if="!loaded || (busy === 'discover' && !groups.length)"
      :rows="3"
      animated
    />
    <div v-else-if="!groups.length" class="empty">
      <el-icon :size="36"><ChatDotRound /></el-icon>
      <strong>暂无已核验的群聊或频道</strong>
      <span>可粘贴群消息或频道帖子的链接进行核验。</span>
    </div>
    <ul v-else class="group-list">
      <li v-for="group in groups" :key="group.chatId">
        <details>
          <summary class="chat-profile" :title="group.title" :aria-label="group.title + '，查看群组资料和权限'">
            <GroupAvatar :group="group" :size="34" />
            <span class="chat-info">
              <span class="group-title">
                <strong>{{ group.title }}</strong>
                <el-tag
                  size="small"
                  :type="admin(group) ? 'success' : 'info'"
                  effect="light"
                >
                  {{
                    group.type === 'channel' && group.role === 'creator'
                      ? '频道所有者'
                      : ROLES[group.role]
                  }}
                </el-tag>
              </span>
              <span class="chat-facts">
                <span class="chat-kind">{{ CHAT_TYPES[group.type] }}</span>
                <span class="visibility" :title="VISIBILITY_HINT">
                  <el-icon
                    ><component
                      :is="
                        group.visibility === 'public'
                          ? Unlock
                          : group.visibility === 'private'
                          ? Lock
                          : QuestionFilled
                      "
                  /></el-icon>
                  {{ VISIBILITY[group.visibility] || '待确认' }}
                </span>
                <span class="member-count"
                  ><el-icon><User /></el-icon>{{ memberCount(group) }}</span
                >
              </span>
            </span>
            <el-icon class="group-caret"><ArrowDown /></el-icon>
          </summary>
          <div class="group-full-name">{{ group.title }}</div>
          <div class="group-meta">
            <span>ID {{ group.chatId }}</span>
            <a
              v-if="group.username"
              :href="'https://t.me/' + group.username"
              target="_blank"
              rel="noopener noreferrer"
              >@{{ group.username }}</a
            >
          </div>
          <GroupPermissions :group="group" />
          <div class="group-time">
            <span>上次核验 {{ formatDate(group.verifiedAt) }}</span>
            <el-button
              link
              type="primary"
              :loading="busy === group.chatId"
              :disabled="!!busy"
              @click="verify(group.chatId)"
              >重新核验</el-button
            >
          </div>
        </details>
      </li>
    </ul>
  </section>
</template>

<script setup>
  import { computed, onBeforeUnmount, ref, watch } from 'vue'
  import {
    ArrowDown,
    ChatDotRound,
    Lock,
    QuestionFilled,
    Refresh,
    Unlock,
    User
  } from '@element-plus/icons-vue'
  import GroupAvatar from './group-avatar.vue'
  import GroupPermissions from './group-permissions.vue'
  import { groupReference } from '../utils/group-reference'
  import { notifyChatSync } from '../utils/chat-sync'
  import { formatDate } from '@/utils/format'
  import {
    syncTgBotGroups,
    getTgBotGroupList,
    verifyTgBotGroup
  } from '../api/tg-bot'

  defineOptions({ name: 'BotGroups' })
  const props = defineProps({
    id: { type: Number, required: true },
    active: Boolean
  })
  const emit = defineEmits(['count'])
  const ROLES = {
    creator: '群主',
    administrator: '管理员',
    member: '成员',
    restricted: '受限成员'
  }
  const groups = ref([])
  const admin = (group) => ['administrator', 'creator'].includes(group.role)
  const CHAT_TYPES = { channel: '频道', group: '群聊', supergroup: '群聊' }
  const VISIBILITY = { public: '公开', private: '私密' }
  const VISIBILITY_HINT = '根据 Telegram 返回的公开用户名或群组位置判断。'
  const numberFormat = new Intl.NumberFormat('zh-CN')
  function memberCount(group) {
    const channel = group.type === 'channel'
    if (group.memberCount == null)
      return channel ? '订阅人数待确认' : '成员数待确认'
    return (
      (group.countCurrent ? '' : '上次 ') +
      numberFormat.format(group.memberCount) +
      (channel ? ' 人订阅' : ' 名成员')
    )
  }
  const channels = computed(
    () => groups.value.filter((group) => group.type === 'channel').length
  )
  const discovery = ref('')
  const DISCOVERY_NOTICES = {
    webhook:
      '此 Bot 已配置 Webhook，入群和频道邀请由原服务接收。可在下方补充核验，已保存的权限仍会更新。',
    filtered:
      '此 Bot 未订阅成员身份变更，部分新邀请可能缺失。可在下方补充核验。',
    conflict: '其他服务正在接收更新。已停止查找新邀请，请在下方补充核验。',
    unavailable: '暂时无法查找新邀请，已保留上次核验结果。可稍后再同步。',
    backlog:
      '待处理更新超过 100 条，本次只检查前 100 条。缺少的群聊或频道可在下方核验。点击群名查看权限。'
  }
  const guidance = computed(
    () =>
      DISCOVERY_NOTICES[discovery.value] ||
      '进入此页时检查新邀请并更新权限。Telegram 不提供完整历史列表，缺少的群聊或频道可在下方核验。点击群名查看权限。'
  )
  const loaded = ref(false)
  const failed = ref(false)
  const busy = ref('')
  const query = ref('')
  const feedback = ref('')
  let closed = false
  onBeforeUnmount(() => {
    closed = true
  })
  function updateGroups(list) {
    if (closed) return
    groups.value = list || []
    loaded.value = true
    failed.value = false
    emit('count', groups.value.length)
  }
  async function load() {
    failed.value = false
    busy.value = 'loading'
    try {
      const res = await getTgBotGroupList({ id: props.id })
      if (res.code === 0) updateGroups(res.data)
      else failed.value = true
    } catch {
      failed.value = true
    } finally {
      busy.value = ''
      if (props.active && !closed) discover()
    }
  }
  async function verify(chatId) {
    if (busy.value) return
    const chat = chatId || groupReference(query.value)
    if (!chat) {
      feedback.value =
        '请输入负数 ID、@用户名或 Telegram 消息链接。邀请链接无法用于核验。'
      return
    }
    busy.value = chatId || 'lookup'
    feedback.value = ''
    try {
      const res = await verifyTgBotGroup({ id: props.id, chat })
      if (res.code !== 0) return
      notifyChatSync(props.id)
      updateGroups(res.data.groups)
      if (!chatId) query.value = ''
      feedback.value = res.data.verified
        ? '已确认 Bot 成员身份并更新权限。'
        : '已确认 Bot 不在此群聊或频道中。'
    } catch {
      feedback.value = '暂时无法核验，已保留上次的结果。'
    } finally {
      busy.value = ''
    }
  }
  async function discover() {
    if (busy.value) return
    busy.value = 'discover'
    feedback.value = ''
    try {
      const res = await syncTgBotGroups({ id: props.id })
      if (res.code !== 0) {
        discovery.value = 'unavailable'
        return
      }
      const { groups, verified, left, unconfirmed } = res.data
      notifyChatSync(props.id)
      updateGroups(groups)
      discovery.value = res.data.discovery
      const results = []
      if (left) results.push('已移除 ' + left + ' 条离开记录')
      if (unconfirmed) results.push(unconfirmed + ' 项暂时无法确认')
      if (!verified && !left && !unconfirmed && discovery.value === 'ready')
        results.push('待处理更新中未找到群聊或频道')
      feedback.value = results.join('，')
    } catch {
      discovery.value = 'unavailable'
    } finally {
      busy.value = ''
    }
  }
  watch(
    () => props.active,
    (active) => {
      if (active && !busy.value) discover()
    }
  )
  load()
</script>

<style scoped>
  .groups {
    font-size: 14px;
    color: var(--el-text-color-primary);
  }
  header,
  .group-title,
  .group-time,
  .group-lookup,
  .group-meta {
    display: flex;
    align-items: center;
    gap: 8px;
  }
  header,
  .group-title,
  .group-time {
    justify-content: space-between;
  }
  h3 {
    font-weight: 600;
    font-size: 15px;
  }
  .hint,
  .feedback,
  .group-time,
  .group-meta,
  .empty {
    color: var(--el-text-color-regular);
    font-size: 13px;
    line-height: 1.65;
  }
  .hint {
    margin: 8px 0 12px;
  }
  .group-lookup {
    margin-bottom: 12px;
  }
  .feedback {
    background: var(--el-fill-color-light);
    padding: 9px 12px;
    margin-bottom: 12px;
    border-radius: 7px;
  }
  .empty {
    display: flex;
    flex-direction: column;
    align-items: center;
    padding: 24px 0;
    gap: 5px;
    text-align: center;
  }
  .empty .el-icon {
    color: var(--el-text-color-secondary);
    margin-bottom: 8px;
  }
  .empty strong {
    font-size: 15px;
    font-weight: 500;
    color: var(--el-text-color-primary);
  }
  .group-list {
    padding: 0;
    margin: 0;
    list-style: none;
    border: 1px solid var(--el-border-color-lighter);
    border-radius: var(--mg-radius);
  }
  li { padding: 12px }
  li + li {
    border-top: 1px solid var(--el-border-color-lighter);
  }
  .group-title strong {
    font-size: 14px;
    overflow: hidden;
    white-space: nowrap;
    text-overflow: ellipsis;
    font-weight: 600;
  }
  .group-title .el-tag {
    flex: none;
  }
  .group-full-name { margin-top: 10px; overflow-wrap: anywhere; font-size: 13px; font-weight: 600 }
  .group-caret { flex: none; color: var(--el-text-color-secondary) }
  details[open] .group-caret { transform: rotate(180deg) }
  .chat-profile::-webkit-details-marker { display: none }
  .chat-profile {
    display: flex;
    cursor: pointer;
    align-items: center;
    gap: 8px;
  }
  .chat-info {
    flex: 1;
    min-width: 0;
  }
  .chat-facts {
    display: flex;
    flex-wrap: wrap;
    gap: 4px 12px;
    margin-top: 3px;
    font-size: 12px;
    color: var(--el-text-color-regular);
    line-height: 1.5;
  }
  .chat-facts span {
    display: inline-flex;
    align-items: center;
    gap: 4px;
  }
  .group-meta {
    flex-wrap: wrap;
    gap: 2px 12px;
    margin: 6px 0;
    font-size: 12px;
    overflow-wrap: anywhere;
  }
  .group-meta a {
    color: var(--el-color-primary);
  }
  .group-time {
    font-size: 12px;
    color: var(--el-text-color-secondary);
    flex-wrap: wrap;
    gap: 6px;
  }
</style>
