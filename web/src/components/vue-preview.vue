<template>
  <el-alert v-if="error" type="error" :closable="false" :title="error" />
  <iframe
    v-else-if="preview"
    class="w-full h-full border-0"
    title="Vue 页面预览"
    sandbox="allow-scripts"
    referrerpolicy="no-referrer"
    :srcdoc="preview"
  />
  <div v-else class="text-gray-500 text-center py-4">组件加载中...</div>
</template>

<script setup>
  import { onMounted, ref } from 'vue'
  import { compileFile, File, useStore } from '@vue/repl/core'
  import runtime from 'vue/dist/vue.runtime.esm-browser.prod.js?raw'

  const props = defineProps({ source: { type: String, required: true } })
  const preview = ref('')
  const error = ref('')
  const store = useStore({
    files: ref({ 'import-map.json': new File('import-map.json', '{}') }),
    builtinImportMap: ref({ imports: {} })
  })

  // 自带 Vue 运行时，生成的组件只在独立、无同源权限的 iframe 中执行。
  const moduleURL = (source) => 'data:text/javascript;charset=utf-8,' + encodeURIComponent(source)
  onMounted(async () => {
    try {
      const file = new File('App.vue', props.source)
      const errors = await compileFile(store, file)
      if (errors.length || store.errors.length) throw errors[0] || store.errors[0]
      const imports = { vue: moduleURL(runtime), app: moduleURL(file.compiled.js) }
      preview.value = `<!doctype html>
        <meta charset="utf-8">
        <meta http-equiv="Content-Security-Policy" content="default-src 'none'; script-src 'unsafe-inline' data:; style-src 'unsafe-inline' data:; img-src https: data: blob:; font-src data:">
        <script type="importmap">${JSON.stringify({ imports })}\x3C/script>
        <link rel="stylesheet" href="data:text/css;charset=utf-8,${encodeURIComponent(file.compiled.css)}">
        <div id="app"></div>
        <script type="module">
          import { createApp } from 'vue'
          try {
            const { default: App } = await import('app')
            createApp(App).mount('#app')
          } catch (err) {
            document.getElementById('app').textContent = '组件加载失败，' + err.message
          }
        \x3C/script>`
    } catch (err) {
      error.value = '组件编译失败，' + (err.message || err)
    }
  })
</script>
