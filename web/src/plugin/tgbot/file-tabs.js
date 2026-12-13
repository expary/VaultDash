// 标签键与服务端 GVA 按钮权限一致，保留原页面名称供旧书签和历史页签跳转。
export const FILE_TABS = [
  {
    key: 'warehouses',
    label: '文件仓库',
    name: 'TelegramWarehouses',
    load: () => import('./view/warehouses.vue')
  },
  {
    key: 'resources',
    label: '资源管理',
    name: 'TelegramResources',
    load: () => import('./view/resources.vue')
  },
  {
    key: 'shares',
    label: '分享管理',
    name: 'TelegramShares',
    load: () => import('./view/shares.vue')
  },
  {
    key: 'deliveries',
    label: '领取记录',
    name: 'TelegramDeliveries',
    load: () => import('./view/deliveries.vue')
  },
  {
    key: 'uploads', label: '上传任务', name: 'TelegramUploads', load: () => import('./view/uploads.vue')
  },
  {
    key: 'interfaces', label: '接口管理', name: 'TelegramInterfaces', load: () => import('./view/interfaces.vue')
  }
]

export const fileRedirects = FILE_TABS.map(({ key, name }) => ({
  name,
  path: '/layout/telegram/' + key,
  meta: { closeTab: true },
  redirect: { path: '/layout/telegram/files', hash: '#' + key }
}))
