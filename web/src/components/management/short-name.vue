<template>
  <button type="button" class="mg-name" :aria-label="name" :title="name">
    <slot />
    <span class="mg-clip">{{ shortName }}</span>
  </button>
</template>

<script>
  const segmenter = typeof Intl.Segmenter === 'function' ? new Intl.Segmenter('zh', { granularity: 'grapheme' }) : null
</script>
<script setup>
  import { computed } from 'vue'
  defineOptions({ name: 'ShortName' })
  const props = defineProps({ name: { type: String, required: true } })
  const shortName = computed(() => {
    const text = props.name.trim()
    const characters = segmenter ? segmenter.segment(text) : text
    let prefix = '', count = 0
    for (const part of characters) {
      if (count++ === 10) return prefix.trimEnd() + '…'
      prefix += part.segment ?? part
    }
    return prefix
  })
</script>
