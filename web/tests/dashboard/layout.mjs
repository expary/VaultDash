import { createServer } from 'vite'
import vue from '@vitejs/plugin-vue'
import UnoCSS from '@unocss/vite'
import path from 'node:path'
import assert from 'node:assert/strict'
import { chromium } from 'playwright-core'
import { createTempCache } from '../../vitePlugin/tempCache.js'

const fixture = path.resolve('tests/dashboard/fixture.js')
const server = await createServer({
  cacheDir: createTempCache(), configFile: false, plugins: [vue(), UnoCSS()], logLevel: 'error',
  optimizeDeps: { entries: ['tests/dashboard/index.html'] },
  resolve: { alias: [
    { find: '@/utils/request', replacement: fixture }, { find: '@/utils/format', replacement: fixture },
    { find: '@', replacement: path.resolve('src') }
  ] },
  server: { host: '127.0.0.1', port: 0, open: false }
})
let browser
try {
  await server.listen()
  const root = server.resolvedUrls.local[0]
  browser = await chromium.launch({ executablePath: process.env.CHROME_BIN || undefined })
  const page = await browser.newPage({ reducedMotion: 'reduce' })
  page.setDefaultTimeout(18000)
  const errors = []
  page.on('pageerror', (error) => errors.push(error.message))
  await page.route('**/*', async (route) => {
    if (route.request().url().startsWith(root)) return route.continue()
    errors.push('发起站外请求')
    await route.abort()
  })
  await page.goto(root + 'tests/dashboard/index.html')
  await page.locator('.channel-name').first().waitFor()
  const body = await page.locator('body').innerText()
  assert.doesNotMatch(body, /项目资源|插件市场|公告栏|Coding|访问人数|新增客户|技术文档|最新插件/)
  assert.match(body, /已统计 2\s*\/\s*14 条主帖/)
  assert.deepEqual(await page.locator('.stat strong').allTextContents(), ['12,345', '340', '32', '75'])
  assert.equal(await page.locator('.operation a').count(), 1)
  assert.equal(await page.locator('.channel-name').count(), 3)
  assert.equal(await page.evaluate(() => window.dashboardCalls.filter((c) => c.data).length), 4)
  await page.locator('.channel-name').first().click()
  const post = page.locator('.post').first()
  assert.equal(await post.locator('a').getAttribute('href'), 'https://t.me/photo_channel/22')
  assert.match(await post.locator('.count').first().innerText(), /0$/)
  assert.match(await post.locator('.count').nth(2).innerText(), /—$/)
  await page.getByText('再看 10 条').click()
  assert.equal(await page.locator('.post').count(), 13)
  await page.locator('.channel-name').nth(1).click()
  assert.equal(await page.locator('.post a').getAttribute('href'), 'https://t.me/c/1234567891/22')
  await page.locator('.trends summary').click()
  for (const days of [14, 30, 7]) {
    await page.getByRole('button', { name: days + ' 天', exact: true }).click()
    assert.equal(await page.locator('.trends tbody tr').count(), days)
  }
  await page.locator('.trends summary').click()
  for (const theme of ['dark', 'light']) {
    await page.evaluate((theme) => document.documentElement.classList.toggle('dark', theme === 'dark'), theme)
    for (const width of [320, 375, 479, 680, 780, 814, 902, 1440]) {
      await page.setViewportSize({ width, height: 930 })
      await page.waitForFunction(() => document.querySelector('.plot svg')?.clientWidth <= document.querySelector('.plot').clientWidth + 1)
      const overflows = await page.evaluate(() => Array.from(document.querySelectorAll('html, .board, .box, .line, .post-line, .stat, .tools, .actions')).filter((el) => el.scrollWidth > el.clientWidth + 1).map((el) => [el.className, el.scrollWidth, el.clientWidth]))
      assert.deepEqual(overflows, [], theme + ' ' + width + ' ' + JSON.stringify(overflows))
      if (process.env.LAYOUT_PREVIEWS && [320, 814, 1440].includes(width)) {
        await page.screenshot({ path: path.join(process.env.LAYOUT_PREVIEWS, theme + width + '.png'), fullPage: true })
      }
    }
  }
  await page.evaluate(() => { window.failRead = true })
  await page.getByRole('button', { name: '刷新' }).click()
  await page.getByRole('alert').waitFor()
  assert.equal(await page.locator('.channel-name').count(), 3)
  await page.evaluate(() => { window.failRead = false; window.holdSync = true })
  await page.getByRole('button', { name: '刷新' }).click()
  await page.waitForFunction(() => !!window.releaseSync)
  await page.locator('.tools .el-select').click()
  await page.getByRole('option', { name: '第二个 Bot' }).click()
  await page.getByText(/暂无已核验的频道/).waitFor()
  await page.evaluate(() => window.releaseSync())
  assert.equal(await page.locator('.channel-name').count(), 0)
  assert.deepEqual(await page.locator('.stat strong').allTextContents(), ['—', '—', '32', '0'])
  // 首次进入时已有回执但没有计数，等待同步时页面仍可展开，随后自动重读快照。
  await page.addInitScript(() => {
    window.firstSync = sessionStorage.getItem('dashboard-case') === 'first'
    window.holdSync = window.firstSync
    window.failSync = !window.firstSync
  })
  await page.evaluate(() => sessionStorage.setItem('dashboard-case', 'first'))
  await page.reload()
  await page.waitForFunction(() => !!window.releaseSync)
  assert.equal(await page.locator('.stat strong').nth(1).textContent(), '—')
  await page.locator('.channel-name').first().click()
  assert.match(await page.locator('.synced').first().innerText(), /未同步/)
  await page.evaluate(() => window.releaseSync())
  await page.getByText('已统计 2 / 2 条主帖').waitFor()
  assert.equal(await page.locator('.stat strong').nth(1).textContent(), '340')
  assert.equal(await page.locator('.post .count').first().innerText(), '0')
  assert.match(await page.locator('.synced').first().innerText(), /09:10/)
  assert.deepEqual(await page.evaluate(() => window.dashboardCalls.map((c) => c.url)), [
    '/tgBot/getTgDashboard', '/tgBot/syncTgDashboardChannel', '/tgBot/getTgDashboard'
  ])
  // 整页刷新命中缓存时也要告知用户没有重新采集。
  await page.evaluate(() => { window.holdSync = false; window.cachedSync = true })
  await page.getByRole('button', { name: '刷新' }).click()
  await page.getByText('30 秒内使用上次同步结果', { exact: true }).waitFor()
  assert.equal(await page.locator('.stat strong').nth(1).textContent(), '340')
  // 重新打开页面，模拟服务端仍有上次快照、Telegram 本次不可用。
  await page.evaluate(() => sessionStorage.removeItem('dashboard-case'))
  await page.reload()
  await page.waitForFunction(() => window.dashboardCalls?.filter((call) => call.url === '/tgBot/getTgDashboard').length === 2)
  assert.match(await page.locator('.issue').first().innerText(), /同步未成功，已保留原数据/)
  assert.equal(await page.locator('.stat strong').nth(1).textContent(), '340')
  await page.locator('.channel-name').first().click()
  const cachedPost = page.locator('.post').nth(1)
  assert.match(await cachedPost.locator('.count').first().innerText(), /340$/)
  assert.match(await cachedPost.locator('.synced').innerText(), /09:10/)
  assert.match(await page.locator('.post').nth(2).locator('.synced').innerText(), /未同步/)
  // 单 Bot 上轮失败后再次点击同步，缓存命中应显示本轮状态并保留原有数据。
  const single = page.locator('.channels article').first()
  await page.evaluate(() => { window.cachedSync = true })
  await single.getByTitle('同步此频道').click()
  assert.equal(await single.locator('.issue').innerText(), '30 秒内使用上次同步结果')
  assert.match(await cachedPost.locator('.count').first().innerText(), /340$/)
  // 同一频道连续刷新，以本轮两个 Bot 的结果为准，缓存命中不能保留旧失败提示。
  const shared = page.locator('.channels article').nth(1)
  assert.equal(await shared.locator('.issue').innerText(), '同步未成功，已保留原数据')
  for (const [statuses, expected] of [
    [['unavailable', 'ok'], '部分数据同步成功'],
    [['cached', 'ok'], '部分 Bot 已同步，其余使用上次同步结果'],
    [['ok', 'error'], '部分数据同步成功'],
    [['cached', 'cached'], '30 秒内使用上次同步结果'],
    [['unavailable', 'cached'], '部分 Bot 同步失败，其余使用上次同步结果'],
    [['partial', 'ok'], '部分数据同步成功'],
    [['ok', 'ok'], '']
  ]) {
    await page.evaluate((statuses) => { window.sharedSync = statuses }, statuses)
    await shared.getByTitle('同步此频道').click()
    assert.equal((await shared.locator('.issue').allTextContents()).join(''), expected, statuses.join('/'))
    assert.equal(await page.locator('.stat strong').nth(1).textContent(), '349')
  }
  assert.deepEqual(errors, [])
  console.log('看板检查通过，深浅主题各 8 种宽度，原帖、筛选、趋势、空状态、失败与慢响应均已验证')
} finally {
  await browser?.close()
  await server.close()
}
