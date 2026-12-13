<template>
  <el-dialog v-model="visible" :title="form.id ? '编辑文件仓库' : '绑定私密群组'" width="min(485px, 94vw)" align-center destroy-on-close append-to-body :close-on-click-modal="false" :close-on-press-escape="!saving" :show-close="!saving">
    <el-form :disabled="saving" label-position="top" @submit.prevent="save">
      <el-form-item label="所属 Bot" required>
        <el-select v-model="form.botRecordId" :disabled="!!form.id" placeholder="选择已添加的 Bot" filterable @change="loadGroups">
          <el-option v-for="bot in bots" :key="bot.ID" :label="bot.label" :value="bot.ID" />
        </el-select>
        <span v-if="!bots.length" class="tg-file-hint mt-1">请先在「Bot 管理」中添加 Bot。</span>
      </el-form-item>
      <el-form-item label="私密群组" required>
        <el-select v-model="form.chatId" :loading="loading" :disabled="!form.botRecordId || !!form.id" :placeholder="loading ? '正在加载' : '选择私密群组'" filterable no-data-text="暂无可用的私密群组" @change="suggestName">
          <el-option v-for="group in groups" :key="group.chatId" :label="group.title + ' (' + group.chatId + ')'" :value="group.chatId" />
        </el-select>
        <p v-if="!form.id" class="tg-file-hint mt-1">仅显示 Bot 拥有管理权限的私密群组。找不到群组时，请先在「Bot 详情」中核验。</p>
        <el-button v-if="failed" link type="primary" @click="loadGroups">重新加载群组</el-button>
      </el-form-item>
      <el-form-item label="仓库名称" required><el-input v-model="form.name" maxlength="64" show-word-limit placeholder="为仓库命名" /></el-form-item>
      <el-form-item label="启用仓库"><el-switch v-model="form.enabled" aria-label="启用仓库" /></el-form-item>
      <p class="tg-file-hint">绑定后，需在「Bot 管理」的「文件设置」中指定上传管理员并启用消息接收。</p>
    </el-form>
    <template #footer>
      <el-button :disabled="saving" @click="visible = false">取消</el-button>
      <el-button type="primary" :loading="saving" :disabled="!form.chatId || !form.name.trim()" @click="save">{{ form.id ? '保存修改' : '核验并绑定' }}</el-button>
    </template>
  </el-dialog>
</template>
<script setup>
  import { ref } from 'vue'
  import { ElMessage } from 'element-plus'
  import { getTgBotGroupList } from '../api/tg-bot'
  import { createTgWarehouse, updateTgWarehouse } from '../api/tg-file'

  defineOptions({ name: 'TgWarehouseEditor' })
  const emit = defineEmits(['saved'])
  const form = ref({ name: '' }), bots = ref([]), groups = ref([])
  const visible = ref(false), loading = ref(false), failed = ref(false), saving = ref(false)
  let seq = 0
  function open(options, row) {
    seq++
    failed.value = loading.value = false
    bots.value = options
    groups.value = row ? [{ chatId: row.chatId, title: row.group?.title || row.name }] : []
    form.value = { id: row?.ID, botRecordId: row?.botRecordId || (options.length === 1 ? options[0].ID : undefined), chatId: row?.chatId, name: row?.name || '', enabled: row?.enabled ?? true }
    visible.value = true
    if (!row && form.value.botRecordId) loadGroups()
  }
  async function loadGroups() {
    const current = ++seq
    form.value.chatId = undefined
    form.value.name = ''
    groups.value = []
    loading.value = true
    failed.value = false
    const res = await getTgBotGroupList({ id: form.value.botRecordId }).catch(() => null)
    if (current !== seq) return
    loading.value = false
    if (res?.code !== 0) { failed.value = true; return }
    groups.value = (res.data || []).filter(g => ['group', 'supergroup'].includes(g.type) && g.visibility === 'private' && ['creator','administrator'].includes(g.role))
  }
  function suggestName(id) {
    form.value.name = (groups.value.find(g => g.chatId === id)?.title || '').slice(0,64)
  }
  async function save() {
    if (saving.value || !form.value.chatId || !form.value.name.trim()) return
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
