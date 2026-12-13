<template>
  <FileList
    ref="list"
    title="上传任务"
    description="单文件上限 2000 MB，按 16 MiB 分片传输。中断后可重新选择原文件续传。"
    placeholder="搜索合集标题或请求编号"
    :request="getTgUploadTaskList"
    :states="UPLOAD_STATES"
    :filters="filters"
    :icon="UploadFilled"
    empty="还没有上传任务"
  >
    <template #action>
      <el-button
        type="primary"
        :icon="UploadFilled"
        :disabled="!enabledWarehouses.length"
        @click="openCreate"
        >上传文件</el-button
      >
    </template>
    <template #filters>
      <el-select
        v-model="filters.warehouseId"
        clearable
        placeholder="全部仓库"
        aria-label="仓库筛选"
      >
        <el-option
          v-for="warehouse in warehouses"
          :key="warehouse.ID"
          :label="warehouse.name"
          :value="warehouse.ID"
        />
      </el-select>
    </template>
    <template #empty>
      <p>请先在「文件仓库」中绑定并启用仓库，再开始上传。</p>
    </template>
    <template #default="{ row, bot }">
      <div class="tg-identity">
        <div class="tg-icon">
          <el-icon><UploadFilled /></el-icon>
        </div>
        <div class="min-w-0">
          <span class="tg-label" :title="row.title">{{
            row.title || '上传任务 ' + row.ID
          }}</span>
          <div class="tg-muted truncate" :title="bot">
            {{ bot }} · {{ row.warehouseName || '仓库 ' + row.warehouseId }}
          </div>
          <div class="tg-muted truncate" :title="row.requestId">
            任务 #{{ row.ID }} · {{ row.fileCount }} 个文件 ·
            {{ fileSize(row.totalSize) }}
          </div>
        </div>
      </div>
      <div class="tg-meta upload-progress">
        <div class="flex items-center justify-between gap-2">
          <el-tag size="small" :type="uploadTag(row.status)">{{
            UPLOAD_STATES[row.status] || row.status
          }}</el-tag>
          <span class="tg-muted"
            >{{ fileSize(row.received) }} / {{ fileSize(row.totalSize) }}</span
          >
        </div>
        <el-progress
          :percentage="progressPercent(row)"
          :status="progressStatus(row.status)"
          :stroke-width="7"
          :show-text="false"
        />
        <div class="tg-muted">
          已入库 {{ row.sentFiles }} / {{ row.fileCount }} 个文件
        </div>
        <p v-if="row.lastError" class="tg-file-danger mt-1">
          {{ row.lastError }}
        </p>
        <a
          v-if="row.shareUrl"
          class="upload-share"
          :href="row.shareUrl"
          target="_blank"
          rel="noopener noreferrer"
          >打开分享链接</a
        >
      </div>
      <div class="tg-moment">
        创建时间
        <div class="tg-muted">{{ fileDate(row.createdAt) }}</div>
        <div class="tg-muted">更新于 {{ fileDate(row.updatedAt) }}</div>
      </div>
      <div class="tg-controls">
        <el-button link type="primary" @click="showDetail(row)">详情</el-button>
        <el-button
          v-if="row.status === 'receiving'"
          link
          type="primary"
          :disabled="busy"
          @click="openResume(row)"
          >续传</el-button
        >
        <el-button
          v-if="row.status === 'failed' || row.status === 'uncertain'"
          link
          type="primary"
          :loading="pendingID === row.ID"
          :disabled="busy"
          @click="retryTask(row)"
          >重试</el-button
        >
        <el-button
          v-if="canCancel(row.status)"
          link
          type="danger"
          :loading="pendingID === row.ID"
          :disabled="busy && activeTaskID !== row.ID"
          @click="cancelTask(row)"
          >取消</el-button
        >
      </div>
    </template>
  </FileList>

  <el-dialog
    v-model="dialogVisible"
    :title="resumeTarget ? '续传任务 #' + resumeTarget.ID : '上传原文件'"
    width="min(680px, 94vw)"
    :close-on-click-modal="false"
    :close-on-press-escape="!busy"
    :show-close="!busy"
    @closed="resetDialog"
  >
    <div class="upload-form">
      <el-alert
        v-if="!resumeTarget"
        type="info"
        :closable="false"
        show-icon
        title="文件会以原始文档发送到 Telegram。全部入库后自动建立合集，可按设置创建分享链接。"
      />
      <el-alert
        v-else
        type="warning"
        :closable="false"
        show-icon
        title="请重新选择此任务的全部原文件。系统核对文件名、大小和 SHA-256 后，从服务端确认的偏移续传。"
      />

      <el-form v-if="!resumeTarget && !activeTaskID" label-position="top">
        <el-form-item label="目标仓库" required>
          <el-select
            v-model="form.warehouseId"
            class="w-full"
            filterable
            placeholder="选择已启用的仓库"
          >
            <el-option
              v-for="warehouse in enabledWarehouses"
              :key="warehouse.ID"
              :label="warehouse.name + ' · Bot ' + warehouse.botRecordId"
              :value="warehouse.ID"
            />
          </el-select>
        </el-form-item>
        <el-form-item label="合集标题">
          <el-input
            v-model="form.title"
            maxlength="128"
            show-word-limit
            placeholder="留空时使用第一个文件名"
          />
        </el-form-item>
        <el-checkbox v-model="form.autoShare"
          >上传完成后自动创建分享链接</el-checkbox
        >
        <p class="tg-muted">自动分享需要开启 Bot 接收。仅上传入库时可取消勾选，保留原有 Webhook。</p>
      </el-form>

      <div class="file-picker">
        <input
          ref="fileInput"
          type="file"
          multiple
          :disabled="busy"
          @change="selectFiles"
        />
        <span class="tg-muted">{{
          selectedFiles.length
            ? '已选择 ' +
              selectedFiles.length +
              ' 个文件，共 ' +
              fileSize(selectedTotal)
            : '请保持原文件可访问。中断后重新选择相同文件即可续传。'
        }}</span>
      </div>

      <div v-if="selectedFiles.length" class="selected-files">
        <div
          v-for="(item, index) in selectedFiles"
          :key="index"
          class="selected-file"
        >
          <div class="min-w-0">
            <div class="truncate" :title="item.file.name">
              {{ item.file.name }}
            </div>
            <div class="tg-muted">
              {{ fileSize(item.file.size)
              }}<span v-if="item.sha256">
                · SHA-256 {{ item.sha256.slice(0, 16) }}…</span
              >
            </div>
          </div>
          <el-tag
            size="small"
            :type="
              item.state === 'done'
                ? 'success'
                : item.state === 'error'
                ? 'danger'
                : item.state === 'hashing' || item.state === 'uploading'
                ? 'primary'
                : 'info'
            "
            >{{ item.message || '待处理' }}</el-tag
          >
          <el-progress
            v-if="item.state === 'hashing' || item.state === 'uploading'"
            class="file-progress"
            :percentage="filePercent(item)"
            :show-text="false"
            :stroke-width="5"
          />
        </div>
      </div>
      <el-alert
        v-if="dialogError"
        type="error"
        :closable="false"
        show-icon
        :title="dialogError"
      />
      <div v-if="activeTaskID" class="tg-muted">
        服务端任务编号 {{ activeTaskID }}。续传从服务端已确认的字节偏移开始。
      </div>
    </div>
    <template #footer>
      <el-button :disabled="busy" @click="dialogVisible = false"
        >关闭</el-button
      >
      <el-button
        v-if="activeTaskID"
        type="primary"
        :loading="busy"
        :disabled="busy || !selectedFiles.length"
        @click="resumeActive"
        >继续传输</el-button
      >
      <el-button
        v-else
        type="primary"
        :loading="busy"
        :disabled="busy || !selectedFiles.length || !form.warehouseId"
        @click="startUpload"
        >{{ resumeTarget ? '核对并续传' : '开始上传' }}</el-button
      >
    </template>
  </el-dialog>

  <el-drawer
    v-model="detailVisible"
    title="上传任务详情"
    size="min(620px, 94vw)"
    destroy-on-close
  >
    <div v-if="detail" class="detail-content">
      <el-descriptions :column="1" border>
        <el-descriptions-item label="任务编号">{{
          detail.ID
        }}</el-descriptions-item>
        <el-descriptions-item label="状态"
          ><el-tag :type="uploadTag(detail.status)">{{
            UPLOAD_STATES[detail.status] || detail.status
          }}</el-tag></el-descriptions-item
        >
        <el-descriptions-item label="目标仓库"
          >{{ detail.warehouseName }} · Bot
          {{ detail.botRecordId }}</el-descriptions-item
        >
        <el-descriptions-item label="传输进度"
          >{{ fileSize(detail.received) }} /
          {{ fileSize(detail.totalSize) }}</el-descriptions-item
        >
        <el-descriptions-item label="Telegram 入库"
          >{{ detail.sentFiles }} /
          {{ detail.fileCount }} 个文件</el-descriptions-item
        >
        <el-descriptions-item label="请求编号">{{
          detail.requestId
        }}</el-descriptions-item>
        <el-descriptions-item v-if="detail.shareUrl" label="分享链接"
          ><a
            :href="detail.shareUrl"
            target="_blank"
            rel="noopener noreferrer"
            >{{ detail.shareUrl }}</a
          ></el-descriptions-item
        >
        <el-descriptions-item v-if="detail.lastError" label="最近错误"
          ><span class="tg-file-danger">{{
            detail.lastError
          }}</span></el-descriptions-item
        >
      </el-descriptions>
      <h3 class="font-semibold mt-5 mb-2">文件进度</h3>
      <ul class="detail-files">
        <li v-for="item in detail.files || []" :key="item.position">
          <div class="min-w-0">
            <div class="truncate" :title="item.fileName">
              {{ item.position }}. {{ item.fileName }}
            </div>
            <div class="tg-muted">
              {{ fileSize(item.received) }} / {{ fileSize(item.fileSize) }}
            </div>
          </div>
          <el-tag
            size="small"
            :type="item.received === item.fileSize ? 'success' : 'info'"
            >{{ item.received === item.fileSize ? '已传完' : '可续传' }}</el-tag
          >
        </li>
      </ul>
      <div class="flex justify-end mt-4">
        <el-button :loading="detailLoading" @click="refreshDetail"
          >刷新详情</el-button
        >
      </div>
    </div>
    <el-empty v-else-if="!detailLoading" description="无法读取任务详情" />
  </el-drawer>
