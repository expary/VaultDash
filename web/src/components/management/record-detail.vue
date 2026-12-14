<template>
  <el-dialog class="mg-dialog" v-model="visible" :title="title" append-to-body align-center destroy-on-close>
    <div class="mg-detail">
      <h3 class="mg-summary-title">{{ name }}</h3>
      <RecordFields class="mt-3" :fields="fields" />
      <slot />
    </div>
  </el-dialog>
</template>

<script setup>
  import { ref } from 'vue'
  import RecordFields from './record-fields.vue'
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
