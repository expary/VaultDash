import { createServer } from 'vite'
import vue from '@vitejs/plugin-vue'
import UnoCSS from '@unocss/vite'
import path from 'node:path'
import { readFile } from 'node:fs/promises'
import assert from 'node:assert/strict'
import { chromium } from 'playwright-core'
import { createTempCache } from '../../vitePlugin/tempCache.js'
import { scheduleError, dailyPosts, scheduleDescription } from '../../src/plugin/tgbot/utils/publish-schedule.js'

assert.equal(scheduleError([{ time: '09:00', count: 2 }, { time: '17:30', count: 3 }]), '')
assert.equal(dailyPosts([{ time: '09:00', count: 2 }, { time: '17:30', count: 3 }]), 5)
assert.equal(scheduleDescription([{ time: '09:00', count: 2 }]), '09:00 发 2 帖')
assert.match(scheduleError([{ time: '09:00', count: 1 }, { time: '09:00', count: 2 }]), /重复/)
assert.match(scheduleError([{ time: '24:00', count: 1 }]), /北京时间/)
assert.match(scheduleError([{ time: '09:00', count: 0 }]), /1 至 1000/)
assert.match(scheduleError(Array(25).fill({ time: '00:00', count: 1 })), /24 个发布时间/)

const alias = ['request', 'btnAuth', 'format'].map(name => ({
  find: '@/utils/' + name, replacement: path.resolve('tests/management/fixture.js')
}))
alias.push({ find: '@', replacement: path.resolve('src') })
const server = await createServer({
  cacheDir: createTempCache(),
  configFile: false, plugins: [vue(), UnoCSS()], resolve: { alias }, logLevel: 'error',
  server: { host: '127.0.0.1', port: 0, open: false }
})
let browser
try {
  await server.listen()
  const root = server.resolvedUrls.local[0] + 'tests/management/index.html#/'
  browser = await chromium.launch({ executablePath: process.env.CHROME_BIN || undefined })
  const context = await browser.newContext({ reducedMotion: 'reduce' })
  const page = await context.newPage()
  page.setDefaultTimeout(12000)
  page.setDefaultNavigationTimeout(60000)
  const errors = []
  page.on('pageerror', error => { console.error(error.message); errors.push(error.message) })
  page.on('console', msg => { if (msg.type() === 'error') console.error(msg.text().slice(0, 250)) })
  const sizes = [320, 375, 480, 585, 1164, 1450, 755]
  const preview = async (name, target) => {
    if (process.env.LAYOUT_PREVIEWS) await target.screenshot({ path: path.join(process.env.LAYOUT_PREVIEWS, name + '.png'), animations: 'disabled' })
  }
  const dialog = page.locator('.el-dialog:visible, .el-drawer:visible').first()
  async function checkDialog(name, verifySizes = false) {
    await dialog.waitFor()
    await page.evaluate(() => Promise.allSettled(document.getAnimations().filter(a => a.effect.getTiming().iterations !== Infinity).map(a => a.finished)))
    const initial = page.viewportSize()
    const widths = verifySizes ? sizes : [initial.width]
    for (const width of widths) {
      const height = verifySizes && width === 320 ? 568 : initial.height
      await page.setViewportSize({ width, height })
      await page.evaluate(width => {
        const dark = ![375, 1164].includes(width)
        document.documentElement.classList.toggle('dark', dark)
        document.documentElement.style.setProperty('--el-color-primary', dark ? '#cbcca8' : '#2976da')
        return new Promise(resolve => requestAnimationFrame(() => requestAnimationFrame(resolve)))
      }, width)
      await dialog.evaluate(el => Promise.allSettled(el.getAnimations().map(a => a.finished)))
      const bad = await dialog.evaluate(el => {
        const failures = []
        const box = el.getBoundingClientRect()
        if (box.left < -1 || box.right > innerWidth + 1 || box.top < -1 || box.bottom > innerHeight + 1) failures.push(['弹层越界', box.toJSON()])
        const head = el.querySelector('.el-drawer__header, .el-dialog__header')
        if (head.offsetHeight !== 52) failures.push(['标题栏', head.offsetHeight])
        const foot = el.querySelector('.el-drawer__footer, .el-dialog__footer')
        if (foot && foot.getBoundingClientRect().bottom > innerHeight + 1) failures.push(['操作栏越界'])
        for (const item of [el, ...el.querySelectorAll('.el-drawer__body, .el-dialog__body, .el-form, .profile, .mg-detail, .mg-fields, .group-list, .mg-summary, .file-grid, .share-row, .mg-tabs > .el-tabs__content')]) {
          if (item.scrollWidth > item.clientWidth + 1) failures.push([item.className, item.scrollWidth, item.clientWidth])
        }
        const header = el.querySelector('.file-header')
        if (header && header.offsetWidth) {
          const columns = Array.from(header.children).filter(c => c.offsetWidth)
          for (const row of el.querySelectorAll('li .file-grid')) {
            const cells = Array.from(row.children).filter(c => c.offsetWidth)
            if (cells.length !== columns.length || cells.some((c, i) => Math.abs(c.getBoundingClientRect().left - columns[i].getBoundingClientRect().left) > 1)) failures.push(['目录列偏移'])
          }
        }
        return failures
      })
      assert.deepEqual(bad, [], name + ' ' + width)
      if (width === initial.width || [320, 1164].includes(width)) await preview(name + (width === initial.width ? '' : '-' + width), dialog)
    }
  }
  async function closeDialog() {
    await page.keyboard.press('Escape')
    await dialog.waitFor({ state: 'hidden' })
  }
  async function checkAvatars(container, expected = 1) {
    const photos = container.locator('.chat-avatar img')
    await photos.first().waitFor()
    assert.equal(await photos.count(), expected)
    assert.ok(await photos.evaluateAll(images => images.every(img => img.naturalWidth > 0 && img.src.startsWith('data:image/jpeg;base64,'))))
  }
  async function checkChatOptions(list, row) {
    await page.setViewportSize({ width: 1164, height: 960 })
    await list.getByText('新增发布目标').click()
    await dialog.locator('.el-select').first().click()
    await page.locator('.el-select-dropdown__item:visible').first().click()
    const select = dialog.locator('.chat-select')
    await select.click()
    const option = page.locator('.chat-option:visible')
    await option.first().locator('.chat-avatar svg').waitFor()
    await checkAvatars(option.filter({ hasText: '旅行摄影频道' }))
    await preview('chat-options', page)
    await page.setViewportSize({ width: 320, height: 700 })
    await select.locator('input').fill('-1001234567890')
    await option.filter({ hasText: '旅行摄影交流群' }).waitFor({ state: 'hidden' })
    await preview('chat-options-mobile', page)
    assert.equal(await option.count(), 1)
    assert.ok(await option.locator('.chat-choice-info').evaluate(el => el.scrollWidth <= el.clientWidth))
    await option.click()
    await checkAvatars(select)
    const oldPhoto = await select.locator('img').getAttribute('src')
    await page.evaluate(() => window.changeChannel('海岸摄影频道'))
    // 另一标签页打开同一个 Bot 的群聊列表，模拟同步后保留当前选择并刷新名称与头像。
    const bots = await context.newPage()
    await bots.goto(root + 'bots')
    await bots.locator('.mg-row .mg-name').first().click()
    await bots.getByRole('tab', { name: /群聊与频道/ }).click()
    await row.getByText('海岸摄影频道').waitFor()
    await select.getByText(/海岸摄影频道/).waitFor()
    assert.notEqual(await select.locator('img').getAttribute('src'), oldPhoto)
    assert.equal(await row.locator('.mg-name img').getAttribute('src'), await select.locator('img').getAttribute('src'))
    await dialog.getByRole('button', { name: '取消', exact: true }).click()
    await dialog.waitFor({ state: 'hidden' })
    await row.locator('.mg-name').click()
    await checkAvatars(dialog, 2)
    await page.evaluate(() => window.changeChannel('新名称频道', true))
    const group = bots.locator('.group-list li').filter({ hasText: '旅行摄影频道' })
    await group.locator('summary').click()
    await group.getByText('重新核验').click()
    await dialog.getByText('新名称频道', { exact: true }).waitFor()
    await dialog.locator('h3 .chat-avatar svg').waitFor()
    await row.locator('.mg-name .chat-avatar svg').waitFor()
    await page.evaluate(() => window.changeChannel('海岸摄影频道'))
    await bots.getByRole('button', { name: '同步列表', exact: true }).click()
    await dialog.getByText('海岸摄影频道', { exact: true }).waitFor()
    await checkAvatars(dialog, 2)
    await bots.close()
    await closeDialog()
  }
  const tabs = { bots: 'Bot 管理', warehouses: '文件仓库', resources: '资源管理', shares: '分享管理', deliveries: '领取记录', interfaces: '上传接口密钥' }
  const publishing = { pending: '待发布', targets: '发布目标', categories: '资源分类', templates: '发布模板', rules: '分发规则', queue: '发布队列', history: '发布记录' }
  for (const [tab, label] of Object.entries(process.env.MANAGEMENT_INTERFACES_ONLY ? { interfaces: tabs.interfaces } : process.env.MANAGEMENT_BATCH_ONLY ? {} : { ...tabs, ...publishing })) {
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
    if (['targets', 'rules', 'queue', 'history', 'interfaces', 'warehouses'].includes(tab)) {
      await checkAvatars(row, tab === 'targets' ? 2 : 1)
    }
    if (publish) {
      if (tab === 'pending') {
        await page.getByRole('button', { name: '如何分发' }).click()
        await checkDialog('publish-guide', true)
        await closeDialog()
        await row.getByText('编排与发布').click()
        await dialog.getByText('旅行摄影频道', { exact: true }).waitFor()
        await dialog.locator('.route-preview .album img').nth(1).waitFor()
        await checkDialog('publish-plan', true)
        await checkAvatars(dialog.locator('.route-preview').first(), 2)
        assert.ok(await dialog.locator('.route-preview .album img').evaluateAll(images => images.every(img => img.naturalWidth > 0)))
        assert.equal(await dialog.locator('.route-preview input:checked').count(), 1)
        assert.equal(await dialog.locator('.route-preview input:disabled').count(), 1)
        await dialog.getByRole('button', { name: '图片 1 不发', exact: true }).click()
        await dialog.getByLabel('发布标题').fill('修改后的合集')
        await dialog.locator('.caption').filter({ hasText: '修改后的合集' }).waitFor()
        await page.setViewportSize({ width: 320, height: 780 })
        await checkDialog('publish-mobile')
        await dialog.getByText('确认发布（1）').click()
        await checkAvatars(page.locator('.el-message-box:visible'))
        await preview('publish-confirm-mobile', page.locator('.el-message-box:visible'))
        await page.locator('.el-message-box:visible').getByRole('button', { name: '确认发布', exact: true }).click()
        await page.locator('.mg-list[aria-label="发布队列"]').waitFor()
        const request = await page.evaluate(() => window.publishRequest)
        assert.equal(request.method, 'submitTgPublish')
        assert.deepEqual(request.data.targetIds, [10])
        assert.deepEqual(request.data.content.targetIds, request.data.targetIds)
        assert.deepEqual(request.data.content.photoIds, [2])
        assert.equal(request.data.content.title, '修改后的合集')
        await page.goto(root + 'publishing#pending')
        await row.getByText('编排与发布').click()
        await dialog.getByPlaceholder('立即发布或选择时间').click()
        const calendar = page.locator('.publish-date:visible')
        await calendar.waitFor()
        await calendar.evaluate(el => Promise.allSettled(el.getAnimations().map(a => a.finished)))
        const bounds = await calendar.boundingBox()
        assert.ok(bounds.x >= 0 && bounds.x + bounds.width <= page.viewportSize().width)
        await calendar.locator('.el-date-picker__next-btn button').first().click()
        await calendar.locator('td.available').filter({ hasText: /^12$/ }).first().click()
        await calendar.locator('.el-picker-panel__footer button').last().click()
        await dialog.getByText('定时发布（1）').click()
        await page.locator('.el-message-box:visible').getByRole('button', { name: '确认发布', exact: true }).click()
        await page.locator('.mg-list[aria-label="发布队列"]').waitFor()
        const scheduled = await page.evaluate(() => window.publishRequest)
        assert.equal(scheduled.method, 'submitTgPublish')
        assert.ok(Date.parse(scheduled.data.scheduledAt) > Date.now())
        await page.goto(root + 'publishing#pending')
        await page.setViewportSize({ width: 755, height: 805 })
        const channel = dialog.getByText('旅行摄影频道', { exact: true })
        const selected = dialog.locator('.route-preview input:checked')
        const publishPhotos = list.locator('.mg-row').nth(1).getByText('编排与发布')
        await publishPhotos.click()
        await channel.waitFor()
        assert.equal(await selected.count(), 0)
        assert.equal(await dialog.locator('.route-preview input:disabled').count(), 0)
        assert.equal(await dialog.getByText('不发视频').count(), 0)
        await dialog.getByText('评论私发', { exact: true }).click()
        await dialog.getByLabel('评论关键词').fill('资料')
        await dialog.getByText(/评论私发 · 关键词「资料」/).waitFor()
        await dialog.getByText('评论私发仅支持已绑定讨论组的频道').waitFor()
        assert.equal(await dialog.getByRole('button', { name: '图片 1 回复' }).count(), 0)
        assert.equal(await page.evaluate(() => window.previewContent.commentKeyword), '资料')
        await dialog.getByText('评论私发', { exact: true }).click()
        await dialog.getByText('首图发主帖，其余回复').waitFor()
        await channel.click()
        await dialog.getByText(/请勿重复投递同一讨论组/).waitFor()
        assert.equal(await dialog.locator('.route-preview input:disabled').count(), 1)
        const caption = '海岛日记\n清晨的海岸，傍晚的松林。更多照片见评论区。'
        await dialog.getByLabel('主帖文案').fill(caption)
        await dialog.getByText('首图发主帖，其余回复').click()
        await dialog.locator('.route-preview summary').filter({ hasText: '2 张图片' }).waitFor()
        assert.equal(await selected.count(), 1)
        assert.equal(await dialog.locator('.route-preview .caption').innerText(), caption)
        await checkDialog('publish-direct', true)
        await dialog.getByRole('button', { name: '图片 2 主帖' }).click()
        await dialog.getByRole('button', { name: '图片 1 回复' }).click()
        await dialog.getByText('仅保存编排').click()
        await dialog.waitFor({ state: 'hidden' })
        const draft = await page.evaluate(() => window.publishRequest)
        assert.equal(draft.method, 'saveTgPublishSelection')
        assert.deepEqual(draft.data.content, await page.evaluate(() => window.previewContent))
        assert.deepEqual(draft.data.content.targetIds, [10])
        assert.deepEqual(draft.data.content.photoIds, [2])
        assert.deepEqual(draft.data.content.replyPhotoIds, [3, 1])
        assert.deepEqual(draft.data.content.videoIds, [])
        assert.equal(draft.data.content.caption, caption)
        assert.equal(draft.data.content.direct, true)
        await publishPhotos.click()
        await selected.waitFor({ state: 'attached' })
        await dialog.getByText('按分发规则', { exact: true }).click()
        await dialog.getByText(/先选择资源分类/).waitFor()
        await dialog.getByText('直接选目标', { exact: true }).click()
        await channel.waitFor()
        assert.equal(await selected.count(), 0)
        await channel.click()
        await dialog.getByText('只发主帖，清空回复').click()
        await dialog.getByText('只发图文主帖，无回复').waitFor()
        await dialog.getByText('图片全放主帖').click()
        await dialog.getByLabel('主帖文案').fill('海岛日记')
        await dialog.getByText('确认发布（1）').click()
        await page.locator('.el-message-box:visible').getByRole('button', { name: '确认发布', exact: true }).click()
        await page.locator('.mg-list[aria-label="发布队列"]').waitFor()
        const direct = await page.evaluate(() => window.publishRequest)
        assert.equal(direct.method, 'submitTgPublish')
        assert.deepEqual(direct.data.content, await page.evaluate(() => window.previewContent))
        assert.deepEqual(direct.data.targetIds, [10])
        assert.deepEqual(direct.data.content.targetIds, direct.data.targetIds)
        assert.deepEqual(direct.data.content.photoIds, [1, 2, 3])
        assert.deepEqual(direct.data.content.replyPhotoIds, [])
        assert.deepEqual(direct.data.content.videoIds, [])
        assert.equal(direct.data.content.caption, '海岛日记')
        await page.goto(root + 'publishing#pending')
        await list.locator('.mg-row').nth(2).getByText('编排与发布').click()
        await channel.waitFor()
        assert.equal(await selected.count(), 0)
        await closeDialog()
        await list.locator('.mg-row').nth(3).getByText('编排与发布').click()
        const mixed = dialog.locator('.route-preview').first()
        const summary = mixed.locator('summary').filter({ hasText: '1 组相册、1 条单发' })
        await summary.waitFor()
        const batches = mixed.locator('.reply-batch')
        assert.equal(await batches.count(), 0)
        await summary.click()
        await batches.first().waitFor()
        assert.equal(await batches.count(), 2)
        assert.match(await batches.first().innerText(), /第 1 次回复 · 相册.*视频 #2 松林.mp4.*图片 #3 晚霞/s)
        assert.match(await batches.last().innerText(), /第 2 次回复 · 单发.*视频 #4 星夜.mp4/s)
        await checkDialog('publish-mixed', true)
        await dialog.getByRole('button', { name: '图片 3 不发' }).click()
        await mixed.locator('summary').filter({ hasText: '2 条单发' }).waitFor()
        await closeDialog()
      } else {
        await row.getByText('详情', { exact: true }).click()
        await checkDialog(tab + '-detail', true)
        if (['targets', 'rules', 'queue', 'history'].includes(tab)) await checkAvatars(dialog, tab === 'rules' ? 1 : 2)
        assert.equal(await dialog.locator('.post-links a').count(), 0)
        if (tab === 'targets') assert.match(await dialog.innerText(), /目标编号\s*10/)
        if (tab === 'rules') {
          assert.match(await row.innerText(), /每日 5 帖/)
          assert.match(await list.locator('.mg-row').nth(1).innerText(), /立即发布/)
          assert.match(await dialog.innerText(), /北京时间.*09:00 发 2 帖、17:30 发 3 帖/)
        }
        await closeDialog()
        if (tab === 'history') {
          await list.locator('.mg-row').nth(2).getByText('详情', { exact: true }).click()
          await checkDialog('publish-receipt', true)
          assert.equal(await dialog.getByRole('link', { name: '打开主帖' }).getAttribute('href'), 'https://t.me/c/1234567890/521')
          assert.equal(await dialog.getByRole('link', { name: '打开讨论组原帖' }).getAttribute('href'), 'https://t.me/c/9876543210/707')
          await closeDialog()
        }
        if (!['queue', 'history'].includes(tab)) {
          await row.locator('.mg-actions .el-dropdown').click()
          await menu.getByText(tab === 'targets' ? '核验与设置' : '编辑').click()
          await checkDialog(tab + '-edit', true)
          if (['targets', 'rules'].includes(tab)) await checkAvatars(dialog.locator('.chat-select'))
          if (tab === 'rules') {
            assert.equal(await dialog.getByLabel('发布时间 1').inputValue(), '09:00')
            assert.equal(await dialog.getByLabel('主帖数 1').inputValue(), '2')
            assert.equal(await dialog.getByLabel('发布时间 2').inputValue(), '17:30')
            assert.match(await dialog.locator('.schedule').innerText(), /每天最多 5 个主帖/)
            assert.match(await dialog.locator('.schedule').innerText(), /视频上限为 0 时回复全部所选视频/)
            assert.match(await dialog.locator('.schedule').innerText(), /不占主帖数/)
            await dialog.getByText(/订阅全部分类/).click()
            await dialog.getByText(/未分类的合集不会匹配/).waitFor()
          }
          await page.setViewportSize({ width: 320, height: 780 })
          await checkDialog(tab + '-mobile')
          if (tab === 'rules') {
            const save = dialog.getByRole('button', { name: '保存', exact: true })
            await dialog.getByText('添加时间').click()
            assert.ok(await save.isDisabled())
            const time = dialog.getByLabel('发布时间 3')
            const setTime = async value => {
              // 空时段打开时会先填入当前时间，等面板就绪后再输入。
              const panel = page.locator('.el-time-panel:visible')
              await time.click()
              await panel.waitFor()
              await time.fill(value)
              await time.press('Enter')
              await time.blur()
              await panel.waitFor({ state: 'hidden' })
              assert.equal(await time.inputValue(), value)
            }
            await setTime('09:00')
            await dialog.getByRole('alert').filter({ hasText: /重复/ }).waitFor()
            assert.ok(await save.isDisabled())
            await setTime('12:30')
            await dialog.getByLabel('主帖数 3').fill('4')
            await dialog.getByLabel('主帖数 3').blur()
            await dialog.getByText('每天最多 9 个主帖').waitFor()
            await dialog.getByLabel('移除时间 2').click()
            await save.click()
            const confirmation = page.locator('.el-message-box:visible')
            await confirmation.getByText(/09:00 发 2 帖、12:30 发 4 帖/).waitFor()
            await checkAvatars(confirmation)
            await confirmation.getByRole('button', { name: '启用并保存', exact: true }).click()
            await dialog.waitFor({ state: 'hidden' })
            const { method, data } = await page.evaluate(() => window.publishRequest)
            assert.equal(method, 'saveTgPublishRule')
            assert.ok(!Object.hasOwn(data, 'group'))
            assert.equal(data.allCategories, true)
            assert.deepEqual(data.categoryIds, [])
            assert.deepEqual(data.schedule, [{ time: '09:00', count: 2 }, { time: '12:30', count: 4 }])
            assert.equal(data.automatic, true)
            await row.getByText('每日 6 帖').waitFor()
            for (const timing of ['立即发布', '人工确认']) {
              await row.locator('.mg-actions .el-dropdown').click()
              await menu.getByText('编辑').click()
              if (timing === '立即发布') assert.equal(await dialog.getByLabel('发布时间 2').inputValue(), '12:30')
              await dialog.getByText(timing, { exact: true }).click()
              assert.equal(await dialog.locator('.schedule').count(), 0)
              await save.click()
              if (timing === '立即发布') await confirmation.getByRole('button', { name: '启用并保存' }).click()
              await dialog.waitFor({ state: 'hidden' })
              const updated = await page.evaluate(() => window.publishRequest.data)
              assert.equal(updated.automatic, timing === '立即发布')
              assert.deepEqual(updated.schedule, [])
            }
          } else if (tab === 'templates') {
            await dialog.getByText('评论私发', { exact: true }).click()
            await dialog.getByLabel('评论关键词').fill('领取')
            assert.equal(await dialog.getByRole('button', { name: '{链接}' }).count(), 0)
            await checkDialog('comment-template', true)
            await dialog.getByText('图文混排', { exact: true }).click()
            for (const name of ['{主图数}', '{回复图片数}']) await dialog.getByRole('button', { name }).click()
            await dialog.getByText('保存', { exact: true }).click()
            await dialog.waitFor({ state: 'hidden' })
            const template = await page.evaluate(() => window.publishRequest.data)
            assert.equal(template.mode, 'media')
            assert.match(template.body, /\{主图数\}\{回复图片数\}$/)
          } else await closeDialog()
          if (tab === 'targets') await checkChatOptions(list, row)
        } else if (tab === 'queue') {
          await list.locator('.mg-row').nth(3).getByText('详情', { exact: true }).click()
          await dialog.getByText(/09:00:00（北京时间）/).waitFor()
          await closeDialog()
          const mixed = list.locator('.mg-row').nth(5)
          await mixed.getByText('1 / 3 次回复').waitFor()
          await mixed.getByText('详情', { exact: true }).click()
          await dialog.getByText('2 组相册、1 条单发').waitFor()
          const current = '第 2 次回复的整组相册（2 张图片、1 个视频）'
          await dialog.getByText(current).waitFor()
          await closeDialog()
          const box = page.locator('.el-message-box:visible')
          for (const [index, label, data] of [
            [0, '重试', { id: 11, action: 'retry', version: 2 }],
            [1, '确认已发送', { id: 12, action: 'confirm', version: 4, messageId: 521 }],
            [2, '确认未发，重新发送', { id: 13, action: 'resend', version: 7 }],
            [2, '确认已发送', { id: 13, action: 'confirm', version: 7 }],
            [4, '确认已发送', { id: 15, action: 'confirm', version: 3 }],
            [5, '确认未发，重新发送', { id: 16, action: 'resend', version: 5 }],
            [5, '确认已发送', { id: 16, action: 'confirm', version: 5 }]
          ]) {
            await list.locator('.mg-row').nth(index).locator('.mg-actions .el-dropdown').click()
            await menu.getByText(label, { exact: true }).click()
            await checkAvatars(box)
            if (data.messageId) await box.locator('input').fill(String(data.messageId))
            if (index === 2) await box.getByText(/第 2 个视频/).waitFor()
            if (index === 4) await box.getByText(/第 2 张回复图片/).waitFor()
            if (index === 5) await box.getByText(current).waitFor()
            await box.getByRole('button', { name: data.messageId ? '确认并继续' : label, exact: true }).click()
            await box.waitFor({ state: 'hidden' })
            assert.deepEqual(await page.evaluate(() => window.publishRequest), { method: 'updateTgPublishTask', data })
          }
          await row.getByText('详情', { exact: true }).click()
          await dialog.getByText('目标已停用', { exact: true }).waitFor()
          await page.evaluate(() => window.setQueuePost(521))
          await dialog.getByText('等待转发', { exact: true }).waitFor({ timeout: 10000 })
          assert.equal(await dialog.getByRole('link', { name: '打开主帖' }).getAttribute('href'), 'https://t.me/c/1234567890/521')
          assert.doesNotMatch(await dialog.innerText(), /目标已停用|处理提示/)
          await closeDialog()
          await page.evaluate(() => window.setQueuePost())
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
    await checkDialog(tab + '-detail', true)
    if (['shares', 'warehouses', 'interfaces'].includes(tab)) await checkAvatars(dialog)
    if (tab === 'interfaces') {
      const connection = dialog.getByRole('region', { name: '接口连接详情' })
      const baseURL = new URL(root).origin + '/tg-upload/tgBot/'
      await page.evaluate(() => Object.defineProperty(navigator, 'clipboard', {
        configurable: true, value: { writeText: async text => { window.connectionCopy = text } }
      }))
      await connection.getByRole('button', { name: '复制远程上传地址', exact: true }).click()
      assert.equal(await page.evaluate(() => window.connectionCopy), baseURL)
      await connection.getByRole('button', { name: '复制连接信息', exact: true }).click()
      const info = await page.evaluate(() => window.connectionCopy)
      assert.match(info, /授权仓库：1\n/)
      assert.ok(info.includes('远程上传地址：' + baseURL))
      assert.match(info, /X-Upload-Key: <接口密钥>/)
      assert.notEqual(await connection.locator('details').getAttribute('open'), null)
      assert.equal(await connection.getByRole('tab', { name: '直接入库', exact: true }).getAttribute('aria-selected'), 'true')
      await checkDialog('key-direct-import', true)
      await connection.getByRole('button', { name: '复制入库地址', exact: true }).click()
      assert.equal(await page.evaluate(() => window.connectionCopy), baseURL + 'importTgMessages')
      await connection.getByRole('button', { name: '复制请求头', exact: true }).click()
      assert.equal(await page.evaluate(() => window.connectionCopy), 'Content-Type: application/json\nX-Upload-Key: <接口密钥>')
      await connection.getByRole('button', { name: '复制入库参数', exact: true }).click()
      assert.deepEqual(JSON.parse(await page.evaluate(() => window.connectionCopy)), {
        warehouseId: 1, requestId: 'import-001', title: '课程归档接口', autoShare: false, autoPublish: false,
        messages: [{ messageId: 101 }, { messageId: 102 }]
      })
      await connection.getByRole('button', { name: '复制入库命令', exact: true }).click()
      const importCommand = await page.evaluate(() => window.connectionCopy)
      assert.ok(importCommand.includes("--request POST '" + baseURL + "importTgMessages'"))
      assert.match(importCommand, /--data-binary @import\.json$/)
      await connection.getByRole('tab', { name: '任务查询', exact: true }).click()
      await checkDialog('key-connection-http', true)
      await connection.getByRole('button', { name: '复制 HTTP 示例' }).click()
      assert.equal(await page.evaluate(() => window.connectionCopy), 'curl ' + "'" + baseURL + "getTgUploadTask?id=123' --header " + JSON.stringify('X-Upload-Key: <接口密钥>'))
      await connection.getByRole('tab', { name: '批量脚本' }).click()
      await checkDialog('key-connection-script', true)
      await connection.getByRole('button', { name: '复制上传清单' }).click()
      assert.equal(JSON.parse(await page.evaluate(() => window.connectionCopy))[0].warehouseId, 1)
      await connection.getByRole('button', { name: '复制设置命令' }).click()
      assert.deepEqual((await page.evaluate(() => window.connectionCopy)).split('\n'), ["read -rsp '接口密钥 ' VAULTDASH_UPLOAD_KEY_1", 'echo', 'export VAULTDASH_UPLOAD_KEY_1'])
      // HTTP 管理站点也沿用共享复制函数的 textarea 回退。
      await page.evaluate(() => {
        Object.defineProperty(navigator, 'clipboard', { configurable: true, value: undefined })
        document.execCommand = command => {
          if (command !== 'copy') return false
          window.connectionCopy = document.querySelector('[role="dialog"] textarea')?.value
          return true
        }
      })
      await connection.getByRole('button', { name: '复制上传命令', exact: true }).click()
      assert.equal(await page.evaluate(() => window.connectionCopy), "python3 upload_queue.py jobs.json --wait --base-url '" + baseURL + "'")
    }
    if (tab === 'shares') {
      assert.equal(await row.locator('.mg-clip').first().innerText(), '冬季旅行摄影入门与实…')
      assert.match(await dialog.innerText(), /冬季旅行摄影入门与实拍课程合集/)
      assert.match(await list.locator('.mg-row').nth(1).innerText(), /1 人领取/)
      assert.equal(await row.locator('.tg-kind').innerText(), '混合')
      assert.ok(!(await row.innerText()).includes('example-'))
    }
    if (tab === 'resources') {
      const files = dialog.locator('.item-list li')
      const visibleCount = await files.evaluateAll(els => {
        const body = els[0].closest('.el-drawer__body').getBoundingClientRect()
        return els.filter(el => {
          const item = el.getBoundingClientRect()
          return item.top >= body.top && item.bottom <= body.bottom && item.height <= 43
        }).length
      })
      assert.equal(visibleCount, 11, '755 × 805 首屏目录行数')
      console.log('755 × 805 首屏完整显示 ' + visibleCount + ' 项')
      assert.equal(await dialog.locator('.tg-kind:visible').count(), 11)
      const longName = files.nth(6).locator('.item-label')
      await longName.click()
      assert.match(await dialog.locator('.item-info').innerText(), /拍摄说明/)
      await checkDialog('resources-expanded')
      await longName.click()
      await dialog.getByRole('tab', { name: /分享链接/ }).click()
      assert.equal(await dialog.locator('.share-row:visible').count(), 3)
      await checkDialog('resources-links', true)
      await dialog.getByRole('tab', { name: '合集资料' }).click()
      await checkDialog('resources-info', true)
      const title = dialog.locator('.el-form input').first()
      const oldTitle = await title.inputValue()
      await title.fill('未保存的标题')
      await dialog.getByRole('tab', { name: /内容目录/ }).click()
      assert.match(await dialog.innerText(), /未保存的标题/)
      await files.first().getByLabel('下移').click()
      assert.match(await files.first().innerText(), /曝光/)
      await files.nth(1).getByLabel('上移').click()
      assert.match(await files.first().innerText(), /课程导读/)
      await dialog.getByRole('tab', { name: /分享链接/ }).click()
      assert.equal(await dialog.getByRole('button', { name: '新建分享' }).isDisabled(), true)
      await dialog.getByRole('button', { name: '关闭', exact: true }).last().click()
      const confirm = page.locator('.mg-message:visible')
      await confirm.waitFor()
      assert.match(await confirm.innerText(), /放弃修改/)
      await preview('unsaved', confirm)
      assert.ok(await confirm.evaluate(el => el.offsetWidth <= 420))
      await confirm.getByText('取消', { exact: true }).click()
      await confirm.waitFor({ state: 'hidden' })
      await dialog.getByRole('tab', { name: '合集资料' }).click()
      assert.equal(await title.inputValue(), '未保存的标题')
      await title.fill(oldTitle)
      const save = dialog.getByRole('button', { name: '保存修改' })
      assert.equal(await save.isDisabled(), true)
      await title.fill('新的合集名称')
      await dialog.getByRole('tab', { name: /内容目录/ }).click()
      await files.first().getByLabel('下移').click()
      await files.last().getByLabel('移除内容').click()
      await save.click()
      await confirm.getByRole('button', { name: '移除内容' }).click()
      await confirm.waitFor({ state: 'hidden' })
      await dialog.getByText('新的合集名称', { exact: true }).waitFor()
      const saved = await page.evaluate(() => window.savedResource)
      assert.deepEqual(saved.itemIds, [2, 1, 3, 4, 5, 6, 7, 8, 9, 10])
      assert.equal(await files.count(), 10)
      assert.equal(await save.isDisabled(), true)
    }
    if (tab === 'bots') {
      await dialog.getByRole('tab', { name: /群聊与频道/ }).click()
      await dialog.locator('.group-list li').first().waitFor()
      const group = dialog.locator('.group-list li').last()
      assert.ok(await group.evaluate(el => el.offsetHeight <= 85))
      await group.locator('summary').click()
      await group.locator('.rights-toggle').click()
      await group.locator('.rights-body').waitFor()
      await checkDialog('bot-groups', true)
    }
    await closeDialog()
    const commands = { bots: '编辑 Bot', warehouses: '编辑仓库', resources: '创建分享', shares: '编辑分享' }
    if (commands[tab]) {
      await row.locator('.mg-actions .el-dropdown').click()
      await menu.getByText(commands[tab], { exact: true }).click()
      await checkDialog(tab + '-edit', true)
      await closeDialog()
    }
    if (tab === 'warehouses') {
      await list.getByText('2 待审').click()
      await dialog.getByText('上传申请', { exact: true }).waitFor()
      await checkDialog('settings', true)
      for (const [tabName, shot] of [['接收设置', 'receiver'], ['分享规则', 'policy'], ['上传权限', 'permissions']]) {
        await dialog.getByRole('tab', { name: new RegExp(tabName) }).click()
        await checkDialog('settings-' + shot)
      }
      await page.setViewportSize({ width: 320, height: 700 })
      await checkDialog('settings-mobile')
      await closeDialog()
      await page.setViewportSize({ width: 755, height: 805 })
    }
    if (tab === 'resources') {
      await page.evaluate(() => { window.resourceDraft = 'empty' })
      await row.locator('.mg-name').click()
      await dialog.getByText('等待管理员发送文件。').waitFor()
      assert.equal(await dialog.getByRole('tab', { name: /分享链接/ }).count(), 0)
      assert.equal(await dialog.getByRole('button', { name: '保存修改' }).count(), 0)
      await checkDialog('empty-draft')
      await closeDialog()
      await page.evaluate(() => { window.resourceDraft = 'in-progress' })
      await row.locator('.mg-name').click()
      const draftFiles = dialog.locator('.item-list li')
      await draftFiles.first().waitFor()
      assert.equal(await draftFiles.locator('.item-actions').count(), 0)
      await checkDialog('draft', true)
      await draftFiles.first().locator('.item-label').click()
      assert.match(await dialog.locator('.item-info').innerText(), /行程说明/)
      await closeDialog()
      await list.getByText('如何收录').click()
      await checkDialog('collect-guide', true)
      await closeDialog()
      await list.getByRole('button', { name: '筛选', exact: true }).click()
      await list.locator('.tg-date-range').waitFor()
      await preview('advanced', list)
      await list.locator('.mg-search input').fill('无结果')
      await list.getByText('没有符合条件的记录').waitFor()
      await list.getByText('重置筛选').click()
      await row.waitFor()
    }
    if (tab === 'interfaces') {
      await list.locator('.mg-row').nth(1).getByText('详情', { exact: true }).click()
      const connection = dialog.getByRole('region', { name: '接口连接详情' })
      await connection.getByRole('button', { name: '复制入库参数', exact: true }).click()
      const imported = JSON.parse(await page.evaluate(() => window.connectionCopy))
      assert.equal(imported.warehouseId, 2)
      assert.equal(imported.title, '摄影归档')
      await connection.getByRole('tab', { name: '批量脚本' }).click()
      await connection.getByRole('button', { name: '复制上传清单' }).click()
      const manifest = JSON.parse(await page.evaluate(() => window.connectionCopy))
      assert.equal(manifest[0].warehouseId, 2)
      assert.equal(manifest[0].title, '摄影归档')
      await connection.getByRole('button', { name: '复制设置命令' }).click()
      assert.match(await page.evaluate(() => window.connectionCopy), /VAULTDASH_UPLOAD_KEY_2/)
      await closeDialog()
      await page.locator('.tg-calls .mg-row').first().locator('.mg-name').click()
      await checkDialog('call-detail', true)
      assert.equal(await dialog.getByRole('region', { name: '接口连接详情' }).count(), 0)
      await closeDialog()
      await list.getByText('创建接口密钥').click()
      await checkDialog('create-key', true)
      assert.match(await dialog.innerText(), /支持公网、内网 IPv4 \/ IPv6/)
      await dialog.locator('textarea').fill('203.0.113.8\n2001:db8:1::/48')
      assert.equal(await dialog.locator('textarea').inputValue(), '203.0.113.8\n2001:db8:1::/48')
      await closeDialog()
      await list.getByText('开发文档').click()
      await checkDialog('guide', true)
      await dialog.getByRole('tab', { name: '直接入库', exact: true }).click()
      await checkDialog('guide-direct-import', true)
      await dialog.getByRole('button', { name: '复制入库参数', exact: true }).click()
      assert.equal(JSON.parse(await page.evaluate(() => window.connectionCopy)).warehouseId, 1)
      await dialog.getByRole('tab', { name: '批量脚本' }).click()
      await checkDialog('guide-script')
      assert.match(await dialog.innerText(), /--base-url.*tg-upload\/tgBot\//)
      const [script] = await Promise.all([
        page.waitForEvent('download'),
        dialog.getByRole('link', { name: 'upload_queue.py' }).click()
      ])
      assert.equal(script.suggestedFilename(), 'upload_queue.py')
      assert.deepEqual(await readFile(await script.path()), await readFile('../deploy/telegram/upload_queue.py'))
      await dialog.getByRole('tab', { name: 'HTTP 接口' }).click()
      await checkDialog('guide-http')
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
  for (const [tab, action] of Object.entries(process.env.MANAGEMENT_INTERFACES_ONLY ? {} : { resources: 'deleteTgResource', shares: 'deleteTgShare', deliveries: 'deleteTgDelivery' })) {
    await page.goto(root + 'files#' + tab)
    await page.evaluate(() => { window.batchDeleteCalls = [] })
    const list = page.locator('.mg-list').first()
    const rows = list.locator('.mg-row')
    await rows.first().waitFor()
    await list.getByRole('button', { name: '批量操作', exact: true }).click()
    const batch = list.locator('.tg-batch-tools')
    const remove = batch.getByRole('button', { name: '批量删除', exact: true })
    const confirm = page.locator('.el-message-box:visible')
    assert.equal(await remove.isDisabled(), true)
    if (tab === 'deliveries') assert.equal(await rows.getByRole('checkbox').evaluateAll(els => els.filter(el => el.disabled).length), 3)
    await rows.first().locator('.el-checkbox').click()
    await batch.getByText('已选 1 项').waitFor()
    await batch.getByText('本页全选', { exact: true }).click()
    await batch.getByText('已选 ' + (tab === 'deliveries' ? 7 : 10) + ' 项').waitFor()
    for (const width of [320, 755, 1164]) {
      await page.setViewportSize({ width, height: 805 })
      await page.evaluate(width => { document.getElementById('app').style.width = width + 'px' }, width)
      assert.ok(await list.evaluate(el => el.scrollWidth <= el.clientWidth + 1), tab + ' batch layout ' + width)
      assert.ok(await batch.evaluate(el => el.scrollWidth <= el.clientWidth + 1))
      await preview(tab + '-batch-' + width, list)
    }
    await remove.click()
    if (tab === 'resources') {
      assert.match(await confirm.innerText(), /Telegram 仓库及私聊中的消息会保留/)
      assert.doesNotMatch(await confirm.innerText(), /同步删除|部分完成|删除 Telegram/)
    }
    await confirm.getByRole('button', { name: '取消', exact: true }).click()
    assert.equal(await page.evaluate(() => window.batchDeleteCalls?.length || 0), 0)
    await batch.getByText('本页全选', { exact: true }).click()
    await rows.first().locator('.el-checkbox').click()
    await list.locator('.mg-search input').fill('课程')
    await batch.getByText('已选 0 项').waitFor()
    await page.waitForFunction(method => window.fileQueries?.[method]?.keyword === '课程', action.replace('delete', 'get') + 'List')
    await list.locator('.el-loading-mask').waitFor({ state: 'detached' })
    await rows.first().locator('.el-checkbox').click()
    await page.evaluate(() => { window.failBatchDelete = true })
    await remove.click()
    await confirm.getByRole('button', { name: '确认删除', exact: true }).click()
    await confirm.waitFor({ state: 'hidden' })
    await batch.getByText('已选 1 项').waitFor()
    await page.waitForFunction(() => window.batchDeleteCalls?.length === 1)
    await page.evaluate(() => { window.failBatchDelete = false })
    await remove.click()
    await confirm.getByRole('button', { name: '确认删除', exact: true }).click()
    await batch.getByText('已选 0 项').waitFor()
    await list.locator('.el-loading-mask').waitFor({ state: 'detached' })
    assert.equal(await rows.count(), 9)
    assert.deepEqual(await page.evaluate(() => window.batchDeleteCalls), [{ method: action, ids: [26] }, { method: action, ids: [26] }])
    await list.getByRole('button', { name: '取消批量', exact: true }).click()
    assert.equal(await rows.getByRole('checkbox').count(), 0)
    console.log(tab + ' 批量勾选、窄屏、取消、失败重试及删除刷新通过')
  }
  assert.deepEqual(errors, [])
} finally {
  await browser?.close()
  await server.close()
}
