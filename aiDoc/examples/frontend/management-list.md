# 统一管理列表

适用于后台的名称、分类、状态、统计和操作型列表。实现位于 [web/src/components/management](../../../web/src/components/management/)。Bot 管理直接使用这些组件。TG 文件管理在 [FileList](../../../web/src/plugin/tgbot/components/file-list.vue) 中增加了 Bot 选项、分页查询和请求防抖。其他模块从公共组件开始，避免引入 Telegram 依赖。

## 排版基准

| 部位 | 共用规则 |
| --- | --- |
| 页面 | 外层只放一个 `ManagementPage`。桌面内边距 12 px，手机 8 px。平台已显示页名时保留无障碍一级标题。 |
| 标签与区块 | 标签页使用 `mg-tabs`，下方保留约 10 px，相邻列表间距 12 px。每块列表只画一层 1 px 边框，圆角 8 px。 |
| 工具栏 | 输入和按钮高 32 px，间隔 8 px。搜索区占剩余空间。低频筛选收进 `advanced`，筛选生效时保留标记和重置。 |
| 表格 | 表头 33 px，普通行 46 px，表头和所有行共享同一组列宽。分类、状态、统计和操作分列，状态使用有文字的色点。 |
| 名称 | `ShortName` 最多显示前 10 个可见字符，再加省略号。空间不足时继续按列宽截断。头像 28 px。悬停显示原名，点击名称或「详情」查看全文。 |
| 操作 | 右侧使用 `RecordActions`，保留「详情」，其余归入「操作」。无其他动作时自动隐藏菜单。危险项分隔、标色并由业务层确认。 |
| 窄屏 | 列表实际宽度至多 560 px 时切成两行。第一行放名称和操作，第二行放分类、状态和统计。按容器而非窗口宽度计算。 |
| 弹层 | 只读信息用 `RecordDetail`。编辑、设置和目录用 `mg-dialog` 或 `mg-drawer`，设置 `append-to-body`。长文本在详情中换行，底部按钮可见。 |

## 接入示例

`columns` 按顺序声明五个列名，每个键对应一个具名插槽。每行提供稳定的 `ID`。在父页面准备查询、分页、错误处理和当前用户可用的动作。这里用一个设备列表演示结构。

```vue
<template>
  <ManagementPage title="设备管理">
    <ManagementList title="设备管理" :columns="columns" :rows="rows" :total="rows.length"
      :page="1" :page-size="rows.length || 1" :filtered="!!query" :icon="Monitor" empty="暂无设备"
      @search="query = keyword.trim()" @reset="reset" @refresh="emit('refresh')">
      <template #heading><h2>设备管理</h2></template>
      <template #filters><el-input v-model="keyword" class="mg-search" placeholder="输入名称后回车" /></template>
      <template #name="{ row }"><ShortName :name="row.name" @click="show(row)" /></template>
      <template #kind="{ row }"><span class="mg-clip">{{ row.kind }}</span></template>
      <template #status="{ row }"><span class="mg-status" :data-type="row.online ? 'success' : 'info'">{{ row.online ? '在线' : '离线' }}</span></template>
      <template #count="{ row }">{{ row.tasks }} 个任务</template>
      <template #actions="{ row }">
        <RecordActions :name="row.name" @detail="show(row)" @command="emit('edit', row)">
          <el-dropdown-item command="edit">编辑</el-dropdown-item>
        </RecordActions>
      </template>
    </ManagementList>
    <RecordDetail ref="detail" />
  </ManagementPage>
</template>

<script setup>
  import { computed, ref } from 'vue'
  import { Monitor } from '@element-plus/icons-vue'
  import ManagementPage from '@/components/management/management-page.vue'
  import ManagementList from '@/components/management/management-list.vue'
  import RecordActions from '@/components/management/record-actions.vue'
  import RecordDetail from '@/components/management/record-detail.vue'
  import ShortName from '@/components/management/short-name.vue'
  const props = defineProps({ devices: { type: Array, required: true } })
  const emit = defineEmits(['edit', 'refresh'])
  const columns = { name: '设备名称', kind: '类型', status: '状态', count: '任务数', actions: '操作' }
  const keyword = ref(''), query = ref(''), detail = ref()
  const rows = computed(() => props.devices.filter(item => item.name.includes(query.value)))
  function reset() { keyword.value = query.value = '' }
  function show(row) { detail.value.open('设备详情', row.name, [['编号', row.ID], ['类型', row.kind]]) }
</script>
```

服务端分页时传入 `total`、`page`、`page-size`、`loading` 和 `failed`，处理 `page`、`retry`、`refresh`、`search` 和 `reset` 事件。查询条件改变时回到第一页，按请求序号忽略旧响应。名称、状态、统计和按钮都从同一条记录取得。筛选结果、总数和去重由服务端计算，避免仅对当前页处理。

