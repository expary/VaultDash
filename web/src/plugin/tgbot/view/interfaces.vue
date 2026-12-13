<template>
  <section class="tg-file-page tg-interface-page">
    <div class="mb-5">
      <h2 class="text-base font-semibold mb-2">Bot API 服务</h2>
      <p class="tg-muted mb-3">
        每个 Bot 可单独选择云端或本地 API。切换前需停止接收，且退出云端后 10
        分钟内无法切回。
      </p>
      <div v-if="botsLoading" class="py-4">
        <el-skeleton :rows="2" animated />
      </div>
      <el-alert
        v-else-if="botsError"
        type="error"
        :closable="false"
        title="Bot 列表加载失败"
        class="mb-3"
      >
        <el-button link type="primary" @click="loadBots">重试</el-button>
      </el-alert>
      <el-empty
        v-else-if="!bots.length"
        description="请先添加并核验 Bot"
        :image-size="64"
      />
      <div v-else class="grid gap-3 xl:grid-cols-2">
        <article v-for="bot in bots" :key="bot.ID" class="bot-card">
          <div class="font-medium mb-2">{{ bot.label }}</div>
          <BotEndpoint :id="bot.ID" @changed="refreshBots" />
        </article>
      </div>
    </div>

    <FileList
      ref="keyList"
      title="上传接口密钥"
      description="密钥按仓库授权，并限制在内网 IP 使用。明文仅在创建时显示一次。"
      placeholder="搜索接口名称或编号"
      :request="getTgUploadKeyList"
      :states="KEY_STATUS"
      :icon="Key"
      empty="还没有上传接口密钥"
    >
      <template #action>
        <el-button
          type="primary"
          :icon="Plus"
          :loading="optionsLoading"
          @click="openCreate"
          >创建接口密钥</el-button
        >
      </template>
      <template #empty>
        <p>创建后把密钥安全保存到调用程序，后台不会再次显示。</p>
      </template>
      <template #default="{ row, bot }">
        <div class="tg-identity">
          <div class="tg-icon">
            <el-icon><Key /></el-icon>
          </div>
          <div class="min-w-0">
            <span class="tg-label" :title="row.name">{{ row.name }}</span>
            <div class="tg-muted truncate" :title="bot">{{ bot }}</div>
            <div class="tg-muted truncate">
              仓库：{{ row.warehouseName || '编号 ' + row.warehouseId }}
            </div>
          </div>
        </div>
        <div class="tg-meta">
          <el-tag size="small" :type="row.revokedAt ? 'info' : 'success'">{{
            row.revokedAt ? '已撤销' : '可用'
          }}</el-tag>
          <div class="tg-muted mt-1">
            允许 IP {{ row.allowedIps?.join(', ') || '—' }}
          </div>
        </div>
        <div class="tg-moment">
          最近调用
          <div class="tg-muted">{{ fileDate(row.lastUsedAt) }}</div>
          <div class="tg-muted">创建于 {{ fileDate(row.createdAt) }}</div>
        </div>
        <div class="tg-controls">
          <el-button
            link
            type="danger"
            :disabled="!!pendingKey || !!row.revokedAt"
            :loading="pendingKey === row.ID"
            @click="revokeKey(row)"
            >撤销密钥</el-button
          >
        </div>
      </template>
    </FileList>

    <FileList
      ref="callList"
      class="mt-6"
      title="接口调用记录"
      description="仅保留来源 IP、接口动作、结果和时间，不记录上传文件内容或调用密钥。"
      placeholder="搜索来源 IP 或接口动作"
      :request="getTgUploadCallList"
      :filters="callFilters"
      :icon="Connection"
      empty="还没有接口调用记录"
    >
      <template #filters>
        <el-select
          v-model="callFilters.keyId"
          clearable
          placeholder="全部接口"
          aria-label="按接口筛选"
          @change="callList?.search()"
        >
          <el-option
            v-for="key in keys"
            :key="key.ID"
            :value="key.ID"
            :label="
              key.name +
              ' · ' +
              (key.warehouseName || '仓库 ' + key.warehouseId)
            "
          />
        </el-select>
      </template>
      <template #default="{ row, bot }">
        <div class="tg-identity">
          <div class="tg-icon">
            <el-icon><Connection /></el-icon>
          </div>
          <div class="min-w-0">
            <span class="tg-label" :title="row.action">{{ row.action }}</span>
            <div class="tg-muted truncate" :title="bot">{{ bot }}</div>
            <div class="tg-muted truncate">接口编号 {{ row.keyId }}</div>
          </div>
        </div>
        <div class="tg-meta">
          {{ row.address }}
          <div class="tg-muted">来源 IP</div>
        </div>
        <div class="tg-meta">
          <el-tag size="small" :type="row.success ? 'success' : 'danger'">{{
            row.success ? '成功' : '拒绝或失败'
          }}</el-tag>
        </div>
        <div class="tg-moment">
          调用时间
          <div class="tg-muted">{{ fileDate(row.createdAt) }}</div>
        </div>
      </template>
    </FileList>
    <el-card shadow="never" class="api-guide">
      <h2 class="font-semibold mb-2">调用方式</h2>
      <p class="tg-muted mb-3">
        默认地址为 http://127.0.0.1:9034，仅服务器本机可访问。其他机器需通过 VPN
        或私有网络连接到配置的内网地址，不能直接暴露到公网。
      </p>
      <p class="tg-muted mb-2">
        所有请求携带 X-Upload-Key 请求头。先创建任务，再按 16 MiB
        以内的分片顺序上传，最后调用 completeTgUploadTask。
      </p>
      <pre>
