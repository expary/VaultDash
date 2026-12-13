<template>
  <el-avatar
    class="chat-avatar"
    :title="hint"
    :size="size"
    :src="group?.avatar ? 'data:image/jpeg;base64,' + group.avatar : ''"
    :alt="(group?.title || '群聊') + ' 的头像'"
  >
    <el-icon :size="Math.round(size / 2)">
      <component :is="group?.type === 'channel' ? Bell : ChatDotRound" />
    </el-icon>
  </el-avatar>
</template>

<script setup>
  import { computed } from 'vue'
  import { Bell, ChatDotRound } from '@element-plus/icons-vue'

  defineOptions({ name: 'TgGroupAvatar' })
  const props = defineProps({ group: Object, size: { type: Number, default: 46 } })
  const hint = computed(() => {
    const group = props.group
    if (group?.avatarStatus === 'none') return '暂未设置头像'
    if (!group || group.avatarStatus === 'unknown') {
      return group?.avatar
        ? '头像更新失败，显示上次的头像'
        : '暂时无法获取头像，可重新核验'
    }
    return group.title
  })
</script>

<style scoped>
  .chat-avatar {
    flex: none;
    color: #229ed9;
    background: #229ed91a;
  }
</style>
