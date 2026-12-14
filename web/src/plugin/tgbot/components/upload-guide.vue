<template>
  <el-dialog
    class="mg-dialog"
    v-model="open"
    title="批量上传开发文档"
    width="min(720px, 94vw)"
    top="6vh"
    append-to-body
    destroy-on-close
    @open="tab = 'account'"
  >
    <el-tabs v-model="tab" class="upload-guide">
      <el-tab-pane label="Telegram 账号" name="account">
        <div class="guide-body">
          <p class="intro">个人账号直接私聊目标 Bot。文件通过 Telegram 送到服务器，不需要连接本地端口或填写接口密钥。</p>
          <h3>首次使用</h3>
          <p>在「文件仓库 → 操作 → 接收设置」选择默认仓库、开启接收并保存。已经是上传管理员的账号可直接开始。</p>
          <p>新账号私聊发送 <code>/apply</code> 等待管理员允许，或发送 <code>/apply 六位加入码</code> 直接加入。将占位文字换成该 Bot 的加入码。只有新授权成功才回复「通过」。</p>
          <h3>一次上传一个合集</h3>
          <ol>
            <li>单独发送 <code>/new 课程 A</code>，等待 Bot 显示「已收录」。</li>
            <li>按顺序发完这一组文件。普通文字也会被收录，避免夹入无关消息。</li>
            <li>发送 <code>/preview</code> 核对总数，再发送一次 <code>/done</code>。看到「已保存」后记录分享 ID 和链接。</li>
          </ol>
          <h3>用账号脚本分流</h3>
          <p>给 A、B 两个 Bot 分别授权。将课程 A 发给 Bot A，课程 B 发给 Bot B。每个私聊同时只处理一个合集。监听新消息和消息编辑，Bot 会更新原来的进度消息。</p>
          <p>如果已用 Telethon 1.x 登录并获授权，可以使用 <el-link :href="accountUrl" target="_blank" rel="noopener noreferrer" type="primary">account_upload.py</el-link>。将示例中的用户名和路径换成自己的。</p>
          <pre>from account_upload import upload_collection

result = await upload_collection(
    client, '@your_a_bot', '课程 A',
    ['a/01.mp4', 'a/02.mp4']
)</pre>
          <p>超时先用 <code>/preview</code> 或 <code>/list</code> 核对。追加发送 <code>/append</code>、空格和含 <code>R_</code> 前缀的完整分享 ID，发完再用 <code>/done</code>。用 <code>/cancel</code> 放弃草稿，仓库原消息仍保留。</p>
        </div>
      </el-tab-pane>
      <el-tab-pane label="批量脚本" name="script">
        <div class="guide-body">
          <p class="intro">文件在电脑或服务器上时，用 Python 3.11+ 和仓库密钥即可批量入库，无需登录 Telegram。脚本只用标准库。</p>
          <h3>1. 设置每个仓库的密钥</h3>
          <p>在「接口管理」创建密钥，允许脚本的内网来源 IP。本机运行填 <code>127.0.0.1</code>。在 Bash 中逐个输入密钥，明文只在创建时显示一次。</p>
          <p>{{ hasKeys ? '示例取自当前可用密钥对应的仓库，运行前请核对仓库编号。' : '下方用 23 和 45 举例，请替换为实际仓库编号和文件路径。' }}</p>
          <div class="snippet">
            <el-button link type="primary" @click="copyFileText(setup, '环境变量命令')">复制命令</el-button>
            <pre>{{ setup }}</pre>
          </div>
          <h3>2. 将清单保存为 jobs.json</h3>
          <p>一项对应一个合集。用 <code>warehouseId</code> 选择仓库和 Bot，按 <code>paths</code> 顺序发送。新合集换一个 <code>requestId</code>，中断续传保留原值、原密钥和原文件。</p>
          <div class="snippet">
            <el-button link type="primary" @click="copyFileText(manifest, '示例清单')">复制清单</el-button>
            <pre>{{ manifest }}</pre>
          </div>
          <p><code>autoShare: true</code> 需要同步 Bot 用户名并开启接收。只入库可填 <code>false</code>。同一 Bot 排队，不同 Bot 可并行。</p>
          <p>若要分发，同一个合集应包含预览图和 MP4。可填写 <code>"categories": ["摄影"]</code>，分类须在该 Bot 中已创建。默认仅保存，显式设置 <code>"autoPublish": true</code> 才会触发允许自动发布的订阅。请在「TG 发布管理」核对每个目标的结果。</p>
          <h3>3. 提交并等待结果</h3>
          <p>将 <el-link :href="scriptUrl" target="_blank" rel="noopener noreferrer" type="primary">upload_queue.py</el-link> 和清单放在当前工作目录。相对文件路径以该目录为准。</p>
          <div class="snippet">
            <el-button link type="primary" @click="copyFileText(command, '上传命令')">复制上传命令</el-button>
            <pre>{{ command }}</pre>
          </div>
          <p>去掉 <code>--wait</code> 可在排队后退出。<code>--show-link</code> 会把分享链接打印到终端，公共日志中请省略。单独查询时将 123 改为返回的任务编号。</p>
          <pre>python3 upload_queue.py --status {{ ids[0] }} 123</pre>
          <h3>脚本在另一台电脑上</h3>
          <p>默认地址只在 VaultDash 服务器上可用。也可通过 VPN 或受信内网，让管理员将 <code>VAULTDASH_TG_UPLOAD_LISTEN</code> 绑定到私网 IP 并授权来源，再给命令加 <code>--host 私网IP --port 9034</code>。不要开放公网端口。</p>
        </div>
      </el-tab-pane>
      <el-tab-pane label="HTTP 接口" name="http">
        <div class="guide-body">
          <p class="intro">默认入口为 <code>http://127.0.0.1:9034/tgBot/</code>。以下请求均携带 <code>X-Upload-Key</code>，同一任务始终用创建它的密钥。8081 仅供服务端连接 Bot。</p>
          <h3>1. 创建任务</h3>
          <pre>POST createTgUploadTask
