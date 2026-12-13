<template>
  <el-tabs
    v-model="activeName"
    tab-position="left"
    class="h-[calc(100vh-110px)]"
  >
    <el-tab-pane
      v-for="(item, key) in useCode"
      :key="key"
      :label="key"
      :name="key"
    >
      <div :id="key" class="h-[calc(100vh-110px)] px-5 overflow-y-scroll"></div>
    </el-tab-pane>
  </el-tabs>
</template>

<script setup>
  import { Marked } from 'marked'
  import { markedHighlight } from 'marked-highlight'
  import hljs from 'highlight.js'
  import { ElMessage } from 'element-plus'
  import { onMounted, ref, watchEffect } from 'vue'
  import { useAppStore } from '@/pinia'

  const appStore = useAppStore()

  const useCode = ref({})

  const createKey = [
    'enter.go',
    'gorm_biz.go',
    'router_biz.go',
    'api',
    'router',
    'initialize',
    'gen.go'
  ]

  onMounted(() => {
    const isDarkMode = appStore.config.darkMode === 'dark'
    if (isDarkMode) {
      import('highlight.js/styles/atom-one-dark.css')
    } else {
      import('highlight.js/styles/atom-one-light.css')
    }
  })

  const props = defineProps({
    previewCode: {
      type: Object,
      default() {
        return {}
      }
    },
    isAdd: {
      type: Boolean,
      default: false
    }
  })

  watchEffect(() => {
    for (const key in props.previewCode) {
      if (
        props.isAdd &&
        createKey.some((createKeyItem) => key.includes(createKeyItem))
      ) {
        continue
      }
      useCode.value[key] = props.previewCode[key]
    }
  })

  const activeName = ref('')
  onMounted(() => {
    const marked = new Marked(
      markedHighlight({
        langPrefix: 'hljs language-',
        highlight(code, lang) {
          const language = hljs.getLanguage(lang) ? lang : 'plaintext'
          if (lang === 'vue') {
            return hljs.highlight(code, { language: 'html' }).value
          }
          return hljs.highlight(code, { language }).value
        }
      })
    )
    for (const key in useCode.value) {
      if (activeName.value === '') {
        activeName.value = key
      }
      const element = document.getElementById(key)
      if (element) {
        element.innerHTML = sanitizeHtml(marked.parse(useCode.value[key]))
      }
    }
  })

  const sanitizeHtml = (html) => {
    const allowedTags = new Set([
      'A', 'B', 'BLOCKQUOTE', 'BR', 'CODE', 'DEL', 'DIV', 'EM', 'H1', 'H2',
      'H3', 'H4', 'H5', 'H6', 'HR', 'I', 'LI', 'OL', 'P', 'PRE', 'SPAN',
      'STRONG', 'TABLE', 'TBODY', 'TD', 'TH', 'THEAD', 'TR', 'UL'
    ])
    const allowedAttrs = {
      A: new Set(['href', 'title', 'target', 'rel']),
      CODE: new Set(['class']),
      DIV: new Set(['class']),
      PRE: new Set(['class']),
      SPAN: new Set(['class'])
    }
    const template = document.createElement('template')
    template.innerHTML = String(html || '')
    const cleanNode = (node) => {
      if (node.nodeType === Node.TEXT_NODE) return node.cloneNode()
      if (node.nodeType !== Node.ELEMENT_NODE) return document.createTextNode('')
      if (!allowedTags.has(node.tagName)) {
        return document.createTextNode(node.textContent || '')
      }
      const clone = document.createElement(node.tagName.toLowerCase())
      const attrs = allowedAttrs[node.tagName] || new Set()
      for (const attr of node.attributes) {
        const name = attr.name.toLowerCase()
        if (!attrs.has(name)) continue
        if (name === 'href' && !/^(https?:|mailto:|#)/i.test(attr.value)) continue
        clone.setAttribute(name, attr.value)
      }
      if (clone.tagName === 'A') {
        clone.setAttribute('rel', 'noopener noreferrer')
      }
      node.childNodes.forEach((child) => clone.appendChild(cleanNode(child)))
      return clone
    }
    const fragment = document.createDocumentFragment()
    template.content.childNodes.forEach((child) => fragment.appendChild(cleanNode(child)))
    const container = document.createElement('div')
    container.appendChild(fragment)
    return container.innerHTML
  }

  const selectText = () => {
    const element = document.getElementById(activeName.value)
    if (document.body.createTextRange) {
      const range = document.body.createTextRange()
      range.moveToElementText(element)
      range.select()
    } else if (window.getSelection) {
      const selection = window.getSelection()
      const range = document.createRange()
      range.selectNodeContents(element)
      selection.removeAllRanges()
      selection.addRange(range)
    } else {
      alert('none')
    }
  }
  const copy = () => {
    selectText()
    document.execCommand('copy')
    ElMessage.success('复制成功')
  }

  defineExpose({ copy, selectText })
</script>
