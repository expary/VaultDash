<template>
  <ManagementPage title="TG 发布管理">
    <el-tabs v-if="tabs.length" v-model="active" class="mg-tabs">
      <el-tab-pane v-for="tab in tabs" :key="tab.key" :name="tab.key" :label="tab.label">
        <component :is="tab.component" v-if="active === tab.key" :key="tab.key" :section="tab.key" :title="tab.label" @navigate="navigate" />
      </el-tab-pane>
    </el-tabs>
    <el-empty v-else description="暂无发布管理权限，请联系管理员分配权限。" />
  </ManagementPage>
</template>

<script setup>
  import { computed, defineAsyncComponent } from 'vue'
  import { useRoute, useRouter } from 'vue-router'
  import { useBtnAuth } from '@/utils/btnAuth'
  import ManagementPage from '@/components/management/management-page.vue'

  defineOptions({ name: 'TelegramPublishing' })
  const route = useRoute()
  const router = useRouter()
  const auth = useBtnAuth()
  const config = defineAsyncComponent(() => import('../components/publish-config.vue'))
  const tasks = defineAsyncComponent(() => import('../components/publish-tasks.vue'))
  const tabs = [
    { key: 'pending', label: '待发布', component: defineAsyncComponent(() => import('../components/publish-pending.vue')) },
    { key: 'targets', label: '发布目标', component: config },
    { key: 'categories', label: '资源分类', component: config },
    { key: 'rules', label: '分发规则', component: config },
    { key: 'templates', label: '发布模板', component: config },
    { key: 'queue', label: '发布队列', component: tasks },
    { key: 'history', label: '发布记录', component: tasks }
  ].filter(tab => auth[tab.key])
  function navigate(key) {
    if (tabs.some(tab => tab.key === key)) router.replace({ query: route.query, hash: '#' + key })
  }
  const active = computed({
    get: () => tabs.find(tab => '#' + tab.key === route.hash)?.key || tabs[0]?.key,
    set: navigate
  })
</script>
