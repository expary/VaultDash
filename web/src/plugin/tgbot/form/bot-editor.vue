<template>
  <el-dialog
    v-model="visible"
    :title="editing ? '编辑 Bot' : '添加 Bot'"
    width="min(480px, 92vw)"
    align-center
    destroy-on-close
    append-to-body
    :close-on-click-modal="false"
    :close-on-press-escape="!saving"
    :show-close="!saving"
    @closed="reset"
  >
    <el-form
      ref="formRef"
      label-position="top"
      :model="form"
      :disabled="saving"
      autocomplete="off"
      @submit.prevent="submit"
    >
      <el-form-item
        :label="editing ? '更换 Bot Token' : 'Bot Token'"
        prop="token"
        :required="!editing"
        :rules="{ validator: validateToken, trigger: 'blur' }"
      >
        <!-- A bot token is independent of the user's VaultDash login. -->
        <el-input
          v-model="form.token"
          id="telegram-bot-token"
          type="text"
          autocomplete="off"
          autocorrect="off"
          autocapitalize="none"
          spellcheck="false"
          data-1p-ignore="true"
          data-lpignore="true"
          data-bwignore="true"
          :class="{ 'token-masked': !tokenVisible, 'token-filled': form.token }"
          :placeholder="
            editing ? '留空保留原 Token' : '粘贴 BotFather 提供的 Token'
          "
          @input="
            (value) => {
              if (!value) tokenVisible = false
            }
          "
          @copy="guardToken"
          @cut="guardToken"
          @dragstart="guardToken"
        >
          <template #suffix>
            <button
              v-if="form.token"
              type="button"
              class="token-toggle"
              :disabled="saving"
              :aria-label="tokenVisible ? '隐藏 Token' : '显示 Token'"
              @mousedown.prevent
              @click="tokenVisible = !tokenVisible"
            >
              <el-icon :size="16"
                ><Hide v-if="tokenVisible" /><View v-else
              /></el-icon>
            </button>
          </template>
        </el-input>
        <div v-if="!tokenError" class="hint">
          <span v-if="botId"
            >Bot ID <b>{{ botId }}</b> · </span
          >{{ editing ? '更换 Token 后会暂停文件管理，需重新核验并启用。' : '加密保存，保存后无法查看原文' }}
        </div>
      </el-form-item>
      <el-form-item label="本地别名" prop="name" :rules="textRule">
        <el-input
          v-model="form.name"
          placeholder="可选，保存后自动获取 Telegram 名称"
          maxlength="64"
          show-word-limit
        />
      </el-form-item>
      <el-form-item label="备注" prop="note" :rules="textRule">
        <el-input
          v-model="form.note"
          type="textarea"
          resize="none"
          :rows="3"
          maxlength="300"
          show-word-limit
          placeholder="可选，记录用途或所属项目"
        />
      </el-form-item>
      <BotEndpoint v-if="editing" :id="form.id" :disabled="!!form.token" @changed="emit('saved',true)" />
      <p v-if="insecure" class="insecure">
        <el-icon><Warning /></el-icon>当前页面使用 HTTP，建议通过 HTTPS 录入真实
        Token。
      </p>
      <p v-if="error" class="form-error" role="alert">{{ error }}</p>
    </el-form>
    <template #footer>
      <el-button :disabled="saving" @click="visible = false">取消</el-button>
      <el-button type="primary" :loading="saving" @click="submit">{{
        editing ? '保存修改' : '保存 Bot'
      }}</el-button>
    </template>
  </el-dialog>
</template>

