<template>
  <span class="tg-kind" :data-kind="kind" :title="kindNames(kinds)">{{ label }}</span>
</template>
<script setup>
  import { computed } from 'vue'
  import { FILE_KINDS, kindNames } from '../utils/file-library'
  defineOptions({ name: 'TgFileKind' })
  const props = defineProps({ kinds: Array })
  const kind = computed(() => props.kinds?.length > 1 ? 'mixed' : props.kinds?.[0])
  const label = computed(() => ({ mixed: '混合', video_note: '短视频' })[kind.value] || FILE_KINDS[kind.value] || '未知')
</script>
<style scoped>
  .tg-kind {
    --tone: var(--mg-muted);
    display: inline-block;
    min-width: 48px;
    text-align: center;
    color: var(--tone);
    background: color-mix(in srgb, var(--tone) 12%, transparent);
    border-radius: 5px;
    line-height: 22px;
    font-size: 12px;
    padding-inline: 5px;
    box-sizing: border-box;
  }
  .tg-kind[data-kind='document'] { --tone: #2563ce }
  .tg-kind:is([data-kind='video'], [data-kind='video_note']) { --tone: #7941c0 }
  .tg-kind[data-kind='photo'] { --tone: #047968 }
  .tg-kind:is([data-kind='audio'], [data-kind='voice']) { --tone: #af3c72 }
  .tg-kind[data-kind='animation'] { --tone: #036f95 }
  .tg-kind[data-kind='mixed'] { --tone: var(--mg-warning) }
  .dark .tg-kind[data-kind='document'] { --tone: #86b5ff }
  .dark .tg-kind:is([data-kind='video'], [data-kind='video_note']) { --tone: #c5a3ff }
  .dark .tg-kind[data-kind='photo'] { --tone: #65d7c1 }
  .dark .tg-kind:is([data-kind='audio'], [data-kind='voice']) { --tone: #f99ac3 }
  .dark .tg-kind[data-kind='animation'] { --tone: #75dbfc }
</style>
