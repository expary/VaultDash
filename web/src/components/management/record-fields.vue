<template>
  <div class="mg-fields">
    <dl>
      <div v-for="[label, value, span] in fields" :key="label" :class="{ wide: span === 'wide' }">
        <dt>{{ label }}</dt>
        <dd><slot :name="label" :value="value">{{ value ?? '—' }}</slot></dd>
      </div>
    </dl>
  </div>
</template>
<script setup>
  defineOptions({ name: 'RecordFields' })
  defineProps({ fields: { type: Array, required: true } })
</script>
<style scoped>
  .mg-fields { container-type: inline-size }
  dl { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); column-gap: 24px; margin: 0 }
  dl > div { padding: 9px 0; border-top: 1px solid var(--mg-line) }
  .wide { grid-column: 1 / -1 }
  dt { color: var(--mg-muted); font-size: 12px; line-height: 18px }
  dd { color: var(--mg-title); margin: 2px 0 0; font-size: 13px; line-height: 20px; white-space: pre-wrap; overflow-wrap: anywhere; user-select: text }
  @container (max-width: 385px) {
    dl { grid-template-columns: minmax(0, 1fr) }
    dl > div { display: grid; grid-template-columns: 6.5em minmax(0, 1fr); gap: 8px; padding-block: 8px }
    dt { line-height: 20px }
    dd { margin: 0 }
  }
</style>
