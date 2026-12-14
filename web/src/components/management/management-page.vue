<template>
  <section class="mg-page" :aria-label="title">
    <h1 class="mg-sr-only">{{ title }}</h1>
    <slot />
  </section>
</template>

<script setup>
  defineOptions({ name: 'ManagementPage' })
  defineProps({ title: { type: String, required: true } })
</script>

<style>
  /* 列表页的外边距、分隔线和主题只在此处定义。吸收侧栏变化后的实际内容宽度。 */
  .mg-page {
    --mg-gap: 8px;
    --mg-inset: 12px;
    --mg-row: 46px;
    box-sizing: border-box;
    min-width: 0;
    padding: var(--mg-inset);
    color: var(--mg-text);
    font-size: 13px;
    line-height: 1.5;
    container: mg-page / inline-size;
  }
  .mg-page .mg-sr-only {
    position: absolute;
    width: 1px;
    height: 1px;
    overflow: hidden;
    clip-path: inset(50%);
    white-space: nowrap;
  }
  .mg-page .mg-note { color: var(--mg-muted); font-size: 12px; line-height: 1.6; margin: 8px 0 0 }
  .mg-page .mg-clip { min-width: 0; max-width: 100%; display: block; white-space: nowrap; overflow: hidden; text-overflow: ellipsis }
  .mg-page .mg-name {
    min-width: 0;
    max-width: 100%;
    display: inline-flex;
    align-items: center;
    gap: var(--mg-gap);
    background: transparent;
    border: 0;
    padding: 0;
    font: inherit;
    color: var(--mg-title);
    font-weight: 500;
    cursor: pointer;
    text-align: left;
    vertical-align: middle;
  }
  .mg-page .mg-name:hover { color: var(--el-color-primary) }
  .mg-page .mg-name:focus-visible { outline: 2px solid var(--el-color-primary); outline-offset: 2px; border-radius: 3px }
  .mg-page .mg-tabs > .el-tabs__content { padding-top: 10px }
  .mg-page .mg-panel, .mg-page .mg-heading {
    --el-fill-color-blank: var(--mg-control);
    --el-border-color: var(--mg-control-line);
    --el-text-color-placeholder: var(--mg-muted);
    --el-text-color-regular: var(--mg-text);
  }
  .mg-page .mg-heading .el-button--primary:not(.is-link) {
    --el-button-bg-color: var(--mg-accent);
    --el-button-border-color: var(--mg-accent);
    --el-button-text-color: white;
  }
  .dark .mg-page .mg-heading .el-button--primary:not(.is-link) { --el-button-text-color: #101a2e }
  .mg-page .el-button--primary.is-link { --el-button-text-color: var(--mg-accent) }
  .mg-page .mg-row .el-dropdown:focus-within { outline: 1px solid var(--mg-accent); outline-offset: 2px; border-radius: 3px }
  .mg-page .mg-tabs > .el-tabs__header .el-tabs__nav-wrap::after { height: 1px; background: var(--mg-line) }
  .mg-page .mg-tabs > .el-tabs__header .el-tabs__item { height: 38px; padding-inline: 14px; color: var(--mg-muted); font-weight: 500 }
  .mg-page .mg-tabs > .el-tabs__header .el-tabs__item:is(.is-active,:hover) { color: var(--el-color-primary) }
  .mg-page .mg-tabs > .el-tabs__header .el-tabs__item:nth-child(2) { padding-left: 0 }
  .mg-page .mg-tabs > .el-tabs__header .el-tabs__item:last-child { padding-right: 0 }
  @container mg-page (max-width: 475px) {
    .mg-page .mg-tabs > .el-tabs__header .el-tabs__item { font-size: 13px; padding-inline: 6px }
  }
  @container mg-page (max-width: 325px) {
    .mg-page .mg-tabs > .el-tabs__header .el-tabs__item { font-size: 12px; padding-inline: 4px }
  }
  @media (max-width: 480px) { .mg-page { --mg-inset: 8px } }
</style>
