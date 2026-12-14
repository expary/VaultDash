<template>
  <el-select v-model="value" filterable fit-input-width class="chat-select">
    <template v-if="selected" #prefix>
      <GroupAvatar :group="selected.group" :size="20" aria-hidden="true" />
    </template>
    <el-option v-for="item in options" :key="item.value" :value="item.value" :label="item.label" class="chat-option">
      <span class="chat-choice" :title="item.label">
        <GroupAvatar :group="item.group" :size="26" aria-hidden="true" />
        <span class="chat-choice-title">{{ item.title }}</span>
        <span v-if="item.info" class="chat-choice-info">{{ item.info }}</span>
      </span>
    </el-option>
  </el-select>
</template>

<script setup>
  import { computed } from 'vue'
  import GroupAvatar from './group-avatar.vue'

  defineOptions({ name: 'TgChatSelect' })
  const props = defineProps({ items: { type: Array, required: true }, kind: { type: String, default: 'chat' } })
  const value = defineModel({ type: [String, Number] })
  const options = computed(() => props.items.map(row => {
    const group = row.group || row
    const warehouse = props.kind === 'warehouse'
    const title = warehouse ? row.name : group.title || row.title || row.chatId
    const type = group.type === 'channel' ? '频道' : '群组'
    const info = warehouse
      ? [row.botLabel && '#' + row.ID, group.title !== title && group.title, row.botLabel].filter(Boolean).join(' · ')
      : type + ' · ' + row.chatId
    const label = warehouse ? [title, info].filter(Boolean).join(' · ') : type + ' · ' + title + ' (' + row.chatId + ')'
    return { group, value: props.kind === 'chat' ? row.chatId : row.ID, title, info, label }
  }))
  const selected = computed(() => options.value.find(item => item.value === value.value))
</script>

<style scoped>
  .chat-select :deep(.el-select__prefix) { display: flex; align-items: center }
  .chat-option.el-select-dropdown__item { height: 38px; padding-inline: 12px }
  .chat-choice { display: grid; height: 100%; align-items: center; grid-template-columns: auto minmax(0, 1fr) auto; column-gap: 9px; line-height: 18px }
  .chat-choice-title, .chat-choice-info { min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap }
  .chat-choice-info { font-size: 12px; font-weight: 400; color: var(--el-text-color-secondary); font-variant-numeric: tabular-nums; max-width: 210px }
  .chat-option { container-type: inline-size }
  @container (max-width: 355px) {
    .chat-choice { grid-template-columns: auto minmax(0, 1fr); grid-template-rows: 1fr auto; line-height: 16px; padding-block: 3px; box-sizing: border-box }
    .chat-choice .chat-avatar { grid-row: 1 / 3 }
    .chat-choice-info { grid-column: 2; max-width: 100% }
  }
</style>
