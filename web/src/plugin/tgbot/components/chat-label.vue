<template>
  <span class="chat-label" :class="{ wrap }" :title="title">
    <GroupAvatar :group="group" :size="size" aria-hidden="true" />
    <span class="chat-text">{{ label || group?.title || group?.chatId || '待核验' }}</span>
  </span>
</template>

<script setup>
  import { computed } from 'vue'
  import GroupAvatar from './group-avatar.vue'

  defineOptions({ name: 'TgChatLabel' })
  const props = defineProps({ group: Object, label: String, size: { type: Number, default: 22 }, wrap: Boolean })
  const title = computed(() => [...new Set([props.label, props.group?.title].filter(Boolean))].join(' · '))
</script>

<style scoped>
  .chat-label { display: inline-flex; align-items: center; vertical-align: middle; min-width: 0; max-width: 100%; gap: 6px }
  .chat-text { min-width: 0; white-space: nowrap; overflow: hidden; text-overflow: ellipsis }
  .wrap .chat-text { white-space: normal; overflow-wrap: anywhere }
</style>
