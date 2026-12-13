<template>
  <el-button type="primary" icon="download" @click="exportTemplateFunc"
    >下载模板</el-button
  >
</template>

<script setup>
  import { ElMessage } from 'element-plus'
  import { exportTemplate } from '@/api/exportTemplate'

  const props = defineProps({
    templateId: {
      type: String,
      required: true
    }
  })


  const exportTemplateFunc = async () => {
    if (props.templateId === '') {
      ElMessage.error('组件未设置模板ID')
      return
    }
    const res = await exportTemplate({
      templateID: props.templateId
    })

    await downloadResponse(res, 'template.xlsx')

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
