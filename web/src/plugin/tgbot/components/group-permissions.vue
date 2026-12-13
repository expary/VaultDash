<template>
  <div class="rights">
    <button
      type="button"
      class="rights-toggle"
      :aria-expanded="expanded"
      @click="expanded = !expanded"
    >
      <span class="title" :class="{ admin }">
        <el-icon aria-hidden="true"
          ><component :is="admin ? Medal : User"
        /></el-icon>
        {{ admin ? '管理权限' : '无管理权限' }}
      </span>
      <span class="summary">
        <span v-if="!admin">{{
          channel
            ? '频道成员'
            : group.role === 'restricted'
            ? '个人权限'
            : '群默认权限'
        }}</span>
        <span v-else-if="reported.length"
          >已授权 {{ allowed.length }} / {{ reported.length }} 项</span
        >
        <span v-else>详情待确认</span>
        <el-icon aria-hidden="true"
          ><component :is="expanded ? ArrowUp : ArrowDown"
        /></el-icon>
      </span>
    </button>
    <div v-if="expanded" class="rights-body">
      <p v-if="!admin && channel" class="explanation">
        Bot 是频道成员，未获频道管理权限。
      </p>
      <p v-if="!channel && group.role === 'member'" class="explanation">
        普通成员按群默认权限展示，Telegram 未提供单独授权清单。
      </p>
      <p v-if="admin && group.anonymous != null" class="explanation">
        匿名管理{{ group.anonymous ? '已开启' : '已关闭' }}
      </p>
      <p v-if="!reported.length && (admin || !channel)" class="explanation">
        暂无具体权限信息，可重新核验。
      </p>
      <div
        v-for="section in sections"
        :key="section.title"
        class="permission-row"
      >
        <div class="section-title" :class="{ granted: section.allowed }">
          <el-icon aria-hidden="true"
            ><component
              :is="section.allowed ? CircleCheckFilled : CircleCloseFilled"
          /></el-icon>
          {{ section.title }}
        </div>
        <div class="chips">
          <el-tag
            v-for="key in section.items"
            :key="key"
            :type="section.allowed ? 'success' : 'info'"
            size="small"
            disable-transitions
          >
            {{ permissionLabel(key) }}
          </el-tag>
        </div>
      </div>
    </div>
  </div>
</template>

<script setup>
  import { computed, ref } from 'vue'
  import {
    ArrowDown,
    ArrowUp,
    CircleCheckFilled,
    CircleCloseFilled,
    Medal,
    User
  } from '@element-plus/icons-vue'

  defineOptions({ name: 'GroupPermissions' })
  const props = defineProps({ group: { type: Object, required: true } })
  const admin = computed(() =>
    ['creator', 'administrator'].includes(props.group.role)
  )
  const channel = computed(() => props.group.type === 'channel')
  const expanded = ref(false)
  const CHANNEL_LABELS = {
    can_manage_chat: '管理频道',
    can_change_info: '修改频道资料',
    can_delete_messages: '删除帖子',
    can_manage_video_chats: '管理直播',
    can_restrict_members: '限制或封禁订阅者',
    can_invite_users: '邀请订阅者'
  }
  function permissionLabel(key) {
    if (channel.value && CHANNEL_LABELS[key]) return CHANNEL_LABELS[key]
    if (key === 'can_manage_topics' && !admin.value) return '创建话题'
    return PERMISSION_LABELS[key]
  }
  const PERMISSION_LABELS = {
    can_post_messages: '发布帖子',
    can_edit_messages: '编辑和置顶帖子',
    can_manage_direct_messages: '管理频道私信',
    can_manage_chat: '管理群聊',
    can_delete_messages: '删除消息',
    can_restrict_members: '限制或封禁成员',
    can_promote_members: '添加管理员',
    can_invite_users: '邀请成员',
    can_pin_messages: '置顶消息',
    can_change_info: '修改群资料',
    can_manage_video_chats: '管理视频聊天',
    can_manage_topics: '管理话题',
    can_manage_tags: '管理成员标签',
    can_send_welcome_messages: '发送欢迎消息',
    can_post_stories: '发布故事',
    can_edit_stories: '编辑故事',
    can_delete_stories: '删除故事',
    can_send_messages: '发送文字',
    can_send_photos: '发送图片',
    can_send_videos: '发送视频',
    can_send_audios: '发送音频',
    can_send_documents: '发送文件',
    can_send_video_notes: '发送视频留言',
    can_send_voice_notes: '发送语音',
    can_send_polls: '发送投票与清单',
    can_send_other_messages: '发送贴纸等内容',
    can_add_web_page_previews: '添加链接预览',
    can_react_to_messages: '添加消息回应',
    can_edit_tag: '编辑个人标签'
  }
  const reported = computed(() =>
    Object.keys(PERMISSION_LABELS).filter(
      (key) => typeof props.group.permissions?.[key] === 'boolean'
    )
  )
  const allowed = computed(() =>
    reported.value.filter((key) => props.group.permissions[key])
  )
  const sections = computed(() =>
    [
      {
        title: admin.value ? '已授权' : '允许',
        allowed: true,
        items: allowed.value
      },
      {
        title: admin.value ? '未授权' : '不允许',
        allowed: false,
        items: reported.value.filter((key) => !props.group.permissions[key])
      }
    ].filter((section) => section.items.length)
  )
</script>

<style scoped>
  .rights {
    margin-bottom: 12px;
    border-block: 1px solid var(--el-border-color-lighter);
  }
  .rights-toggle,
  .title,
  .summary,
  .section-title,
  .chips {
    display: flex;
    align-items: center;
    gap: 6px;
  }
  .rights-toggle {
    background: none;
    border: none;
    padding: 11px 0;
    width: 100%;
    color: inherit;
    font: inherit;
    cursor: pointer;
    justify-content: space-between;
    flex-wrap: wrap;
  }
  .title {
    color: #64748b;
    font-weight: 500;
    font-size: 13px;
  }
  .title.admin {
    color: #047857;
  }
  .dark .title {
    color: #a8b4c5;
  }
  .dark .title.admin {
    color: #34d399;
  }
  .title .el-icon {
    font-size: 16px;
  }
  .summary,
  .explanation,
  .section-title {
    color: var(--el-text-color-regular);
    font-size: 12px;
    line-height: 1.6;
  }
  .explanation {
    margin: 0;
  }
  .rights-body {
    padding-bottom: 12px;
  }
  .permission-row {
    margin-top: 8px;
    display: grid;
    grid-template-columns: 62px minmax(0, 1fr);
    gap: 8px;
    align-items: start;
  }
  .permission-row:first-child {
    margin-top: 0;
  }
  .section-title {
    gap: 4px;
  }
  .granted {
    color: var(--el-color-success);
  }
  .chips {
    flex-wrap: wrap;
  }
  .chips .el-tag {
    border: 0;
    height: 21px;
    padding-inline: 7px;
  }
  @media (max-width: 440px) {
    .permission-row {
      grid-template-columns: 1fr;
      gap: 5px;
    }
  }
</style>
