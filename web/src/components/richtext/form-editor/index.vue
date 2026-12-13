<template>
  <RichView v-if="disabled" :model-value="modelValue" />
  <RichEdit v-else :model-value="modelValue" @update:model-value="update" />
</template>

<script setup>
  import RichEdit from '../rich-edit.vue'
  import RichView from '../rich-view.vue'

  defineOptions({ name: 'FcEditor' })
  defineProps({
    modelValue: { type: String, default: '' },
    disabled: Boolean
  })
  const emit = defineEmits(['update:modelValue', 'change'])
  const update = (html) => {
    emit('update:modelValue', html)
    emit('change', html)
  }
</script>
