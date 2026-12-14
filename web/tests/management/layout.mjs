import { createServer } from 'vite'
import vue from '@vitejs/plugin-vue'
import UnoCSS from '@unocss/vite'
import path from 'node:path'
import assert from 'node:assert/strict'
import { chromium } from 'playwright-core'

const alias = ['request', 'btnAuth', 'format'].map(name => ({
  find: '@/utils/' + name, replacement: path.resolve('tests/management/fixture.js')
}))
alias.push({ find: '@', replacement: path.resolve('src') })
const server = await createServer({
  configFile: false, plugins: [vue(), UnoCSS()], resolve: { alias }, logLevel: 'error',
  server: { host: '127.0.0.1', port: 0, open: false }
})
let browser
try {
  await server.listen()
  const root = server.resolvedUrls.local[0] + 'tests/management/index.html#/'
  browser = await chromium.launch({ executablePath: process.env.CHROME_BIN || undefined })
  const page = await browser.newPage({ reducedMotion: 'reduce' })
  page.setDefaultTimeout(12000)
  const errors = []
  page.on('pageerror', error => { console.error(error.message); errors.push(error.message) })
  page.on('console', msg => { if (msg.type() === 'error') console.error(msg.text().slice(0, 250)) })
  const sizes = [320, 375, 480, 585, 1164, 1450, 755]
  const preview = async (name, target) => {
    if (process.env.LAYOUT_PREVIEWS) await target.screenshot({ path: path.join(process.env.LAYOUT_PREVIEWS, name + '.png'), animations: 'disabled' })
  }
  const dialog = page.locator('.el-dialog:visible, .el-drawer:visible').first()
  async function checkDialog(name) {
    await dialog.waitFor()
    await page.evaluate(() => Promise.allSettled(document.getAnimations().filter(a => a.effect.getTiming().iterations !== Infinity).map(a => a.finished)))
    const bad = await dialog.evaluate(el => [el, ...el.querySelectorAll('.el-drawer__body, .el-dialog__body, .el-form, .profile, .mg-detail, .group-list')]
      .filter(item => item.scrollWidth > item.clientWidth + 1).map(item => [item.className, item.scrollWidth, item.clientWidth]))
    await preview(name, dialog)
    assert.deepEqual(bad, [], name)
  }
  async function closeDialog() {
    await page.keyboard.press('Escape')
    await dialog.waitFor({ state: 'hidden' })
  }
  const tabs = { bots: 'Bot 管理', warehouses: '文件仓库', resources: '资源管理', shares: '分享管理', deliveries: '领取记录', interfaces: '上传接口密钥' }
  const publishing = { pending: '待发布', targets: '发布目标', categories: '资源分类', templates: '发布模板', rules: '分发规则', queue: '发布队列', history: '发布记录' }
  for (const [tab, label] of Object.entries({ ...tabs, ...publishing })) {
    const publish = Object.hasOwn(publishing, tab)
    await page.goto(root + (tab === 'bots' ? 'bots' : (publish ? 'publishing#' : 'files#') + tab))
    const list = page.locator('.mg-list[aria-label="' + label + '"]')
    const row = list.locator('.mg-row').first()
    await row.waitFor()
    await page.locator('.el-loading-mask').first().waitFor({ state: 'detached' })
    await page.evaluate(() => document.fonts.ready)
    for (const width of sizes) {
      await page.setViewportSize({ width, height: 805 })
      await page.evaluate(width => {
        const host = document.getElementById('app')
        host.style.width = (width === 755 ? 660 : width > 1000 ? width - 248 : width) + 'px'
        const dark = width !== 1164 && width !== 375
        document.documentElement.classList.toggle('dark', dark)
        document.documentElement.style.setProperty('--el-color-primary', dark ? '#cbcca8' : '#2976da')
        return new Promise(resolve => requestAnimationFrame(() => requestAnimationFrame(resolve)))
      }, width)
      if (process.env.LAYOUT_PREVIEWS && [755, 320, 1164].includes(width)) {
        await page.locator('.mg-page').screenshot({ path: path.join(process.env.LAYOUT_PREVIEWS, tab + '-' + width + '.png'), animations: 'disabled' })
      }
      const issues = await page.evaluate(() => {
        const issues = []
        const root = document.querySelector('.mg-page')
        for (const el of root.querySelectorAll('.mg-list, .mg-filters, .mg-heading, .mg-panel, .mg-row, .mg-row td, .mg-footer, .mg-actions, .local-service')) {
          if (el.scrollWidth > el.clientWidth + 1) issues.push([el.className, el.scrollWidth, el.clientWidth])
        }
        const tabs = root.querySelector('.mg-tabs > .el-tabs__header')
        if (tabs) {
          const top = root.querySelector('.el-tab-pane:not([aria-hidden="true"])').getBoundingClientRect().top
          const gap = top - tabs.getBoundingClientRect().bottom
          if (gap < 8 || gap > 13) issues.push(['标签页间距', gap])
        }
        for (const footer of root.querySelectorAll('.mg-footer')) {
          if (footer.clientHeight > 42) issues.push(['分页空白', footer.clientHeight])
        }
        for (const table of root.querySelectorAll('.mg-table')) {
          const rows = Array.from(table.querySelectorAll('.mg-row'))
          const desktop = table.closest('.mg-list').clientWidth > 560
          const ref = desktop ? table.querySelector('thead tr') : rows[0]
          for (const row of rows) {
            const height = row.getBoundingClientRect().height
            if (height > (desktop ? 47 : 80)) issues.push(['行高', height])
            for (const [i, cell] of Array.from(row.cells).entries()) {
              if (Math.abs(cell.getBoundingClientRect().left - ref.cells[i].getBoundingClientRect().left) > 1) issues.push(['列偏移', i])
            }
          }
        }
        return issues
      })
      if (issues.length) console.log(tab, width, issues.slice(0, 3))
      assert.deepEqual(issues, [], tab + ' ' + width)
    }
    const menu = page.locator('.el-dropdown-menu:visible')
    if (publish) {
      if (tab === 'pending') {
        await row.getByText('编排与发布').click()
        await dialog.getByText('旅行摄影频道', { exact: true }).waitFor()
        await checkDialog('publish-plan')
        assert.equal(await dialog.locator('.route-preview input:checked').count(), 1)
        assert.equal(await dialog.locator('.route-preview input:disabled').count(), 1)
        await dialog.getByRole('button', { name: '预览图 1', exact: true }).click()
        await dialog.getByLabel('发布标题').fill('修改后的合集')
        await dialog.locator('.caption').filter({ hasText: '修改后的合集' }).waitFor()
        await page.setViewportSize({ width: 320, height: 780 })
        await checkDialog('publish-mobile')
        await dialog.getByText('确认发布（1）').click()
        await page.locator('.el-message-box:visible').getByRole('button', { name: '确认发布', exact: true }).click()
        await page.locator('.mg-list[aria-label="发布队列"]').waitFor()
        const request = await page.evaluate(() => window.publishRequest)
        assert.equal(request.method, 'submitTgPublish')
        assert.deepEqual(request.data.targetIds, [10])
        assert.deepEqual(request.data.content.photoIds, [2])
        assert.equal(request.data.content.title, '修改后的合集')
      } else {
        await row.getByText('详情', { exact: true }).click()
        await checkDialog(tab + '-detail')
        await closeDialog()
        if (!['queue', 'history'].includes(tab)) {
          await row.locator('.mg-actions .el-dropdown').click()
          await menu.getByText(tab === 'targets' ? '核验与设置' : '编辑').click()
          await checkDialog(tab + '-edit')
          await page.setViewportSize({ width: 320, height: 780 })
          await checkDialog(tab + '-mobile')
          await closeDialog()
        } else if (tab === 'queue') {
          const box = page.locator('.el-message-box:visible')
          for (const [index, label, data] of [
            [0, '重试', { id: 11, action: 'retry', version: 2 }],
            [1, '确认已发送', { id: 12, action: 'confirm', version: 4, messageId: 521 }],
            [2, '确认未发，重新发送', { id: 13, action: 'resend', version: 7 }],
            [2, '确认已发送', { id: 13, action: 'confirm', version: 7 }]
          ]) {
            await list.locator('.mg-row').nth(index).locator('.mg-actions .el-dropdown').click()
            await menu.getByText(label, { exact: true }).click()
            if (data.messageId) await box.locator('input').fill(String(data.messageId))
            if (index === 2) await box.getByText(/第 2 个视频/).waitFor()
            await box.getByRole('button', { name: data.messageId ? '确认并继续' : label, exact: true }).click()
            await box.waitFor({ state: 'hidden' })
            assert.deepEqual(await page.evaluate(() => window.publishRequest), { method: 'updateTgPublishTask', data })
          }
        }
      }
      console.log(label, sizes.length + ' 个宽度和交互检查通过')
      continue
    }
    if (tab !== 'deliveries') {
      await row.locator('.mg-actions .el-dropdown').click()
      await menu.waitFor()
      assert.ok(await menu.locator('.el-dropdown-menu__item').count() > 0)
      if (tab === 'shares') {
        for (const text of ['复制链接', '编辑分享', '暂停分享', '重置链接', '删除链接']) assert.ok((await menu.innerText()).includes(text))
      }
      await row.locator('.mg-actions .el-dropdown button').press('Escape')
      await menu.waitFor({ state: 'hidden' })
    }
    await row.locator('.mg-actions').getByText('详情', { exact: true }).click()
    await checkDialog(tab + '-detail')
    if (tab === 'shares') {
      assert.equal(await row.locator('.mg-clip').first().innerText(), '冬季旅行摄影入门与实…')
      assert.match(await dialog.innerText(), /冬季旅行摄影入门与实拍课程合集/)
      assert.match(await list.locator('.mg-row').nth(1).innerText(), /1 人领取/)
      assert.equal(await row.locator('.tg-kind').innerText(), '混合')
      assert.ok(!(await row.innerText()).includes('example-'))
    }
    if (tab === 'bots') {
      await dialog.getByRole('tab', { name: /群聊与频道/ }).click()
      await dialog.locator('.group-list li').first().waitFor()
      const group = dialog.locator('.group-list li').last()
      assert.ok(await group.evaluate(el => el.offsetHeight <= 85))
      await group.locator('summary').click()
      await group.locator('.rights-toggle').click()
      await group.locator('.rights-body').waitFor()
      await checkDialog('bot-groups')
    }
    await closeDialog()
    const commands = { bots: '编辑 Bot', warehouses: '编辑仓库', resources: '创建分享', shares: '编辑分享' }
    if (commands[tab]) {
      await row.locator('.mg-actions .el-dropdown').click()
      await menu.getByText(commands[tab], { exact: true }).click()
      await checkDialog(tab + '-edit')
      await closeDialog()
    }
    if (tab === 'warehouses') {
      await list.getByText('2 待审').click()
      await dialog.getByText('上传申请', { exact: true }).waitFor()
      await checkDialog('settings')
      await page.setViewportSize({ width: 320, height: 700 })
      await checkDialog('settings-mobile')
      await closeDialog()
      await page.setViewportSize({ width: 755, height: 805 })
    }
    if (tab === 'resources') {
      await list.getByRole('button', { name: '筛选', exact: true }).click()
      await list.locator('.tg-date-range').waitFor()
      await preview('advanced', list)
      await list.locator('.mg-search input').fill('无结果')
      await list.getByText('没有符合条件的记录').waitFor()
      await list.getByText('重置筛选').click()
      await row.waitFor()
    }
    if (tab === 'interfaces') {
      await list.getByText('创建接口密钥').click()
      await checkDialog('create-key')
      await closeDialog()
      await list.getByText('开发文档').click()
      await checkDialog('guide')
      await closeDialog()
      await page.evaluate(() => { window.emptyInterfaces = true })
      for (const button of await page.locator('.mg-refresh').all()) await button.click()
      await page.getByText('暂无调用记录').waitFor()
      await page.getByText('暂无可用密钥').waitFor()
      await page.locator('.el-loading-mask').first().waitFor({ state: 'detached' })
      await preview('interfaces-empty', page.locator('.mg-page'))
    }
    console.log(label, sizes.length + ' 个宽度和交互检查通过')
  }
  assert.deepEqual(errors, [])
} finally {
  await browser?.close()
  await server.close()
}
