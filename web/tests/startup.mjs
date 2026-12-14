// 先构建正式版，再执行 node tests/startup.mjs [dist 目录]。所有请求均由本地夹具响应。
import assert from 'node:assert/strict'
import path from 'node:path'
import { chromium } from 'playwright-core'

const dist = path.resolve(process.argv[2] || 'dist')
const root = 'http://vaultdash.test/#/'
const queue = root + 'layout/telegram/publishing#queue'
const menus = [{
  name: 'TelegramPublishing', path: 'telegram/publishing',
  component: 'plugin/tgbot/view/publishing.vue', meta: { title: '发布管理' }, btns: { queue: true }
}]
const userInfo = { ID: 1, nickName: '用户', authority: { defaultRouter: menus[0].name } }
const browser = await chromium.launch({ executablePath: process.env.CHROME_BIN || undefined })
try {
  const page = await browser.newPage()
  page.setDefaultTimeout(6000)
  const retry = page.getByRole('button', { name: '重新加载', exact: true })
  const login = page.getByPlaceholder('请输入用户名')
  const loader = page.locator('#gva-loading-box')
  const loginReady = async () => {
    await login.waitFor()
    assert.equal(await loader.count(), 0)
  }
  let failMenu = false
  await page.route('**/*', route => {
    const { hostname, pathname } = new URL(route.request().url())
    if (hostname !== 'vaultdash.test') return route.abort()
    if (pathname === '/api/menu/getMenu' && failMenu) {
      return route.fulfill({ json: { code: 7, msg: '菜单不可用' } })
    }
    if (pathname.startsWith('/api/')) {
      const data = { userInfo, menus, list: [], page: 1, pageSize: 10, total: 0 }
      return route.fulfill({ json: { code: 0, data } })
    }
    return route.fulfill({ path: path.join(dist, pathname === '/' ? 'index.html' : pathname) })
  })

  // 入口脚本丢失和首次导航分包丢失都可以手动重试，不循环刷新。
  for (const script of ['index', 'login']) {
    await page.route('**/assets/*' + script + '.*.js', r => r.abort(), { times: 1 })
    await page.goto(root)
    await retry.waitFor()
    assert.match(await loader.textContent(), /加载失败/)
    await retry.click()
    await loginReady()
    await page.goto('about:blank')
  }

  // 模拟慢下载，超时后仍允许原请求完成。
  await page.clock.install()
  const pending = Promise.withResolvers()
  await page.route('**/assets/*index.*.js', async route => {
    await pending.promise
    await route.fallback()
  }, { times: 1 })
  await page.goto(root, { waitUntil: 'commit' })
  await loader.waitFor()
  await page.clock.fastForward(15500)
  await retry.waitFor()
  assert.match(await loader.textContent(), /继续等待/)
  pending.resolve()
  await loginReady()

  // 登录态下直接进入队列，菜单请求异常后重试，保持原地址。
  await page.evaluate(() => globalThis.localStorage.setItem('token', 'fixture'))
  failMenu = true
  await page.goto('about:blank')
  await page.goto(queue)
  await retry.waitFor()
  failMenu = false
  await retry.click()
  await page.getByRole('tab', { name: '发布队列' }).waitFor()
  assert.equal(new URL(page.url()).hash, new URL(queue).hash)
  assert.equal(await loader.count(), 0)
  await page.goto('about:blank')
  await page.goto(root)
  await page.getByRole('tab', { name: '发布队列' }).waitFor()
  assert.equal(await loader.count(), 0)

  // 已过期的登录态在确认提示后返回登录页，刷新也不再反复弹窗。
  await page.route('**/api/{menu/getMenu,user/getUserInfo}', route =>
    route.fulfill({ status: 401, json: { code: 7, msg: '登录已过期' } }))
  await page.reload()
  await page.getByText('身份认证失败').waitFor()
  await page.getByText('确定', { exact: true }).click()
  await loginReady()
  await page.reload()
  await loginReady()
  console.log('启动页、慢加载、首次路由、发布队列恢复和登录过期测试通过')
} finally {
  await browser.close()
}
