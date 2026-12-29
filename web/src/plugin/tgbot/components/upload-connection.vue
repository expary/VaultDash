<template>
  <section class="upload-connection" aria-label="接口连接详情">
    <header>
      <h4>连接信息</h4>
      <el-button link type="primary" @click="copyFileText(connectionInfo, '连接信息')">复制连接信息</el-button>
    </header>
    <dl>
      <div v-for="field in connectionFields" :key="field.label">
        <dt>{{ field.label }}</dt>
        <dd><code>{{ field.value }}</code><el-button link type="primary" :aria-label="'复制' + field.label" @click="copyFileText(field.value, field.label)">复制</el-button></dd>
      </div>
    </dl>
    <p class="mg-caption">请求须来自上方允许的 IP。请使用创建时保存的密钥，替换 <code>&lt;接口密钥&gt;</code>。</p>
    <details open>
      <summary>调用示例</summary>
      <el-tabs v-model="tab" class="mg-tabs">
        <el-tab-pane label="直接入库" name="import">
          <ImportMessagesGuide :warehouse-id="uploadKey.warehouseId" :title="uploadKey.name" />
        </el-tab-pane>
        <el-tab-pane label="任务查询" name="http">
          <p class="mg-caption">查询上传任务进度，将 123 替换为该密钥创建的任务编号。</p>
          <div class="snippet">
            <el-button link type="primary" @click="copyFileText(httpExample, 'HTTP 示例')">复制 HTTP 示例</el-button>
            <pre>{{ httpExample }}</pre>
          </div>
          <p class="mg-caption">创建任务等请求使用 JSON；文件分片使用 application/octet-stream。响应中 code 为 0 表示成功，否则查看 msg。</p>
        </el-tab-pane>
        <el-tab-pane label="批量脚本" name="script">
          <p class="mg-caption">下载 <a v-if="scriptUrl" :href="scriptUrl" download="upload_queue.py">upload_queue.py</a><span v-else>项目中的 upload_queue.py</span>，在 Bash 中输入密钥：</p>
          <div class="snippet">
            <el-button link type="primary" @click="copyFileText(scriptSetup, '密钥设置命令')">复制设置命令</el-button>
            <pre>{{ scriptSetup }}</pre>
          </div>
          <p class="mg-caption">保存为 jobs.json，替换文件路径后执行上传命令。</p>
          <div class="snippet">
            <el-button link type="primary" @click="copyFileText(manifest, '上传清单')">复制上传清单</el-button>
            <pre>{{ manifest }}</pre>
          </div>
          <div class="snippet">
            <el-button link type="primary" @click="copyFileText(scriptCommand, '上传命令')">复制上传命令</el-button>
            <pre>{{ scriptCommand }}</pre>
          </div>
        </el-tab-pane>
      </el-tabs>
    </details>
  </section>
</template>

<script setup>
  import { computed, ref } from 'vue'
  import { copyFileText } from '../utils/file-library'
  import ImportMessagesGuide from './import-messages-guide.vue'

  defineOptions({ name: 'TgUploadConnection' })
  const props = defineProps({ uploadKey: { type: Object, required: true } })
  const tab = ref('import')
  const remoteBase = window.location.origin + '/tg-upload/tgBot/'
  const authHeader = 'X-Upload-Key: <接口密钥>'
  const connectionFields = [
    { label: '远程上传地址', value: remoteBase },
    { label: '鉴权请求头', value: authHeader },
    { label: '服务器本机地址', value: 'http://127.0.0.1:9034/tgBot/' }
  ]
  const connectionInfo = computed(() => [
    '接口：' + props.uploadKey.name,
    '授权仓库：' + props.uploadKey.warehouseId,
    ...connectionFields.map(field => field.label + '：' + field.value),
    '允许 IP：' + (props.uploadKey.allowedIps || []).join('、')
  ].join('\n'))
  const httpExample = "curl '" + remoteBase + "getTgUploadTask?id=123' --header " + JSON.stringify(authHeader)
  const scriptSetup = computed(() => {
    const env = 'VAULTDASH_UPLOAD_KEY_' + props.uploadKey.warehouseId
    return ["read -rsp '接口密钥 ' " + env, 'echo', 'export ' + env].join('\n')
  })
  const manifest = computed(() => JSON.stringify([{
    warehouseId: props.uploadKey.warehouseId, requestId: 'upload-001',
    title: props.uploadKey.name, autoShare: false, paths: ['/path/to/video.mp4']
  }], null, 2))
  const scriptCommand = "python3 upload_queue.py jobs.json --wait --base-url '" + remoteBase + "'"
  const [scriptUrl] = Object.values(import.meta.glob('../../../../../deploy/telegram/upload_queue.py', { query: '?url', import: 'default', eager: true }))
</script>

<style scoped>
  .upload-connection { border-top: 1px solid var(--mg-line); padding-top: 12px; margin-top: 4px; min-width: 0 }
  header { display: flex; align-items: center; justify-content: space-between; gap: 12px }
  h4 { color: var(--mg-title); font-size: 13px; font-weight: 600; margin: 0 }
  dl { margin: 10px 0 }
  dl > div + div { margin-top: 10px }
  dt { color: var(--mg-muted); font-size: 12px; margin-bottom: 3px }
  dd { display: flex; align-items: flex-start; gap: 12px; margin: 0 }
  dd code { flex: 1; min-width: 0; overflow-wrap: anywhere; user-select: text }
  dd .el-button { flex: none; margin-top: 2px }
  code, pre { font: 12px/1.65 ui-monospace, Consolas, monospace }
  details { margin-top: 12px }
  summary { cursor: pointer; color: var(--mg-accent); padding-block: 2px }
  a { color: var(--mg-accent); text-decoration: underline }
  .snippet { min-width: 0; background: var(--mg-subtle); border-radius: 6px; padding: 4px 10px 10px; margin-top: 8px; text-align: right }
  pre { white-space: pre-wrap; overflow-wrap: anywhere; text-align: left; margin: 0; user-select: text }
</style>