</template>

<script setup>
  import { computed, onBeforeUnmount, onMounted, reactive, ref } from 'vue'
  import { ElMessage } from 'element-plus'
  import { UploadFilled } from '@element-plus/icons-vue'
  import { sha256 } from '@noble/hashes/sha2.js'
  import FileList from '../components/file-list.vue'
  import { getTgWarehouseList } from '../api/tg-file'
  import {
    cancelTgUploadTask,
    completeTgUploadTask,
    createTgUploadTask,
    getTgUploadTask,
    getTgUploadTaskList,
    retryTgUploadTask,
    uploadTgFileChunk
  } from '../api/tg-upload'
  import {
    confirmFileAction,
    fileDate,
    fileOptions,
    fileSize
  } from '../utils/file-library'

  defineOptions({ name: 'TelegramUploads' })

  const MAX_FILE_SIZE = 2000 * 1024 * 1024
  const CHUNK_SIZE = 16 * 1024 * 1024
  const HASH_CHUNK_SIZE = 4 * 1024 * 1024
  const UPLOAD_STATES = {
    receiving: '等待续传',
    queued: '等待入库',
    sending: 'Telegram 入库中',
    failed: '处理失败',
    uncertain: '等待核对',
    success: '已完成',
    cancelled: '已取消'
  }

  const list = ref()
  const warehouses = ref([])
  const enabledWarehouses = computed(() =>
    warehouses.value.filter((warehouse) => warehouse.enabled)
  )
  const filters = reactive({ warehouseId: undefined })
  const dialogVisible = ref(false)
  const detailVisible = ref(false)
  const detailLoading = ref(false)
  const detail = ref()
  const detailID = ref(0)
  const selectedFiles = ref([])
  const resumeTarget = ref()
  const activeTaskID = ref(0)
  const dialogError = ref('')
  const busy = ref(false)
  const pendingID = ref(0)
  const controller = ref()
  const activePromise = ref()
  const requestID = ref('')
  const form = reactive({ warehouseId: undefined, title: '', autoShare: true })
  const selectedTotal = computed(() =>
    selectedFiles.value.reduce((sum, item) => sum + item.file.size, 0)
  )

  const uploadTag = (status) =>
    ({
      receiving: 'warning',
      queued: 'info',
      sending: 'primary',
      failed: 'danger',
      uncertain: 'warning',
      success: 'success',
      cancelled: 'info'
    }[status] || 'info')
  const progressStatus = (status) =>
    ({ failed: 'exception', uncertain: 'exception', success: 'success' }[
      status
    ])
  const progressPercent = (row) =>
    row.totalSize > 0
      ? Math.min(100, Math.floor((row.received * 100) / row.totalSize))
      : 0
  const filePercent = (item) =>
    item.file.size
      ? Math.min(100, Math.floor(((item.received || 0) * 100) / item.file.size))
      : 0
  const canCancel = (status) =>
    ['receiving', 'queued', 'failed', 'uncertain'].includes(status)

  function checkResponse(response, message) {
    if (!response || response.code !== 0)
      throw new Error(response?.msg || message)
    return response.data
  }

  async function loadWarehouses() {
    try {
      warehouses.value = await fileOptions(
        getTgWarehouseList,
        {},
        (warehouse) => ({
          ID: warehouse.ID,
          name: warehouse.name,
          botRecordId: warehouse.botRecordId,
          enabled: warehouse.enabled
        })
      )
    } catch {
      warehouses.value = []
      ElMessage.error('仓库列表加载失败，请刷新后重试')
    }
  }

  function openCreate() {
    resumeTarget.value = undefined
    activeTaskID.value = 0
    requestID.value = ''
    dialogError.value = ''
    form.warehouseId = filters.warehouseId || enabledWarehouses.value[0]?.ID
    form.title = ''
    form.autoShare = true
    selectedFiles.value = []
    dialogVisible.value = true
  }

  function openResume(row) {
    resumeTarget.value = row
    activeTaskID.value = row.ID
    requestID.value = ''
    dialogError.value = ''
    selectedFiles.value = []
    dialogVisible.value = true
  }

  function selectFiles(event) {
    selectedFiles.value = Array.from(event.target.files || []).map((file) => ({
      file,
      sha256: '',
      state: 'waiting',
      message: '待校验',
      received: 0
    }))
    dialogError.value = ''
    if (!activeTaskID.value) requestID.value = ''
    event.target.value = ''
  }

  function validateFiles(items) {
    if (!items.length) throw new Error('请先选择文件')
    if (items.length > 1000) throw new Error('一次最多可上传 1000 个文件')
    for (const item of items) {
      const name = item.file.name
      if (
        !name ||
        name === '.' ||
        name === '..' ||
        /[/\\\r\n]/.test(name) ||
        name.includes('\u0000') ||
        new TextEncoder().encode(name).length > 255
      ) {
        throw new Error('文件名不符合要求：' + (name || '空文件名'))
      }
      if (!Number.isSafeInteger(item.file.size) || item.file.size <= 0)
        throw new Error('文件大小无效：' + name)
      if (item.file.size > MAX_FILE_SIZE)
        throw new Error('单文件超过 2000 MB 上限：' + name)
    }
  }

  async function hashFile(item, index) {
    item.state = 'hashing'
    item.message =
      '计算校验值 ' + (index + 1) + ' / ' + selectedFiles.value.length
    const hasher = sha256.create()
    try {
      for (let offset = 0; offset < item.file.size; offset += HASH_CHUNK_SIZE) {
        const bytes = new Uint8Array(
          await item.file
            .slice(offset, Math.min(offset + HASH_CHUNK_SIZE, item.file.size))
            .arrayBuffer()
        )
        hasher.update(bytes)
        item.received = Math.min(offset + bytes.length, item.file.size)
        await new Promise((resolve) => setTimeout(resolve, 0))
      }
      item.sha256 = Array.from(hasher.digest(), (byte) =>
        byte.toString(16).padStart(2, '0')
      ).join('')
      item.received = 0
      item.state = 'waiting'
      item.message = '校验完成'
    } finally {
      hasher.destroy()
    }
  }

  async function prepareFiles() {
    validateFiles(selectedFiles.value)
    for (let index = 0; index < selectedFiles.value.length; index++) {
      const item = selectedFiles.value[index]
      if (!item.sha256) await hashFile(item, index)
    }
  }

  function newRequestID() {
    if (globalThis.crypto?.randomUUID)
      return globalThis.crypto.randomUUID().replaceAll('-', '')
    const bytes = globalThis.crypto.getRandomValues(new Uint8Array(24))
    return Array.from(bytes, (byte) => byte.toString(16).padStart(2, '0')).join(
      ''
    )
  }

  function manifestItems() {
    return selectedFiles.value.map(({ file, sha256: digest }) => ({
      fileName: file.name,
      fileSize: file.size,
      sha256: digest
    }))
  }

  async function startUpload() {
    if (busy.value) return
    busy.value = true
    dialogError.value = ''
    try {
      await prepareFiles()
      const data = checkResponse(
        await createTgUploadTask({
          warehouseId: form.warehouseId,
          requestId: requestID.value || (requestID.value = newRequestID()),
          title: form.title.trim(),
          autoShare: form.autoShare,
          items: manifestItems()
        }),
        '创建上传任务失败'
      )
      activeTaskID.value = data.ID
      await transferTask(data.ID, data)
    } catch (error) {
      dialogError.value = error?.message || '上传任务创建失败，请检查网络后重试'
      selectedFiles.value.forEach((item) => {
        if (item.state !== 'done') {
          item.state = 'error'
          item.message = '待续传'
        }
      })
    } finally {
      busy.value = false
      list.value?.load(true)
    }
  }

  async function resumeActive() {
    if (!activeTaskID.value || busy.value) return
    busy.value = true
    dialogError.value = ''
    try {
      await prepareFiles()
      await transferTask(activeTaskID.value)
    } catch (error) {
      dialogError.value = error?.message || '续传失败，请重新检查文件和网络'
    } finally {
      busy.value = false
      list.value?.load(true)
    }
  }

  function fileSignature(fileName, fileSize, digest) {
    return [fileName, fileSize, String(digest).toLowerCase()].join('\u0000')
  }

  async function transferTask(id, initial) {
    const task =
      initial ||
      checkResponse(await getTgUploadTask({ id }), '读取上传任务失败')
    if (task.status !== 'receiving')
      throw new Error(
        '任务状态为「' +
          (UPLOAD_STATES[task.status] || task.status) +
          '」，当前不能继续传输'
      )
    const remoteFiles = (task.files || [])
      .slice()
      .sort((a, b) => a.position - b.position)
    if (remoteFiles.length !== selectedFiles.value.length)
      throw new Error('所选文件数量与任务清单不一致')
    const matches = new Map()
    for (const local of selectedFiles.value) {
      const signature = fileSignature(
        local.file.name,
        local.file.size,
        local.sha256
      )
      if (!matches.has(signature)) matches.set(signature, [])
      matches.get(signature).push(local)
    }
    const orderedFiles = []
    for (const remote of remoteFiles) {
      const signature = fileSignature(
        remote.fileName,
        remote.fileSize,
        remote.sha256
      )
      const candidates = matches.get(signature)
      if (!candidates?.length)
        throw new Error('未找到与任务匹配的文件：' + remote.fileName)
      orderedFiles.push({ remote, local: candidates.shift() })
    }
    if (Array.from(matches.values()).some((items) => items.length))
      throw new Error('所选文件与任务清单不一致')

    controller.value = new AbortController()
    activePromise.value = (async () => {
      for (const { remote, local } of orderedFiles) {
        let offset = remote.received
        local.received = offset
        local.state = offset === local.file.size ? 'done' : 'uploading'
        local.message =
          offset === local.file.size ? '已传完' : '续传自 ' + fileSize(offset)
        while (offset < local.file.size) {
          if (controller.value.signal.aborted)
            throw new DOMException('上传已取消', 'AbortError')
          const end = Math.min(offset + CHUNK_SIZE, local.file.size)
          const chunk = local.file.slice(offset, end)
          const result = checkResponse(
            await uploadTgFileChunk(
              { id, position: remote.position, offset },
              chunk,
              controller.value.signal
            ),
            '分片上传失败'
          )
          if (Number(result) !== end)
            throw new Error(
              '服务端确认偏移异常，预期 ' + end + '，实际 ' + result
            )
          offset = end
          local.received = offset
          local.message = fileSize(offset) + ' / ' + fileSize(local.file.size)
          list.value?.load(true)
        }
        local.state = 'done'
        local.message = '已传完'
      }
      if (controller.value.signal.aborted)
        throw new DOMException('上传已取消', 'AbortError')
      checkResponse(await completeTgUploadTask({ id }), '提交入库失败')
      ElMessage.success('文件已上传，任务 #' + id + ' 已排队入库')
      activeTaskID.value = 0
      dialogVisible.value = false
      await list.value?.load(true)
    })()
    try {
      await activePromise.value
    } finally {
      controller.value = undefined
      activePromise.value = undefined
    }
  }

  async function retryTask(row) {
    if (pendingID.value || busy.value) return
    const confirm = row.status === 'uncertain'
    if (
      confirm &&
      !(await confirmFileAction(
        '核对后重试',
        'Telegram 可能已经收到部分文件。请先检查目标仓库，再确认重试。若仓库中已有相同文件，重试可能产生重复消息。',
        '确认重试'
      ))
    )
      return
    pendingID.value = row.ID
    try {
      checkResponse(
        await retryTgUploadTask({ id: row.ID, confirm }),
        '重试任务失败'
      )
      ElMessage.success('任务已重新排队')
      await list.value?.load(true)
    } catch (error) {
      ElMessage.error(error?.message || '重试失败')
    } finally {
      pendingID.value = 0
    }
  }

  async function cancelTask(row) {
    if (pendingID.value || (busy.value && activeTaskID.value !== row.ID)) return
    if (
      !(await confirmFileAction(
        '取消上传任务',
        '取消任务 #' + row.ID + '，并删除服务器上的未完成分片吗？',
        '取消任务'
      ))
    )
      return
    pendingID.value = row.ID
    try {
      if (activeTaskID.value === row.ID && controller.value) {
        controller.value.abort()
        if (activePromise.value) await activePromise.value.catch(() => {})
      }
      checkResponse(await cancelTgUploadTask({ id: row.ID }), '取消任务失败')
      if (activeTaskID.value === row.ID) {
        activeTaskID.value = 0
        dialogVisible.value = false
      }
      ElMessage.success('上传任务已取消')
      await list.value?.load(true)
    } catch (error) {
      ElMessage.error(error?.message || '取消失败')
    } finally {
      pendingID.value = 0
    }
  }

  async function showDetail(row) {
    detailID.value = row.ID
    detail.value = undefined
    detailVisible.value = true
    await refreshDetail()
  }

  async function refreshDetail() {
    if (!detailID.value) return
    detailLoading.value = true
    try {
      detail.value = checkResponse(
        await getTgUploadTask({ id: detailID.value }),
        '读取任务详情失败'
      )
    } catch (error) {
      detail.value = undefined
      ElMessage.error(error?.message || '读取任务详情失败')
    } finally {
      detailLoading.value = false
    }
  }

  function resetDialog() {
    if (busy.value) return
    resumeTarget.value = undefined
    activeTaskID.value = 0
    selectedFiles.value = []
    dialogError.value = ''
    requestID.value = ''
  }

  let refreshTimer
  onMounted(() => {
    loadWarehouses()
    refreshTimer = setInterval(() => {
      if (
        (list.value?.rows || []).some((row) =>
          ['queued', 'sending'].includes(row.status)
        )
      )
        list.value?.load(true)
    }, 5000)
  })
  onBeforeUnmount(() => {
    clearInterval(refreshTimer)
    controller.value?.abort()
  })
</script>

<style scoped>
  .upload-progress {
    display: grid;
    gap: 6px;
    min-width: 190px;
  }
  .upload-share {
    font-size: 12px;
    color: var(--el-color-primary);
    overflow-wrap: anywhere;
  }
  .upload-form {
    display: grid;
    gap: 16px;
  }
  .file-picker {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 12px;
  }
  .file-picker input {
    max-width: 100%;
    font-size: 13px;
  }
  .selected-files,
  .detail-files {
    display: grid;
    gap: 8px;
    max-height: 250px;
    overflow: auto;
    padding: 0;
    margin: 0;
    list-style: none;
  }
  .selected-file,
  .detail-files li {
    display: grid;
    grid-template-columns: minmax(0, 1fr) auto;
    align-items: center;
    gap: 7px 12px;
    padding: 10px 12px;
    border: 1px solid var(--el-border-color-lighter);
    border-radius: 8px;
  }
  .file-progress {
    grid-column: 1/-1;
  }
  .detail-content {
    display: grid;
    gap: 4px;
  }
  @media (max-width: 700px) {
    .upload-progress {
      grid-column: 1/-1;
    }
  }
</style>
