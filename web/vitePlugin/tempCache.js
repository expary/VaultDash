import { mkdtempSync, rmSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'

// 构建和浏览器测试只清理自己创建的缓存，保留开发服务的依赖预构建结果。
export function createTempCache() {
  const dir = mkdtempSync(join(tmpdir(), 'vaultdash-vite-'))
  const cleanup = () => rmSync(dir, { recursive: true, force: true })
  process.once('exit', cleanup)
  // Node 默认因信号退出时不会触发 exit。清理后保留原有的信号处理行为。
  for (const signal of ['SIGINT', 'SIGTERM', 'SIGHUP']) {
    process.once(signal, () => {
      cleanup()
      if (process.listenerCount(signal) === 0) process.kill(process.pid, signal)
    })
  }
  return dir
}
