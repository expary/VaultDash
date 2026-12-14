<template>
  <el-dialog class="mg-dialog" v-model="visible" :title="form.id ? '编辑文件仓库' : '绑定私密群组'" align-center destroy-on-close append-to-body :close-on-click-modal="false" :close-on-press-escape="!saving" :show-close="!saving">
    <el-form :disabled="saving" label-position="top" @submit.prevent="save">
      <el-form-item label="所属 Bot" required>
        <el-select v-model="form.botRecordId" :disabled="!!form.id" placeholder="选择未占用的 Bot" filterable @change="loadGroups">
          <el-option v-for="bot in bots" :key="bot.ID" :label="bot.label" :value="bot.ID" :disabled="bot.occupied">
            <div class="flex items-center justify-between gap-3">
              <span class="truncate">{{ bot.label }}</span>
              <el-tag v-if="bot.occupied" size="small" type="warning">已占用</el-tag>
            </div>
          </el-option>
        </el-select>
        <span v-if="!bots.length" class="tg-file-hint mt-1">请先在「Bot 管理」中添加 Bot。</span>
        <span v-else-if="!form.id && !availableBots.length" class="tg-file-hint mt-1">所有 Bot 均已占用，请先解绑原仓库或添加其他 Bot。</span>
      </el-form-item>
      <el-form-item label="私密群组" required>
        <ChatSelect v-model="form.chatId" :items="groups" :loading="loading" :disabled="!form.botRecordId || !!form.id" :placeholder="loading ? '正在加载' : '选择私密群组'" no-data-text="暂无可用的私密群组" @change="suggestName" />
        <p v-if="!form.id" class="tg-file-hint mt-1">仅显示 Bot 拥有管理权限的私密群组。找不到群组时，请先在「Bot 详情」中核验。</p>
        <el-button v-if="failed" link type="primary" @click="loadGroups">重新加载群组</el-button>
      </el-form-item>
      <el-form-item label="仓库名称" required><el-input v-model="form.name" maxlength="64" show-word-limit placeholder="为仓库命名" /></el-form-item>
      <el-form-item label="启用仓库"><el-switch v-model="form.enabled" aria-label="启用仓库" /></el-form-item>
      <p class="tg-file-hint">绑定后，在仓库列表的「操作 → 接收设置」中开启 Bot、审批上传申请或复制免审加入命令。</p>
    </el-form>
    <template #footer>
      <el-button :disabled="saving" @click="visible = false">取消</el-button>
      <el-button type="primary" :loading="saving" :disabled="!canSave" @click="save">{{ form.id ? '保存修改' : '核验并绑定' }}</el-button>
    </template>
  </el-dialog>
</template>
<script setup>
  import { computed, ref } from 'vue'
  import { ElMessage } from 'element-plus'
  import { getTgBotGroupList } from '../api/tg-bot'
  import { createTgWarehouse, updateTgWarehouse } from '../api/tg-file'
  import ChatSelect from '../components/chat-select.vue'
  import { onChatSync } from '../utils/chat-sync'

  defineOptions({ name: 'TgWarehouseEditor' })
  const emit = defineEmits(['saved'])
  const form = ref({ name: '' }), bots = ref([]), groups = ref([])
  const visible = ref(false), loading = ref(false), failed = ref(false), saving = ref(false)
  const availableBots = computed(() => bots.value.filter(bot => !bot.occupied))
  const canSave = computed(() => !!(form.value.chatId && form.value.name.trim() &&
    (form.value.id || availableBots.value.some(bot => bot.ID === form.value.botRecordId))))
  let seq = 0
  function open(options, row) {
    seq++
    failed.value = loading.value = false
    bots.value = options
    groups.value = row ? [row.group || { chatId: row.chatId, title: row.name }] : []
    form.value = { id: row?.ID, botRecordId: row?.botRecordId || (availableBots.value.length === 1 ? availableBots.value[0].ID : undefined), chatId: row?.chatId, name: row?.name || '', enabled: row?.enabled ?? true }
    visible.value = true
    if (!row && form.value.botRecordId) loadGroups()
  }
  onChatSync(id => {
    if (visible.value && id === form.value.botRecordId) loadGroups(true)
  })
  async function loadGroups(refresh = false) {
    const current = ++seq
    if (refresh !== true) {
      form.value.chatId = undefined
      form.value.name = ''
      groups.value = []
    }
    loading.value = true
    failed.value = false
    const res = await getTgBotGroupList({ id: form.value.botRecordId }).catch(() => null)
    if (current !== seq) return
    loading.value = false
    if (res?.code !== 0) { failed.value = true; return }
    if (form.value.id) {
      groups.value = [res.data?.find(g => g.chatId === form.value.chatId) || { chatId: form.value.chatId, title: '待核验' }]
      return
    }
    groups.value = (res.data || []).filter(g => ['group', 'supergroup'].includes(g.type) && g.visibility === 'private' && ['creator','administrator'].includes(g.role))
    if (!groups.value.some(g => g.chatId === form.value.chatId)) form.value.chatId = undefined
  }
  function suggestName(id) {
    form.value.name = (groups.value.find(g => g.chatId === id)?.title || '').slice(0,64)
  }
  async function save() {
    if (saving.value || !canSave.value) return
    saving.value = true
    try {
      const write = form.value.id ? updateTgWarehouse : createTgWarehouse
      const res = await write({ ...form.value, name: form.value.name.trim() }).catch(() => null)
      if (res?.code !== 0) return
      ElMessage.success(form.value.id ? '仓库已更新' : '私密群组已绑定')
      visible.value = false
      emit('saved')
    } finally { saving.value = false }
  }
  defineExpose({ open })
</script>
