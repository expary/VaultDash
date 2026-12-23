<template>
  <el-dialog class="mg-dialog" v-model="visible" :title="title" append-to-body align-center destroy-on-close>
    <div class="mg-detail">
      <h3 class="mg-summary-title"><slot name="name">{{ name }}</slot></h3>
      <RecordFields class="mt-3" :fields="fields">
        <template v-for="(_, key) in $slots" :key="key" #[key]="field"><slot :name="key" v-bind="field" /></template>
      </RecordFields>
      <slot />
    </div>
  </el-dialog>
</template>

<script setup>
  import { computed, ref, shallowRef, toValue } from 'vue'
  import RecordFields from './record-fields.vue'
  defineOptions({ name: 'RecordDetail' })
  const visible = ref(false), title = ref(''), name = ref(''), source = shallowRef([])
  const fields = computed(() => toValue(source.value).filter(Boolean))
  function open(heading, fullName, entries) {
    title.value = heading
    name.value = fullName
    source.value = entries
    visible.value = true
  }
  defineExpose({ open })
</script>
