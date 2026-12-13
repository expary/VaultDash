<template>
  <section class="tg-files text-slate-900 dark:text-slate-100">
    <h1 class="text-xl font-semibold mb-3">TG 文件管理</h1>
    <el-tabs v-if="tabs.length" v-model="activeTab" class="tg-file-tabs">
      <el-tab-pane
        v-for="tab in tabs"
        :key="tab.key"
        :label="tab.label"
        :name="tab.key"
      >
        <component :is="tab.component" v-if="activeTab === tab.key" />
      </el-tab-pane>
    </el-tabs>
    <el-empty
      v-else
      description="暂无可用的文件管理权限，请联系管理员分配权限。"
    />
  </section>
</template>

<script setup>
  import { computed, defineAsyncComponent } from 'vue'
  import { useRoute, useRouter } from 'vue-router'
  import { useBtnAuth } from '@/utils/btnAuth'
  import { FILE_TABS } from '../file-tabs'

  defineOptions({ name: 'TelegramFiles' })

  const route = useRoute()
  const router = useRouter()
  const auth = useBtnAuth()
  const tabs = FILE_TABS.filter((tab) => auth[tab.key]).map((tab) => ({
    ...tab,
    component: defineAsyncComponent(tab.load)
  }))

  // GVA 顶部页签按路由名、query 和 params 区分，使用 hash 让各项共用一个页签。
  const activeTab = computed({
    get() {
      const hash = route.hash === '#uploads' ? '#interfaces' : route.hash
      return (
        tabs.find((tab) => '#' + tab.key === hash)?.key || tabs[0]?.key
      )
    },
    set(key) {
      router.replace({ query: route.query, hash: '#' + key })
    }
  })
</script>

<style scoped>
  .tg-files {
    padding: 24px 20px;
  }

  .tg-file-tabs :deep(.el-tab-pane) {
    padding-top: 16px;
  }

  .tg-file-tabs :deep(.el-tabs__nav-wrap::after) {
    height: 1px;
    background: var(--el-border-color);
  }

  @media (max-width: 720px) {
    .tg-files {
      padding: 16px 5px;
    }

    .tg-file-tabs :deep(.el-tabs__item) {
      padding-inline: 9px;
    }
  }
</style>