Content-Type: application/json
{{ httpExample }}</pre>
          <p>示例文件内容为 <code>abc</code>，不含换行。实际使用时填文件名、字节数和 64 位小写 SHA-256。单任务 1 至 1000 个文件，每个文件大于 0 且最多 2000 MiB。每次检查响应中的 <code>code === 0</code>，否则查看 <code>msg</code>。</p>
          <h3>2. 分片上传并提交</h3>
          <pre>POST uploadTgFileChunk?id=123&amp;position=1&amp;offset=0
Content-Type: application/octet-stream</pre>
          <p>用 <code>data.ID</code> 替换 123。文件位置从 1 开始，偏移从 0 开始。每次按顺序发送最多 16 MiB 原始字节，响应的 <code>data</code> 就是下次偏移。全部传完后提交。</p>
          <pre>POST completeTgUploadTask
Content-Type: application/json
{ "id": 123 }</pre>
          <h3>3. 查询进度和结果</h3>
          <pre>GET getTgUploadTask?id=123</pre>
          <p>断线后按 <code>files[].received</code> 续传。<code>queued</code> 表示已排队，<code>sending</code> 时查看 <code>sentFiles</code>。等到 <code>success</code> 后读取 <code>resourceId</code> 和可选的 <code>shareUrl</code>。</p>
          <p><code>failed</code> 时先查看 <code>lastError</code>。遇到 <code>uncertain</code> 先人工核对仓库，避免重复发送。重试和取消方法见完整文档。</p>
        </div>
      </el-tab-pane>
    </el-tabs>
    <template #footer>
      <div class="guide-footer">
        <el-link :href="guideUrl" target="_blank" rel="noopener noreferrer" type="primary">完整文档与示例 ↗</el-link>
        <el-button @click="open = false">关闭</el-button>
      </div>
    </template>
  </el-dialog>
</template>

<script setup>
  import { computed, ref } from 'vue'
  import { copyFileText } from '../utils/file-library'

  defineOptions({ name: 'TgUploadGuide' })
  const open = defineModel({ type: Boolean, default: false })
  const props = defineProps({ keys: { type: Array, required: true } })
  const tab = ref('account')
  const guideUrl = 'https://github.com/expary/VaultDash/blob/main/deploy/telegram/BATCH_UPLOAD.md'
  const accountUrl = 'https://github.com/expary/VaultDash/blob/main/deploy/telegram/account_upload.py'
  const scriptUrl = 'https://github.com/expary/VaultDash/blob/main/deploy/telegram/upload_queue.py'
  const hasKeys = computed(() => props.keys.length > 0)
  const ids = computed(() => hasKeys.value
    ? [...new Set(props.keys.map((key) => key.warehouseId))].slice(0, 2)
    : [23, 45])
  const setup = computed(() => ids.value.map((id) => {
    const name = 'VAULTDASH_UPLOAD_KEY_' + id
    return "read -rsp '仓库 " + id + " 密钥 ' " + name + '\necho\nexport ' + name
  }).join('\n'))
  const jobs = computed(() => ids.value.map((id, i) => ({
    warehouseId: id, requestId: i ? 'course-b-001' : 'course-a-001',
    title: i ? '课程 B' : '课程 A', autoShare: !i,
    paths: i ? ['b/01.mp4'] : ['a/01.mp4', 'a/02.mp4']
  })))
  const manifest = computed(() => JSON.stringify(jobs.value, null, 2))
  const command = 'python3 upload_queue.py jobs.json --wait --show-link'
  const httpExample = computed(() => JSON.stringify({
    warehouseId: ids.value[0], requestId: 'demo-001', title: '资料', autoShare: false,
    items: [{ fileName: 'demo.txt', fileSize: 3, sha256: 'ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad' }]
  }, null, 2))
</script>

<style scoped>
  .upload-guide :deep(.el-tabs__header) { margin-bottom: 10px; }
  .upload-guide :deep(.el-tabs__item) { padding-inline: 12px; }
  .guide-body { max-height: 60vh; overflow: auto; overscroll-behavior: contain; padding-right: 8px; line-height: 1.7; overflow-wrap: anywhere; }
  .guide-body h3 { font-size: 14px; font-weight: 600; margin: 16px 0 5px; color: var(--el-text-color-primary); }
  .guide-body p + p, .guide-body li + li { margin-top: 6px; }
  .guide-body ol { padding-left: 22px; list-style: decimal; }
  .intro { color: var(--el-text-color-primary); }
  .guide-body pre, .guide-body code { background: var(--el-fill-color-light); border-radius: 5px; font: 13px/1.65 ui-monospace, Consolas, monospace; }
  .guide-body code { padding: 1px 4px; }
  .guide-body pre { padding: 10px 12px; white-space: pre-wrap; overflow-wrap: anywhere; margin: 7px 0; }
  .snippet { background: var(--el-fill-color-light); border-radius: 6px; margin: 8px 0; padding: 4px 10px; text-align: right; }
  .snippet pre { text-align: left; padding: 0; margin: 0 0 6px; }
  @media (max-width: 400px) {
    .upload-guide :deep(.el-tabs__item) { font-size: 13px; padding-inline: 6px; }
  }
  .guide-footer { display: flex; align-items: center; justify-content: space-between; }
</style>
