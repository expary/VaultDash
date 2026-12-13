<template>
  <section class="tg-file-page tg-interface-page">
    <BotEndpoint />
    <FileList
      ref="keyList"
      class="tg-compact tg-keys"
      title="上传接口密钥"
      description="上传接口密钥"
      placeholder="搜索接口名称或编号"
      :request="getActiveKeys"
      :icon="Key"
      empty="暂无可用密钥"
      @change-bot="loadKeyOptions"
    >
      <template #action>
        <div class="flex items-center">
          <el-button :icon="Document" @click="guideOpen = true">开发文档</el-button>
          <el-button type="primary" :icon="Plus" :loading="optionsLoading" @click="openCreate">
            创建接口密钥
          </el-button>
        </div>
      </template>
      <template #empty>
        <p>脚本上传时，给目标仓库创建密钥并保存一次性显示的明文。</p>
      </template>
      <template #default="{ row, bot }">
        <div class="tg-identity">
          <div class="min-w-0">
            <div class="flex items-center gap-2">
              <span class="tg-label" :title="row.name">{{ row.name }}</span>
              <el-tag size="small" type="info">接口 #{{ row.ID }}</el-tag>
            </div>
            <div class="tg-subline">
              <span class="truncate" :title="bot">{{ bot }}</span>
              <span class="truncate" :title="row.warehouseName">
                仓库 #{{ row.warehouseId }} · {{ row.warehouseName || '未命名' }}
              </span>
            </div>
          </div>
        </div>
        <div class="tg-facts">
          <el-popover v-if="row.allowedIps?.length > 1" trigger="click" placement="top-start" :width="260">
            <template #reference>
              <el-button link type="primary" size="small">允许 IP · {{ row.allowedIps.length }} 个</el-button>
            </template>
            <div class="allowed-ips">
              <div v-for="ip in row.allowedIps" :key="ip">{{ ip }}</div>
            </div>
          </el-popover>
          <span v-else>允许 IP {{ row.allowedIps?.[0] || '—' }}</span>
          <span class="tg-time" :title="'创建于 ' + fileDate(row.createdAt)">
            {{ row.lastUsedAt ? '最近调用 ' + fileDate(row.lastUsedAt) : '尚未调用' }}
          </span>
        </div>
        <div class="tg-controls">
          <el-button link type="danger" :disabled="!!pendingKey" :loading="pendingKey === row.ID" @click="revokeKey(row)">
            撤销密钥
          </el-button>
        </div>
      </template>
    </FileList>

    <FileList
      ref="callList"
      class="tg-compact tg-calls"
      title="接口调用记录"
      description="接口调用记录"
      placeholder="搜索来源 IP 或接口动作"
      :request="getTgUploadCallList"
      :filters="callFilters"
      :icon="Connection"
      empty="暂无调用记录"
      @reset="callFilters.keyId = undefined"
    >
      <template #filters>
        <el-select v-model="callFilters.keyId" clearable placeholder="全部接口" aria-label="按接口筛选">
          <el-option
            v-for="key in keys"
            :key="key.ID"
            :value="key.ID"
            :label="key.name + ' · ' + (key.warehouseName || '仓库 ' + key.warehouseId)"
          />
        </el-select>
      </template>
      <template #default="{ row, bot }">
        <div class="tg-identity">
          <div class="min-w-0">
            <div class="flex items-center gap-2">
              <span class="tg-label" :title="row.action">{{ row.action }}</span>
              <el-tag size="small" :type="row.success ? 'success' : 'danger'">
                {{ row.success ? '成功' : '拒绝或失败' }}
              </el-tag>
            </div>
            <div class="tg-subline">
              <span class="truncate" :title="bot">{{ bot }}</span>
              <span>接口 #{{ row.keyId }}</span>
              <span class="truncate" :title="row.address">{{ row.address }}</span>
            </div>
          </div>
        </div>
        <div class="tg-controls"><time>{{ fileDate(row.createdAt) }}</time></div>
      </template>
    </FileList>
    <UploadGuide v-model="guideOpen" :keys="keys" />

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
              :label="'#' + warehouse.ID + ' · ' + warehouse.name + ' · ' + warehouse.botLabel"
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
  import { Connection, Document, Key, Plus } from '@element-plus/icons-vue'
  import { sha256 } from '@noble/hashes/sha2.js'
  import FileList from '../components/file-list.vue'
  import UploadGuide from '../components/upload-guide.vue'
  import BotEndpoint from '../components/bot-endpoint.vue'
  import { getTgWarehouseList } from '../api/tg-file'
  import {
    createTgUploadKey,
    getTgUploadCallList,
    getTgUploadKeyList,
    revokeTgUploadKey
  } from '../api/tg-upload'
  import {
    confirmFileAction,
    copyFileText,
    fileDate,
    fileOptions
  } from '../utils/file-library'

  defineOptions({ name: 'TelegramInterfaces' })

  const guideOpen = ref(false)
  const getActiveKeys = (params) => getTgUploadKeyList({ ...params, status: 'enabled' })
  const keys = ref([])
  const warehouses = ref([])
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

  async function loadKeyOptions() {
    try {
      keys.value = await fileOptions(getActiveKeys, {}, (key) => key)
      if (callFilters.keyId && !keys.value.some((key) => key.ID === callFilters.keyId)) {
        callFilters.keyId = undefined
      }
    } catch {
      keys.value = []
    }
  }

  async function loadWarehouses() {
    const bots = await keyList.value.loadBots()
    const botNames = new Map((bots || []).map((bot) => [bot.ID, bot.label]))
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
        if (callFilters.keyId === row.ID) callFilters.keyId = undefined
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

  onMounted(loadKeyOptions)
</script>

<style scoped>
  .tg-interface-page {
    display: grid;
    gap: 14px;
    grid-template-columns: minmax(0, 1fr);
  }
  .tg-interface-page :deep(header) { gap: 8px; margin-bottom: 8px; }
  .tg-interface-page :deep(header > p) { color: var(--el-text-color-primary); font-weight: 600; }
  .tg-interface-page :deep(.tg-results) { min-height: 0; }
  .tg-interface-page :deep(.tg-empty) { gap: 4px; padding: 12px; min-height: 94px; font-size: 12px; }
  .tg-interface-page :deep(.tg-empty .el-icon) { font-size: 22px !important; }
  .tg-interface-page :deep(.tg-empty h3) { font-size: 14px; }
  .tg-interface-page :deep(footer) { padding: 5px 12px; }
  .tg-calls :deep(.tg-row) { grid-template-columns: minmax(0, 1fr) auto; }
  .tg-calls .tg-controls { grid-area: 1 / 2; color: var(--el-text-color-secondary); font-size: 12px; }
  .tg-keys .tg-subline > :first-child { flex: none; max-width: 42%; }
  .tg-calls .tg-subline > :nth-child(2) { flex: none; }
  .allowed-ips { max-height: 180px; overflow: auto; overflow-wrap: anywhere; }
  @container (max-width: 480px) {
    .tg-calls :deep(.tg-row) { grid-template-columns: minmax(0, 1fr); }
    .tg-calls .tg-controls { grid-area: auto / 1; justify-content: flex-start; }
  }
</style>
