<template>
  <ManagementPage title="TG 文件管理" class="tg-files">
    <el-tabs v-if="tabs.length" v-model="activeTab" class="mg-tabs">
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
  </ManagementPage>
</template>

<script setup>
  import { computed, defineAsyncComponent } from 'vue'
  import { useRoute, useRouter } from 'vue-router'
  import { useBtnAuth } from '@/utils/btnAuth'
  import ManagementPage from '@/components/management/management-page.vue'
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
