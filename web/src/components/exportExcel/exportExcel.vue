<template>
  <el-button type="primary" icon="download" @click="exportExcelFunc"
    >导出</el-button
  >
</template>

<script setup>

import { exportExcel } from '@/api/exportTemplate'

  const props = defineProps({
    filterDeleted: {
      type: Boolean,
      default: true
    },
    templateId: {
      type: String,
      required: true
    },
    condition: {
      type: Object,
      default: () => ({})
    },
    limit: {
      type: Number,
      default: 0
    },
    offset: {
      type: Number,
      default: 0
    },
    order: {
      type: String,
      default: ''
    }
  })

  import { ElMessage } from 'element-plus'

  const exportExcelFunc = async () => {
    if (props.templateId === '') {
      ElMessage.error('组件未设置模板ID')
      return
    }
    const paramsCopy = JSON.parse(JSON.stringify(props.condition))

    if (props.filterDeleted) {
      paramsCopy.filterDeleted = 'true'
    }

    if (props.limit) {
      paramsCopy.limit = props.limit
    }
    if (props.offset) {
      paramsCopy.offset = props.offset
    }
    if (props.order) {
      paramsCopy.order = props.order
    }
    const params = Object.entries(paramsCopy)
      .map(
        ([key, value]) =>
          `${encodeURIComponent(key)}=${encodeURIComponent(value)}`
      )
      .join('&')

    const res = await exportExcel({
      templateID: props.templateId,
      params
    })

    await downloadResponse(res, 'export.xlsx')

  }

  const downloadResponse = async (res, fallbackName) => {
    const blob = res instanceof Blob ? res : res?.data
    if (!blob) {
      ElMessage.error('下载失败')
      return
    }
    const contentType = String(res?.headers?.['content-type'] || blob.type || '').toLowerCase()
    if (contentType.includes('application/json')) {
      const text = await blob.text()
      try {
        const data = JSON.parse(text)
        ElMessage.error(data.msg || '下载失败')
      } catch {
        ElMessage.error('下载失败')
      }
      return
    }

    const disposition = String(res?.headers?.['content-disposition'] || '')
    const match = disposition.match(/filename="?([^"]+)"?/i)
    const filename = match ? decodeURIComponent(match[1]) : fallbackName
    const url = window.URL.createObjectURL(blob)
    const link = document.createElement('a')
    link.href = url
    link.download = filename
    document.body.appendChild(link)
    link.click()
    document.body.removeChild(link)
    window.URL.revokeObjectURL(url)
    ElMessage.success('下载成功')
  }
</script>
