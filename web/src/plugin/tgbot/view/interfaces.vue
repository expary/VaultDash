<template>
  <section class="tg-interface-page">
    <BotEndpoint />
    <FileList
      ref="keyList"
      follow-chats
      class="tg-keys" :columns="keyColumns"
      title="上传接口密钥"
      placeholder="搜索接口名称或编号"
      :request="getActiveKeys"
      :icon="Key"
      empty="暂无可用密钥"
      @change-bot="loadKeyOptions"
    >
      <template #action>
        <el-button :icon="Document" @click="guideOpen = true">开发文档</el-button>
        <el-button type="primary" :icon="Plus" :loading="optionsLoading" @click="openCreate">
          创建接口密钥
        </el-button>
      </template>
      <template #empty>
        <p>脚本上传时，给目标仓库创建密钥并保存一次性显示的明文。</p>
      </template>
      <template #name="{ row, bot }"><ShortName :name="row.name" @click="showKey(row, bot)" /></template>
      <template #warehouse="{ row }"><ChatLabel :group="row.group" :label="row.warehouseName || '仓库 #' + row.warehouseId" /></template>
      <template #ips="{ row }"><span :title="row.allowedIps?.join('、')">{{ row.allowedIps?.length || 0 }} 个 IP</span></template>
      <template #time="{ row }"><time :title="fileDate(row.lastUsedAt)">{{ row.lastUsedAt ? shortDate(row.lastUsedAt) : '尚未调用' }}</time></template>
      <template #actions="{ row, bot }">
        <RecordActions :name="row.name" :disabled="!!pendingKey" @detail="showKey(row, bot)" @command="revokeKey(row)">
          <el-dropdown-item command="revoke"><span class="tg-file-danger">撤销密钥</span></el-dropdown-item>
        </RecordActions>
      </template>
    </FileList>

    <FileList
      ref="callList"
      class="tg-calls" :columns="callColumns"
      title="接口调用记录"
      placeholder="搜索来源 IP 或接口动作"
      :request="getTgUploadCallList"
      :filters="callFilters"
      :icon="Connection"
      empty="暂无调用记录"
      @reset="callFilters.keyId = undefined"
    >
      <template #filters>
        <el-select v-model="callFilters.keyId" clearable placeholder="全部接口" aria-label="按接口筛选">
          <template v-if="selectedKey" #prefix><GroupAvatar :group="selectedKey.group" :size="20" aria-hidden="true" /></template>
          <el-option
            v-for="key in keys"
            :key="key.ID"
            :value="key.ID"
            :label="key.name + ' · ' + (key.warehouseName || '仓库 ' + key.warehouseId)"
          >
            <ChatLabel :group="key.group" :label="key.name + ' · ' + (key.warehouseName || '仓库 ' + key.warehouseId)" />
          </el-option>
        </el-select>
      </template>
      <template #actionName="{ row, bot }">
        <button type="button" class="mg-name" :title="row.action" @click="showCall(row, bot)"><span class="mg-clip">{{ row.action }}</span></button>
      </template>
      <template #keyId="{ row }">#{{ row.keyId }}</template>
      <template #result="{ row }"><span class="mg-status" :data-type="row.success ? 'success' : 'danger'">{{ row.success ? '成功' : '拒绝或失败' }}</span></template>
      <template #time="{ row }"><time :title="fileDate(row.createdAt)">{{ shortDate(row.createdAt) }}</time></template>
      <template #actions="{ row, bot }"><RecordActions :name="'调用 ' + row.ID" @detail="showCall(row, bot)" /></template>
    </FileList>
    <RecordDetail ref="details">
      <template #授权仓库="{ value }"><ChatLabel :group="selected?.group" :label="value" wrap /></template>
      <UploadConnection v-if="detailKind === 'key' && selected" :key="selected.ID" :upload-key="selected" />
    </RecordDetail>
    <UploadGuide v-model="guideOpen" :keys="keys" />

    <el-dialog
      class="mg-dialog" align-center
      append-to-body
      v-model="createDialog"
      title="创建上传接口密钥"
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
          <ChatSelect v-model="form.warehouseId" class="w-full" kind="warehouse" :items="warehouses" placeholder="选择已启用的仓库" :loading="optionsLoading" />
        </el-form-item>
        <el-form-item label="允许调用的 IP 或 CIDR" required>
          <el-input
            v-model="form.allowedIPs"
            type="textarea"
            :rows="3"
            placeholder="203.0.113.8&#10;203.0.113.0/24&#10;127.0.0.1"
          />
          <div class="tg-file-hint mt-1">
            每行一个地址或网段，支持公网、内网 IPv4 / IPv6。填写调用电脑或服务器的出口 IP。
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
      class="mg-dialog" align-center
      append-to-body
      v-model="secretDialog"
      title="请立即保存接口密钥"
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
  import { computed, onMounted, reactive, ref } from 'vue'
  import { ElMessage } from 'element-plus'
  import { Connection, Document, Key, Plus } from '@element-plus/icons-vue'
  import { sha256 } from '@noble/hashes/sha2.js'
  import RecordActions from '@/components/management/record-actions.vue'
  import RecordDetail from '@/components/management/record-detail.vue'
  import ShortName from '@/components/management/short-name.vue'
  import { useDetailRow } from '../utils/chat-display'
  import FileList from '../components/file-list.vue'
  import ChatLabel from '../components/chat-label.vue'
  import ChatSelect from '../components/chat-select.vue'
  import GroupAvatar from '../components/group-avatar.vue'
  import { onChatSync } from '../utils/chat-sync'
  import UploadGuide from '../components/upload-guide.vue'
  import UploadConnection from '../components/upload-connection.vue'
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
    shortDate,
    fileOptions
  } from '../utils/file-library'

  defineOptions({ name: 'TelegramInterfaces' })

  const keyColumns = { name: '接口名称', warehouse: '授权仓库', ips: '允许 IP', time: '最近调用', actions: '操作' }
  const callColumns = { actionName: '接口动作', keyId: '接口编号', result: '调用结果', time: '调用时间', actions: '操作' }
  const details = ref()
  const detailKind = ref('key')
  function showKey(row, bot) {
    detailKind.value = 'key'
    selected.value = row
    details.value.open('接口详情 #' + row.ID, row.name, [
      ['所属 Bot', bot], ['授权仓库', '#' + row.warehouseId + ' ' + (row.warehouseName || '未命名')],
      ['允许 IP', row.allowedIps?.join('\n') || '—', 'wide'], ['最近调用', row.lastUsedAt ? fileDate(row.lastUsedAt) : '尚未调用'], ['创建时间', fileDate(row.createdAt)]
    ])
  }
  function showCall(row, bot) {
    detailKind.value = 'call'
    details.value.open('调用详情 #' + row.ID, row.action, [
      ['所属 Bot', bot], ['接口编号', row.keyId], ['来源 IP', row.address],
      ['调用结果', row.success ? '成功' : '拒绝或失败'], ['调用时间', fileDate(row.createdAt), 'wide']
    ])
  }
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
  const selectedKey = computed(() => keys.value.find(row => row.ID === callFilters.keyId))
  const selected = useDetailRow(keyList)
  onChatSync(() => {
    loadKeyOptions()
    if (createDialog.value) loadWarehouses().catch(() => ElMessage.warning('仓库资料刷新失败'))
  })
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
      ElMessage.warning('请填写接口名称、授权仓库和允许调用的 IP')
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
  .tg-interface-page { display: grid; grid-template-columns: minmax(0, 1fr); gap: var(--mg-inset) }
  .tg-keys { --mg-category: clamp(90px, 17cqi, 210px) }
  .tg-calls { --mg-actions: 52px }
</style>
