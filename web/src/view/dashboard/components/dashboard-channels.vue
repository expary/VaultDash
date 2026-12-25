<template>
  <section class="box channels" aria-label="频道表现">
    <div class="section-heading">
      <h3>频道表现 <span>{{ channels.length }}</span></h3>
      <small>每个频道最近 100 条已知主帖 · 相册按一帖统计</small>
    </div>
    <div v-if="!channels.length" class="empty">
      暂无已核验的频道。请在 Bot 管理中选择机器人，核验它已加入的频道。
    </div>
    <template v-else>
      <div class="line labels" aria-hidden="true">
        <span>频道</span><span>订阅人数</span><span>主帖数</span><span>浏览量</span><span>转发</span><span>评论</span><span>反应</span><span>操作</span>
      </div>
      <article v-for="row in rows" :key="row.chatId">
        <div class="line channel">
          <button type="button" class="channel-name" :aria-expanded="open === row.chatId" @click="toggle(row)">
            <GroupAvatar :group="row" :size="34" />
            <span class="identity">
              <b class="mg-clip" :title="row.title">{{ row.title || row.chatId }}</b>
              <small class="mg-clip">{{ row.username ? '@' + row.username : row.chatId }}</small>
            </span>
          </button>
          <div class="count" :title="'订阅人数同步时间 ' + dateTime(row.countAt)">
            <small class="mobile">订阅人数</small>
            {{ number(row.memberCount) }}
            <small v-if="row.memberCount != null && !row.countCurrent" class="stale">上次</small>
          </div>
          <div class="count"><small class="mobile">主帖数</small>{{ number(row.posts.length) }}</div>
          <div v-for="field in fields" :key="field.key" class="count" :title="field.label + '已统计 ' + row[field.key].count + ' / ' + row.posts.length + ' 帖'">
            <small class="mobile">{{ field.label }}</small>
            {{ number(row[field.key].value) }}
            <small v-if="row[field.key].count && row[field.key].count < row.posts.length" class="coverage">{{ row[field.key].count }}/{{ row.posts.length }} 帖</small>
          </div>
          <div class="actions">
            <el-button :aria-label="'同步 ' + row.title" title="同步此频道" link type="primary" :icon="Refresh" :loading="syncing === row.chatId" :disabled="busy" @click="emit('sync', row.chatId)" />
            <el-button link type="primary" :aria-expanded="open === row.chatId" @click="toggle(row)">{{ open === row.chatId ? '收起' : '详情' }}</el-button>
          </div>
        </div>
        <p v-if="issues[row.chatId]" class="issue" role="status">{{ issues[row.chatId] }}</p>
        <div v-if="open === row.chatId" class="details">
          <div class="timing">
            <span>人数同步于 {{ dateTime(row.countAt) }}</span>
            <span>已获取 {{ row.views.count }} / {{ row.posts.length }} 帖的浏览量</span>
          </div>
          <p v-if="!row.posts.length" class="empty">尚无已知主帖。通过发布管理发帖，或开启接收器接收频道新帖后可查看。</p>
          <template v-else>
            <div class="post-line labels" aria-hidden="true">
              <span>主帖 / 发布时间</span><span v-for="field in fields" :key="field.key">{{ field.label }}</span><span>同步时间</span>
            </div>
            <div v-for="post in row.posts.slice(0, limit)" :key="post.postId" class="post-line post">
              <div class="post-title">
                <a v-if="postURL(row, post)" class="mg-clip" :href="postURL(row, post)" rel="noopener noreferrer" target="_blank" :title="post.title || '打开频道主帖'">
                  <el-icon><TopRight /></el-icon> {{ post.title || '频道主帖 #' + post.postId }}
                </a>
                <b v-else class="mg-clip">{{ post.title || '频道主帖 #' + post.postId }}</b>
                <small>{{ dateTime(post.postedAt) }}</small>
              </div>
              <div v-for="field in fields" :key="field.key" class="count">
                <small class="mobile">{{ field.label }}</small>{{ number(post[field.key]) }}
              </div>
              <small class="synced">{{ post.syncedAt ? dateTime(post.syncedAt) : '未同步' }}</small>
            </div>
            <el-button v-if="limit < row.posts.length" type="primary" link @click="limit += 10">再看 10 条</el-button>
          </template>
        </div>
      </article>
      <p class="footnote">订阅人数按频道相加。浏览量来自 Telegram，未返回的指标显示为 —。</p>
    </template>
  </section>
</template>

