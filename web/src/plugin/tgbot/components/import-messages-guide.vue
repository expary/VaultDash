<template>
  <div class="import-guide">
    <p>其他机器人或账号将文件发到当前仓库群后，提交这些消息的编号，即可登记为一个资源合集。</p>
    <div class="endpoint">
      <div class="snippet-heading"><strong>请求地址 · POST</strong><el-button link type="primary" @click="copyFileText(endpoint, '入库地址')">复制入库地址</el-button></div>
      <code>{{ endpoint }}</code>
    </div>
    <div class="snippet">
      <div class="snippet-heading"><strong>请求头</strong><el-button link type="primary" @click="copyFileText(headers, '入库请求头')">复制请求头</el-button></div>
      <pre>{{ headers }}</pre>
    </div>
    <p>仓库编号为 <code>{{ warehouseId }}</code>。把下方 101、102 替换为文件在这个仓库群内的真实 <code>message_id</code>，保存为 import.json。</p>
    <div class="snippet">
      <div class="snippet-heading"><strong>JSON 请求参数</strong><el-button link type="primary" @click="copyFileText(body, '入库参数')">复制入库参数</el-button></div>
      <pre>{{ body }}</pre>
    </div>
    <p>用创建时保存的密钥替换 <code>&lt;接口密钥&gt;</code>。在 import.json 所在目录执行：</p>
    <div class="snippet">
      <div class="snippet-heading"><strong>cURL 调用</strong><el-button link type="primary" @click="copyFileText(command, '入库命令')">复制入库命令</el-button></div>
      <pre>{{ command }}</pre>
    </div>
    <ul>
      <li>调用方的出口 IP 须在密钥白名单内。仓库须为私密群，绑定的 Bot 须有管理员权限，媒体需允许转发。</li>
      <li>消息编号从发送成功的结果中取得，按发送顺序填写。同一相册可给每项加上实际的 <code>mediaGroupId</code>。</li>
      <li>每个新合集使用新的 <code>requestId</code>；重试时保留原编号和原清单。遇到「转发回执未确认」时，先按提示核对仓库。</li>
      <li>默认只入库。需要领取链接时设 <code>autoShare: true</code>，并启用对应 Bot 的文件接收。</li>
      <li>成功时 <code>code</code> 为 0，<code>data.resourceId</code> 为资源编号，可选的领取链接在 <code>data.shareUrl</code>。仓库原消息保留。</li>
    </ul>
  </div>
</template>

<script setup>
  import { computed } from 'vue'
  import { copyFileText } from '../utils/file-library'

  defineOptions({ name: 'TgImportMessagesGuide' })
  const props = defineProps({ warehouseId: { type: Number, required: true }, title: { type: String, default: '资料入库' } })
  const endpoint = window.location.origin + '/tg-upload/tgBot/importTgMessages'
  const headers = 'Content-Type: application/json\nX-Upload-Key: <接口密钥>'
  const body = computed(() => JSON.stringify({
    warehouseId: props.warehouseId, requestId: 'import-001', title: props.title,
    autoShare: false, autoPublish: false,
    messages: [{ messageId: 101 }, { messageId: 102 }]
  }, null, 2))
  const command = "curl --request POST '" + endpoint + "' --header 'Content-Type: application/json' --header 'X-Upload-Key: <接口密钥>' --data-binary @import.json"
</script>

<style scoped>
  .import-guide { display: grid; gap: 10px; min-width: 0; overflow-wrap: anywhere; line-height: 1.65 }
  p, pre { margin: 0 }
  p, li { color: var(--mg-muted); font-size: 12px }
  strong { color: var(--mg-title); font-size: 12px; font-weight: 500 }
  code, pre { font: 12px/1.65 ui-monospace, Consolas, monospace; user-select: text }
  pre { white-space: pre-wrap; overflow-wrap: anywhere }
  .endpoint > code { display: block; color: var(--mg-title) }
  .snippet { min-width: 0; background: var(--mg-subtle); border-radius: 6px; padding: 8px 10px }
  .snippet-heading { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: 4px 12px; margin-bottom: 4px }
  ul { margin: 0; padding-left: 18px }
  li + li { margin-top: 4px }
</style>
