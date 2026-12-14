<template>
  <el-form-item label="发放方式">
    <el-select v-model="policy.mode" aria-label="发放方式">
      <el-option v-for="(label, key) in SEND_MODES" :key="key" :label="label" :value="key" />
    </el-select>
  </el-form-item>
  <el-form-item label="领取次数上限">
    <el-input-number v-model="policy.maxClaims" :min="0" :max="1000000" :precision="0" :value-on-clear="0" controls-position="right" />
    <span class="policy-hint inline-hint">0 为不限，1 为一次性</span>
  </el-form-item>
  <el-form-item v-if="defaults" label="默认有效期（小时）">
    <el-input-number v-model="policy.expireHours" :min="0" :max="87600" :precision="0" :value-on-clear="0" controls-position="right" />
    <span class="policy-hint inline-hint">0 为永久有效</span>
  </el-form-item>
  <el-form-item v-else label="到期时间">
    <el-date-picker v-model="policy.expiresAt" type="datetime" placeholder="留空永久有效" clearable />
  </el-form-item>
  <el-form-item label="领取前需加入的群组或频道">
    <el-input v-model.trim="policy.requiredChatId" clearable maxlength="20" placeholder="可选，填写 Telegram 群组或频道 ID" />
    <span class="policy-hint">Bot 需能核验成员身份。请勿填写私密文件仓库。</span>
  </el-form-item>
  <el-form-item label="内容保护">
    <el-switch v-model="policy.protect" aria-label="限制转发和保存" />
    <span class="policy-hint inline-hint">限制在 Telegram 内转发和保存</span>
  </el-form-item>
</template>
<script setup>
  import { SEND_MODES } from '../utils/file-library'
  defineOptions({ name: 'TgSharePolicy' })
  defineProps({ defaults: Boolean })
  const policy = defineModel({ type: Object, required: true })
</script>
<style scoped>
  .policy-hint { color:var(--el-text-color-regular);font-size:12px;line-height:1.6;margin-top:4px }
  .inline-hint { margin: 0 0 0 12px }
  @media (max-width: 360px) {
    .el-input-number + .inline-hint { margin: 4px 0 0; width: 100% }
  }
</style>