POST http://127.0.0.1:9034/tgBot/createTgUploadTask
X-Upload-Key: &lt;创建后保存的接口密钥&gt;
Content-Type: application/json

{ "warehouseId": 1, "requestId": "batch-20261213-001", "title": "视频合集", "autoShare": true,
  "items": [{ "fileName": "video.mp4", "fileSize": 1024, "sha256": "&lt;64 位小写十六进制 SHA-256&gt;" }] }

POST /tgBot/uploadTgFileChunk?id=&lt;taskId&gt;&amp;position=1&amp;offset=0
X-Upload-Key: &lt;创建后保存的接口密钥&gt;
Content-Type: application/octet-stream

&lt;最多 16 MiB 的原始文件字节&gt;

POST /tgBot/completeTgUploadTask
X-Upload-Key: &lt;创建后保存的接口密钥&gt;
Content-Type: application/json

{ "id": &lt;taskId&gt; }</pre
      >
      <p class="tg-muted mt-2">
        每次分片响应会返回已确认的字节偏移。断线后查询 getTgUploadTask
        并从对应文件的 received 偏移继续。
      </p>
    </el-card>

    <el-dialog
      v-model="createDialog"
      title="创建上传接口密钥"
      width="min(520px, 94vw)"
      destroy-on-close
    >
      <el-form label-position="top" @submit.prevent>
        <el-form-item label="接口名称" required>
          <el-input
            v-model="form.name"
            maxlength="64"
            show-word-limit
            placeholder="例如：批量归档脚本"
          />
        </el-form-item>
        <el-form-item label="授权仓库" required>
          <el-select
            v-model="form.warehouseId"
            class="w-full"
            filterable
            placeholder="选择已启用的仓库"
            :loading="optionsLoading"
          >
            <el-option
              v-for="warehouse in warehouses"
              :key="warehouse.ID"
              :value="warehouse.ID"
              :label="warehouse.name + ' · ' + warehouse.botLabel"
            />
          </el-select>
        </el-form-item>
        <el-form-item label="允许调用的内网 IP 或 CIDR" required>
          <el-input
            v-model="form.allowedIPs"
            type="textarea"
            :rows="3"
            placeholder="127.0.0.1&#10;10.20.0.0/16"
          />
          <div class="tg-muted mt-1">
            每行一个地址或网段，只接受回环地址、私有 IPv4 和 ULA IPv6。
          </div>
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="createDialog = false">取消</el-button>
        <el-button
          type="primary"
          :loading="submitting"
          :disabled="!warehouses.length"
          @click="createKey"
          >生成并登记</el-button
        >
      </template>
    </el-dialog>

    <el-dialog
      v-model="secretDialog"
      title="请立即保存接口密钥"
      width="min(600px, 94vw)"
      :close-on-click-modal="false"
      :show-close="false"
    >
      <el-alert
        type="warning"
        :closable="false"
        show-icon
        title="此密钥只显示这一次。关闭窗口后无法找回，只能撤销并重新创建。"
        class="mb-4"
      />
      <el-input
        :model-value="createdSecret"
        readonly
        type="textarea"
        :rows="3"
        autocomplete="off"
      />
      <template #footer>
        <el-button @click="copyFileText(createdSecret, '接口密钥')"
          >复制密钥</el-button
        >
        <el-button type="primary" @click="closeSecret">我已安全保存</el-button>
      </template>
    </el-dialog>
  </section>
</template>

