<template>
  <div class="mg-actions">
    <el-button link type="primary" :aria-label="'查看' + name + '详情'" @click="emit('detail')">详情</el-button>
    <el-dropdown v-if="$slots.default" ref="menu" trigger="click" placement="bottom-end" :disabled="disabled" @command="emit('command', $event)">
      <el-button link type="primary" :disabled="disabled" :aria-label="name + '的操作'" @keydown.esc="menu.handleClose()">
        操作<el-icon><ArrowDown /></el-icon>
      </el-button>
      <template #dropdown><el-dropdown-menu><slot /></el-dropdown-menu></template>
    </el-dropdown>
  </div>
</template>

<script setup>
  import { ref } from 'vue'
  import { ArrowDown } from '@element-plus/icons-vue'
  defineOptions({ name: 'RecordActions' })
  defineProps({ name: { type: String, required: true }, disabled: Boolean })
  const menu = ref()
  const emit = defineEmits(['detail', 'command'])
</script>

<style scoped>
  .mg-actions { display: flex; align-items: center; justify-content: flex-end; gap: 12px; white-space: nowrap }
  .mg-actions .el-button { font-size: 13px; height: 32px; margin: 0; padding: 0 1px }
  .mg-actions .el-icon { margin-left: 3px; font-size: 12px }
</style>
