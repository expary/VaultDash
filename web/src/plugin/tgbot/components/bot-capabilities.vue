<template>
  <dl class="capabilities">
    <div v-for="field in fields" :key="field.label" class="capability">
      <dt>
        {{ field.label }}
        <el-tooltip
          v-if="field.hint"
          :content="field.hint"
          placement="top"
          :show-after="200"
        >
          <el-icon tabindex="0" :aria-label="field.hint"
            ><QuestionFilled
          /></el-icon>
        </el-tooltip>
      </dt>
      <dd>
        <el-tag
          :type="
            field.value === true ? 'success' : field.error ? 'danger' : 'info'
          "
          round
          effect="light"
          disable-transitions
        >
          <el-icon aria-hidden="true">
            <component
              :is="
                field.value == null
                  ? InfoFilled
                  : field.value
                  ? CircleCheckFilled
                  : CircleCloseFilled
              "
            />
          </el-icon>
          {{
            field.value == null
              ? field.pending || '待确认'
              : field.value
              ? field.yes
              : field.no
          }}
        </el-tag>
      </dd>
    </div>
  </dl>
</template>

<script setup>
  import { computed } from 'vue'
  import {
    CircleCheckFilled,
    CircleCloseFilled,
    InfoFilled,
    QuestionFilled
  } from '@element-plus/icons-vue'

  defineOptions({ name: 'BotCapabilities' })
  const props = defineProps({ bot: { type: Object, required: true } })
  const fields = computed(() => {
    const b = props.bot
    const token = b.checking
      ? null
      : { available: true, invalid: false }[b.status]
    return [
      {
        label: 'Token 有效性',
        value: token,
        yes: '有效',
        no: '无效',
        error: token === false,
        pending: b.checking ? '检测中' : '待确认'
      },
      { label: '加入群组', value: b.canJoinGroups, yes: '允许', no: '不允许' },
      {
        label: '群组隐私模式',
        value: b.groupPrivacy,
        yes: '已开启',
        no: '已关闭',
        hint: '开启后，普通成员身份的 Bot 只能接收特定群消息。'
      },
      {
        label: '内联模式',
        value: b.supportsInlineQueries,
        yes: '支持',
        no: '不支持'
      },
      {
        label: '主 Mini App',
        value: b.hasMainWebApp,
        yes: '已配置',
        no: '未配置',
        hint: '仅表示 Bot 主页是否配置主 Mini App，其他小程序入口不在此列。'
      },
      {
        label: '商业账号',
        value: b.canConnectToBusiness,
        yes: '支持',
        no: '不支持',
        hint: '表示能否连接 Telegram 商业账号。'
      }
    ]
  })
</script>

<style scoped>
  .capabilities {
    display: grid;
    grid-template-columns: repeat(2, minmax(0, 1fr));
    gap: 0 22px;
    margin: 0;
  }
  .capability,
  dt,
  .el-tag :deep(.el-tag__content) {
    display: flex;
    align-items: center;
    gap: 5px;
  }
  .capability {
    justify-content: space-between;
    padding: 11px 0;
    font-size: 13px;
    border-bottom: 1px solid var(--el-border-color-lighter);
  }
  dt {
    color: var(--el-text-color-regular);
  }
  dt .el-icon {
    cursor: help;
    color: var(--el-text-color-secondary);
  }
  dd {
    margin: 0;
  }
  .el-tag {
    border: none;
    padding: 0 9px;
  }
  @media (max-width: 490px) {
    .capabilities {
      grid-template-columns: 1fr;
    }
    .capability {
      padding: 8px 0;
    }
  }
</style>