<script setup>
  import { onMounted, reactive, ref } from 'vue'
  import { ElMessage } from 'element-plus'
  import { Connection, Key, Plus } from '@element-plus/icons-vue'
  import { sha256 } from '@noble/hashes/sha2.js'
  import FileList from '../components/file-list.vue'
  import BotEndpoint from '../components/bot-endpoint.vue'
  import { getTgBotList } from '../api/tg-bot'
  import { getTgWarehouseList } from '../api/tg-file'
  import {
    createTgUploadKey,
    getTgUploadCallList,
    getTgUploadKeyList,
    revokeTgUploadKey
  } from '../api/tg-upload'
  import {
    botLabel,
    confirmFileAction,
    copyFileText,
    fileDate,
    fileOptions
  } from '../utils/file-library'

  defineOptions({ name: 'TelegramInterfaces' })

  const KEY_STATUS = { enabled: '可用', revoked: '已撤销' }
  const bots = ref([])
  const keys = ref([])
  const warehouses = ref([])
  const botsLoading = ref(false)
  const botsError = ref(false)
  const optionsLoading = ref(false)
  const keyList = ref()
  const callList = ref()
  const pendingKey = ref(0)
  const createDialog = ref(false)
  const secretDialog = ref(false)
  const submitting = ref(false)
  const createdSecret = ref('')
  const callFilters = reactive({ keyId: undefined })
  const form = reactive({
    name: '',
    warehouseId: undefined,
    allowedIPs: '127.0.0.1'
  })

  function toHex(bytes) {
    return Array.from(bytes, (value) =>
      value.toString(16).padStart(2, '0')
    ).join('')
  }

  function createSecret() {
    if (!globalThis.crypto?.getRandomValues)
      throw new Error('当前浏览器不支持安全的随机数生成')
    return 'vd_' + toHex(globalThis.crypto.getRandomValues(new Uint8Array(32)))
  }

  async function loadBots() {
    botsLoading.value = true
    botsError.value = false
    try {
      bots.value = await fileOptions(getTgBotList, {}, (bot) => ({
        ...bot,
        label: botLabel(bot)
      }))
    } catch {
      botsError.value = true
    } finally {
      botsLoading.value = false
    }
  }

  async function refreshBots() {
    await loadBots()
  }

  async function loadKeyOptions() {
    try {
      keys.value = await fileOptions(getTgUploadKeyList, {}, (key) => key)
    } catch {
      keys.value = []
    }
  }

  async function loadWarehouses() {
    const botNames = new Map(bots.value.map((bot) => [bot.ID, bot.label]))
    warehouses.value = await fileOptions(
      getTgWarehouseList,
      { status: 'enabled' },
      (warehouse) => ({
        ...warehouse,
        botLabel:
          botNames.get(warehouse.botRecordId) ||
          'Bot 记录 ' + warehouse.botRecordId
      })
    )
  }

  async function openCreate() {
    if (optionsLoading.value) return
    optionsLoading.value = true
    try {
      await Promise.all([loadBots(), loadKeyOptions()])
      await loadWarehouses()
      form.name = ''
      form.warehouseId = warehouses.value[0]?.ID
      form.allowedIPs = '127.0.0.1'
      createDialog.value = true
      if (!warehouses.value.length) ElMessage.warning('请先绑定并启用文件仓库')
    } catch {
      ElMessage.error('仓库列表加载失败，请稍后重试')
    } finally {
      optionsLoading.value = false
    }
  }

  async function createKey() {
    const name = form.name.trim()
    const allowedIps = [
      ...new Set(
        form.allowedIPs
          .split(/[\s,;]+/)
          .map((ip) => ip.trim())
          .filter(Boolean)
      )
    ]
    if (!name || !form.warehouseId || !allowedIps.length) {
      ElMessage.warning('请填写接口名称、授权仓库和允许调用的内网 IP')
      return
    }
    if (name.length > 64 || allowedIps.some((ip) => ip.length > 64)) {
      ElMessage.warning('请检查接口名称或 IP/CIDR 长度')
      return
    }
    submitting.value = true
    try {
      const secret = createSecret()
      const digest = toHex(sha256(new TextEncoder().encode(secret)))
      const result = await createTgUploadKey({
        warehouseId: form.warehouseId,
        name,
        digest,
        allowedIps
      })
      if (result?.code !== 0) {
        ElMessage.error(result?.msg || '接口密钥登记失败')
        return
      }
      createdSecret.value = secret
      createDialog.value = false
      secretDialog.value = true
      await Promise.all([
        keyList.value?.load(),
        callList.value?.load(),
        loadKeyOptions()
      ])
    } catch (error) {
      ElMessage.error(error?.message || '接口密钥登记失败')
    } finally {
      submitting.value = false
    }
  }

  function closeSecret() {
    createdSecret.value = ''
    secretDialog.value = false
  }

  async function revokeKey(row) {
    if (
      pendingKey.value ||
      !(await confirmFileAction(
        '撤销接口密钥',
        '撤销「' + row.name + '」后，使用该密钥的上传请求将无法继续。'
      ))
    )
      return
    pendingKey.value = row.ID
    try {
      const result = await revokeTgUploadKey({ id: row.ID }).catch(() => null)
      if (result?.code === 0) {
        ElMessage.success('接口密钥已撤销')
        await Promise.all([
          keyList.value?.load(),
          callList.value?.load(),
          loadKeyOptions()
        ])
      } else if (result) {
        ElMessage.error(result.msg || '撤销失败')
      }
    } finally {
      pendingKey.value = 0
    }
  }

  onMounted(async () => {
    await loadBots()
    await loadKeyOptions()
  })
</script>

<style scoped>
  .tg-interface-page {
    display: grid;
    gap: 16px;
  }
  .bot-card {
    min-width: 0;
    padding: 16px;
    border: 1px solid var(--el-border-color-lighter);
    border-radius: 12px;
    background: var(--el-bg-color);
  }
  .api-guide {
    min-width: 0;
  }
  .api-guide pre {
    max-width: 100%;
    overflow-x: auto;
    padding: 14px;
    border-radius: 8px;
    background: var(--el-fill-color-light);
    color: var(--el-text-color-primary);
    font: 12px/1.7 ui-monospace, SFMono-Regular, Consolas, monospace;
    white-space: pre;
  }
</style>
