<template>
  <el-dialog class="mg-dialog" v-model="visible" :title="title" width="min(480px, 94vw)" append-to-body align-center destroy-on-close>
    <div class="mg-detail">
      <h3>{{ name }}</h3>
      <dl>
        <div v-for="[label, value] in fields" :key="label">
          <dt>{{ label }}</dt>
          <dd>{{ value ?? '—' }}</dd>
        </div>
      </dl>
    </div>
  </el-dialog>
</template>

<script setup>
  import { ref } from 'vue'
  defineOptions({ name: 'RecordDetail' })
  const visible = ref(false), title = ref(''), name = ref(''), fields = ref([])
  function open(heading, fullName, entries) {
    title.value = heading
    name.value = fullName
    fields.value = entries.filter(Boolean)
    visible.value = true
  }
  defineExpose({ open })
</script>

<style scoped>
  .mg-detail { overflow: auto; max-height: 70vh; overflow-wrap: anywhere; font-size: 13px; line-height: 1.6; font-variant-numeric: tabular-nums }
  .mg-detail h3 { margin: 0 0 12px; color: var(--el-text-color-primary); font-size: 15px; font-weight: 600 }
  .mg-detail dl, .mg-detail dd { margin: 0 }
  .mg-detail dl > div { display: grid; grid-template-columns: 7em minmax(0, 1fr); gap: 12px; padding: 8px 0; border-top: 1px solid var(--el-border-color-lighter) }
  .mg-detail dt { color: var(--el-text-color-regular) }
  .mg-detail dd { color: var(--el-text-color-primary); white-space: pre-line; user-select: text }
</style>
