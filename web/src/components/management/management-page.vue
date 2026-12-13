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
    --mg-line: #dce4ee;
    --mg-control: #fff;
    --mg-control-line: #cdd7e5;
    --mg-accent: color-mix(in srgb, var(--el-color-primary) 70%, #14233c);
    --mg-panel: #fff;
    --mg-subtle: #f6f8fb;
    --mg-hover: #f1f5f9;
    --mg-title: #172337;
    --mg-text: #374760;
    --mg-muted: #5d6c83;
    --mg-success: #09835b;
    --mg-warning: #a96206;
    --mg-danger: #c52b45;
    box-sizing: border-box;
    min-width: 0;
    padding: var(--mg-inset);
    color: var(--mg-text);
    font-size: 13px;
    line-height: 1.5;
    container: mg-page / inline-size;
  }
  .dark .mg-page {
    --mg-line: #2e3e56;
    --mg-control: #142035;
    --mg-control-line: #3a4b65;
    --mg-accent: color-mix(in srgb, var(--el-color-primary) 78%, #fff);
    --mg-panel: #101a2e;
    --mg-subtle: #172338;
    --mg-hover: #1b2a41;
    --mg-title: #e6edf8;
    --mg-text: #cbd6e6;
    --mg-muted: #9daec5;
    --mg-success: #51d9aa;
    --mg-warning: #f3bb66;
    --mg-danger: #ff8895;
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
  .mg-page .mg-status { display: inline-flex; gap: 6px; align-items: center; vertical-align: middle; color: var(--mg-muted); white-space: nowrap }
  .mg-page .mg-status::before { content: ''; width: 6px; height: 6px; border-radius: 50%; background: currentColor; flex: none }
  .mg-page .mg-status[data-type='success'] { color: var(--mg-success) }
  .mg-page .mg-status[data-type='warning'] { color: var(--mg-warning) }
  .mg-page .mg-status[data-type='danger'] { color: var(--mg-danger) }
  .mg-page .mg-status[data-type='primary'] { color: var(--el-color-primary) }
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

<!-- 弹窗和抽屉会挂到 body，使用独立的根类，避免改变其他业务弹窗。 -->
<style>
  .el-dialog.mg-dialog, .el-drawer.mg-drawer {
    --el-dialog-padding-primary: 16px;
    --el-drawer-padding-primary: 16px;
    --mg-section: 16px;
    --mg-radius: 8px;
  }
  .dark :is(.mg-dialog, .mg-drawer) .el-button--primary:not(.is-link,.is-disabled,.is-plain) {
    --el-button-bg-color: color-mix(in srgb, var(--el-color-primary) 78%, #fff);
    --el-button-text-color: #101a2e;
  }
  .el-dialog.mg-dialog { border-radius: var(--mg-radius); max-width: calc(100vw - 20px) }
  .mg-dialog .el-dialog__title, .mg-drawer .el-drawer__title { color: var(--el-text-color-primary); font-size: 16px; line-height: 24px; font-weight: 600 }
  .mg-dialog .el-dialog__header { padding-bottom: 12px }
  .mg-drawer .el-drawer__header { border-bottom: 1px solid var(--el-border-color-lighter); padding-inline: var(--mg-section) }
  .mg-drawer .el-drawer__body { padding: var(--mg-section); overflow-wrap: anywhere }
  .mg-drawer .el-drawer__footer { padding: 12px var(--mg-section); border-top: 1px solid var(--el-border-color-lighter) }
  .mg-drawer .el-form-item, .mg-dialog .el-form-item { margin-bottom: var(--mg-section) }
  .mg-drawer .el-form-item__label, .mg-dialog .el-form-item__label { color: var(--el-text-color-primary); font-size: 13px }
  .mg-drawer .el-form-item--label-top > .el-form-item__label, .mg-dialog .el-form-item--label-top > .el-form-item__label { margin-bottom: 6px }
  .mg-drawer .el-divider--horizontal { margin: var(--mg-section) 0 }
  .mg-drawer .el-drawer__footer .el-button + .el-button { margin-left: 8px }
  .mg-dialog .el-dialog__footer { display: flex; flex-wrap: wrap; justify-content: flex-end; gap: 8px; padding-top: 12px }
  .mg-dialog .el-dialog__footer .el-button + .el-button { margin-left: 0 }
  @media (max-width: 480px) {
    .el-dialog.mg-dialog, .el-drawer.mg-drawer { --mg-section: 12px; --el-dialog-padding-primary: 12px }
  }
</style>