表格需要额外容纳用户 ID 时，可在列表根节点覆盖 `--mg-category`。只有「详情」时可将 `--mg-actions` 设为 52 px。其他布局规格集中维护在公共组件。密集数值报表、树表和需要列排序的页面仍可使用 Element Plus 表格，共用页面边距和操作约定。

## 弹窗与右侧抽屉

[management.scss](../../../web/src/style/management.scss) 由应用入口加载。列表、弹窗、抽屉和操作确认共用主题色、文字色和边框。使用 `append-to-body`，在弹层根节点直接指定类名，避免依赖页面的父级选择器。

| 场景 | 结构和尺寸 |
| --- | --- |
| 确认、取消、删除 | `ElMessageBox` 指定 `customClass: 'mg-message'`，最大宽度 420 px。保留业务确认和危险操作提示。 |
| 只读详情 | [RecordDetail](../../../web/src/components/management/record-detail.vue) 打开居中弹窗。字段列表使用 [RecordFields](../../../web/src/components/management/record-fields.vue)，默认两列，内容宽度不超过 385 px 时单列。地址、长说明和异常信息传入第三项 `'wide'`，占一整行并允许换行。 |
| 短表单、帮助 | `el-dialog` 使用 `class="mg-dialog" align-center`，标准宽度 520 px，长篇文档加 `mg-wide` 为 720 px。手机左右各留 12 px。 |
| 设置、目录、多组资料 | `el-drawer` 使用 `class="mg-drawer" size="var(--mg-drawer-width)"`，标准宽度 560 px。多列目录加 `mg-wide` 为 660 px，窄屏最多占满可用宽度。 |
| 标题、内容、操作 | 常规标题栏高 52 px。正文内边距 16 px，窗口不超过 480 px 时为 12 px。长内容在正文内滚动。提交按钮放在 `#footer` 右侧，次要操作在前，间隔 8 px。 |

摘要使用 `mg-summary`、`mg-summary-main`、`mg-summary-title` 和 `mg-caption`。多组内容用 `mg-tabs`，默认打开用户最常操作的内容。标题只显示一次，名称可编辑时将编辑控件放到资料页签。跨页签保留修改，关闭前按业务需要确认。紧凑列表只收起次要信息，并提供点击查看全文的入口。

```vue
<el-drawer class="mg-drawer" v-model="visible" title="设备设置"
  size="var(--mg-drawer-width)" append-to-body destroy-on-close :close-on-click-modal="false">
  <RecordFields :fields="[['所属分组', group], ['设备状态', status], ['备注', note, 'wide']]" />
  <template #footer>
    <el-button :disabled="saving" @click="visible = false">取消</el-button>
    <el-button type="primary" :loading="saving" @click="save">保存</el-button>
  </template>
</el-drawer>
```

[普通模块模板](../../../server/resource/package/web/view/table.vue.tpl) 与 [插件模板](../../../server/resource/plugin/web/view/view.vue.tpl) 在生成时接入同一套抽屉和确认框样式。生成的富字段使用 `mg-descriptions`，保留树选择、图片、文件和富文本等控件。已有页面需要显式接入。

## 浏览器验收

在 `web/` 安装锁定的依赖后执行 `npm run lint:tgbot` 和 `npm run test:management`。测试读取 `CHROME_BIN` 指向的 Chrome / Chromium，也支持 Playwright 已安装的 Chromium。需要截图时将 `LAYOUT_PREVIEWS` 指向临时目录。测试只加载模拟接口。GitHub CI 在前端构建前运行同一套检查。

1. 通过 [真实组件测试页](../../../web/tests/management/index.html) 加入新路由，在 `fixture.js` 增加脱敏样本，并把页面加入 `layout.mjs`。包括空列表、超长名称、同名记录、数字长 ID 和多种状态。
2. 检查 320、375、480、585、755、1164 和 1450 px 窗口。755 px 窗口预留应用侧栏，实际内容宽度为 660 px。表头和各行同列左边界偏差不超过 1 px，两种主题均无横向溢出。
3. 点开详情和操作菜单，检查键盘关闭、表单、筛选重置、空状态、分页及权限。详情完整显示原文，列表仅显示摘要。新增业务操作时补相应断言。
4. 打开有实际内容的抽屉，检查标题、底部按钮、长字段、列对齐、切换页签、取消与保存。资源目录样本含 11 个文件和 3 个链接，在 755 × 805 px 下默认首屏应完整显示 11 行，320 px 窄屏点名称可展开查看大小和相册。另测空草稿、含文字的草稿及只读状态。