<script setup>
  import { computed, ref } from 'vue'
  import { Refresh, TopRight } from '@element-plus/icons-vue'
  import GroupAvatar from '@/plugin/tgbot/components/group-avatar.vue'
  import { groupPostLink } from '@/plugin/tgbot/utils/group-reference'
  import { dateTime, measure, number } from '../metrics'

  defineOptions({ name: 'DashboardChannels' })
  const props = defineProps({ channels: { type: Array, required: true }, busy: Boolean, syncing: String, issues: { type: Object, required: true } })
  const emit = defineEmits(['sync'])
  const open = ref('')
  const limit = ref(10)
  const fields = [
    { key: 'views', label: '浏览量' }, { key: 'forwards', label: '转发' },
    { key: 'comments', label: '评论' }, { key: 'reactions', label: '反应' }
  ]
  const rows = computed(() => props.channels.map((ch) => {
    const row = { ...ch }
    for (const { key } of fields) row[key] = measure(ch.posts, key)
    return row
  }))
  function toggle(row) {
    open.value = open.value === row.chatId ? '' : row.chatId
    limit.value = 10
  }
  function postURL(row, post) {
    const link = groupPostLink(row.chatId, post.postId)
    if (link && /^[A-Za-z][A-Za-z0-9_]{0,31}$/.test(row.username || '')) return 'https://t.me/' + row.username + '/' + post.postId
    return link
  }
</script>

<style scoped>
  .section-heading, .timing { display: flex; align-items: center; justify-content: space-between; flex-wrap: wrap; gap: 6px 12px; margin-bottom: 12px }
  h3, p { margin: 0 }
  h3 { font-size: 15px; font-weight: 600; color: var(--mg-title) }
  h3 span { margin-left: 4px; color: var(--mg-muted); font-size: 13px; font-weight: 400 }
  small, .labels, .footnote, .timing, .issue { font-size: 12px; color: var(--mg-muted) }
  .line, .post-line { display: grid; grid-template-columns: minmax(154px, 2.5fr) 1.2fr .9fr 1.25fr repeat(3, .9fr) 76px; align-items: center; gap: 8px; text-align: right; padding: 10px 6px }
  .post-line { grid-template-columns: minmax(134px, 3fr) repeat(4, 1fr) 96px }
  .labels { background: var(--mg-subtle); padding-block: 7px; border-radius: 6px }
  .line > :first-child, .post-line > :first-child { text-align: left }
  article + article, .post + .post { border-top: 1px solid var(--mg-line) }
  .channel-name { display: flex; align-items: center; gap: 9px; color: var(--mg-title); cursor: pointer; background: none; border: none; font: inherit; padding: 0 }
  .channel-name:hover, a { color: var(--mg-accent) }
  a { text-decoration: none }
  a:hover { text-decoration: underline }
  b, .count { font-weight: 500 }
  .count { color: var(--mg-title); overflow-wrap: anywhere }
  .identity, .post-title, .channel-name { min-width: 0 }
  .actions { display: flex; align-items: center; justify-content: flex-end; gap: 6px }
  .actions .el-button { margin: 0; min-height: 30px; min-width: 24px; font-size: 13px }
  .mobile { display: none }
  .coverage, .stale { display: block; font-size: 11px; font-weight: 400 }
  .stale, .issue { color: var(--mg-warning) }
  .issue { margin: -2px 6px 10px }
  .footnote { margin: 6px 0 0 }
  .details { padding: 12px; border-radius: 6px; background: var(--mg-subtle); margin-bottom: 10px }
  .details .labels { border-bottom: 1px solid var(--mg-line); border-radius: 0 }
  .timing { margin-bottom: 4px }
  .empty { padding: 22px 8px; text-align: center; color: var(--mg-muted) }
  @container mg-page (max-width: 670px) {
    .labels { display: none }
    .mobile { display: block; font-size: 11px; font-weight: 400 }
    .channel, .post { grid-template-columns: repeat(6, minmax(0, 1fr)); padding: 12px 0; gap: 8px 4px }
    .channel-name, .post-title { grid-column: 1 / -3 }
    .actions, .synced { grid-row: 1; grid-column: -3 / -1 }
    .count { text-align: center }
    .post { grid-template-columns: repeat(4, minmax(0, 1fr)) }
    .issue { margin-left: 0 }
    .actions .el-button { min-width: 32px; min-height: 34px }
  }
  @container mg-page (max-width: 410px) {
    .channel { grid-template-columns: repeat(3, minmax(0, 1fr)) }
    .channel-name { grid-column: 1 / 3 }
    .actions { grid-column: 3 }
    .actions .el-button { min-width: 27px }
  }
</style>