<script setup>
  import { computed, reactive, ref } from 'vue'
  import { ElMessage } from 'element-plus'
  import { Hide, View } from '@element-plus/icons-vue'
  import { createTgBot, updateTgBot, getTgBotPublicKey } from '../api/tg-bot'
  import BotEndpoint from '../components/bot-endpoint.vue'
  import { sealToken } from '../utils/seal-token'

  defineOptions({ name: 'BotEditor' })
  const emit = defineEmits(['saved'])
  const visible = ref(false)
  const saving = ref(false)
  const error = ref('')
  const tokenError = ref(false)
  const tokenVisible = ref(false)
  const formRef = ref()
  const insecure = !window.isSecureContext
  const form = reactive({ id: 0, botId: '', name: '', token: '', note: '' })
  const editing = computed(() => Boolean(form.id))
  const TOKEN_PATTERN = /^([1-9][0-9]{0,19}):[A-Za-z0-9_-]{20,128}$/
  const botId = computed(
    () => form.token.trim().match(TOKEN_PATTERN)?.[1] || form.botId
  )
  const textRule = {
    trigger: 'blur',
    validator: (_, value, done) =>
      /[0-9]+:[A-Za-z0-9_-]{20,}/.test(value)
        ? done(new Error('请将 Token 填入专用输入框'))
        : done()
  }
  function validateToken(_, value, done) {
    const token = value.trim()
    let message = ''
    if (!token && !editing.value) message = '请填写 Bot Token'
    else if (token && !TOKEN_PATTERN.test(token))
      message = '格式不正确，请粘贴完整的 Bot Token'
    else if (editing.value && botId.value !== form.botId)
      message = '新 Token 属于另一个 Bot，请单独添加'
    tokenError.value = Boolean(message)
    done(message ? new Error(message) : undefined)
  }
  function guardToken(event) {
    if (!tokenVisible.value) event.preventDefault()
  }
  function reset() {
    Object.assign(form, { id: 0, botId: '', name: '', note: '', token: '' })
    error.value = ''
    tokenError.value = false
    tokenVisible.value = false
  }
  function open(row) {
    reset()
    if (row)
      Object.assign(form, {
        id: row.ID,
        botId: row.botId,
        name: row.name === 'Bot ' + row.botId ? '' : row.name,
        note: row.note
      })
    visible.value = true
  }
  async function submit() {
    if (saving.value) return
    tokenVisible.value = false
    saving.value = true
    error.value = ''
    try {
      if (!(await formRef.value.validate().catch(() => false))) return
      // 只发送可编辑字段，未更换 Token 时省略密文。
      const data = { name: form.name.trim(), note: form.note.trim() }
      const token = form.token.trim()
      if (token) {
        const key = await getTgBotPublicKey()
        if (key.code !== 0) {
          error.value = key.msg || '无法获取加密公钥'
          return
        }
        data.sealedToken = sealToken(token, key.data)
      }
      const res = editing.value
        ? await updateTgBot({ id: form.id, ...data })
        : await createTgBot(data)
      if (res.code !== 0) {
        error.value = res.msg
        return
      }
      form.token = ''
      ElMessage.success(editing.value ? '修改已保存' : 'Bot 已暂存')
      visible.value = false
      emit('saved', editing.value)
    } catch {
      error.value = '保存失败，请检查网络或刷新页面后重试。'
    } finally {
      saving.value = false
    }
  }
  defineExpose({ open })
</script>

<style scoped>
  .token-masked :deep(input:not(:placeholder-shown)) {
    -webkit-text-security: disc;
  }
  @supports not (-webkit-text-security: disc) {
    .token-masked :deep(input:not(:placeholder-shown)) {
      color: transparent;
      caret-color: var(--el-text-color-primary);
    }
    .token-masked.token-filled :deep(.el-input__wrapper::before) {
      content: '••••••••';
      position: absolute;
      pointer-events: none;
      color: var(--el-text-color-primary);
    }
  }
  .token-toggle {
    display: inline-flex;
    align-items: center;
    justify-content: center;
    padding: 4px;
    background: transparent;
    border: none;
    cursor: pointer;
    color: var(--el-text-color-secondary);
  }
  .token-toggle:hover,
  .token-toggle:focus-visible {
    color: var(--el-color-primary);
  }
  .hint {
    font-size: 12px;
    line-height: 18px;
    margin-top: 7px;
    color: var(--el-text-color-secondary);
  }
  .hint b {
    font-family: monospace;
    font-weight: 500;
  }
  .insecure,
  .form-error {
    display: flex;
    gap: 6px;
    font-size: 12px;
    line-height: 1.6;
    align-items: baseline;
    margin-top: 12px;
  }
  .insecure {
    color: var(--el-text-color-regular);
  }
  .insecure .el-icon {
    color: var(--el-color-warning);
  }
  .form-error {
    color: var(--el-color-danger);
  }
</style>
