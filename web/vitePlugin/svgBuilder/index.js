import fs from 'node:fs'
import path from 'node:path'

const SVG_EXT = '.svg'

const toPosixPath = (value) => value.split(path.sep).join('/')

const escapeAttr = (value) =>
  value
    .replace(/&/g, '&amp;')
    .replace(/"/g, '&quot;')
    .replace(/</g, '&lt;')
    .replace(/>/g, '&gt;')

const walkSvgFiles = (dir) => {
  if (!fs.existsSync(dir)) return []

  const entries = fs.readdirSync(dir, { withFileTypes: true })
  const files = []

  for (const entry of entries) {
    const fullPath = path.join(dir, entry.name)
    if (entry.isDirectory()) {
      files.push(...walkSvgFiles(fullPath))
      continue
    }
    if (entry.isFile() && entry.name.endsWith(SVG_EXT)) {
      files.push(fullPath)
    }
  }

  return files
}

const getSvgAttr = (source, name) => {
  const match = source.match(new RegExp(`${name}=["']([^"']+)["']`, 'i'))
  return match?.[1] || ''
}

const stripUnsafeSvgContent = (source) =>
  source
    .replace(/<script[\s\S]*?<\/script>/gi, '')
    .replace(/\son[a-z]+\s*=\s*"[^"]*"/gi, '')
    .replace(/\son[a-z]+\s*=\s*'[^']*'/gi, '')

const toSymbol = (file, id) => {
  const source = stripUnsafeSvgContent(fs.readFileSync(file, 'utf8'))
  const inner = source
    .replace(/<\?xml[\s\S]*?\?>/gi, '')
    .replace(/<!doctype[\s\S]*?>/gi, '')
    .replace(/<svg\b[^>]*>/i, '')
    .replace(/<\/svg>\s*$/i, '')
    .trim()

  if (!inner) return ''

  const viewBox = getSvgAttr(source, 'viewBox')
  const width = getSvgAttr(source, 'width')
  const height = getSvgAttr(source, 'height')
  const viewBoxAttr = viewBox
    ? ` viewBox="${escapeAttr(viewBox)}"`
    : width && height
      ? ` viewBox="0 0 ${escapeAttr(width)} ${escapeAttr(height)}"`
      : ''

  return `<symbol id="${escapeAttr(id)}"${viewBoxAttr}>${inner}</symbol>`
}

const getIconId = (file, root) => {
  const relative = toPosixPath(path.relative(root, file))
  const filename = path.basename(file, SVG_EXT)
  const pluginMatch = relative.match(/^src\/plugin\/([^/]+)\/assets\/icons\//)

  return pluginMatch ? `${pluginMatch[1]}-${filename}` : filename
}

const createSprite = (files, root) => {
  const symbols = files
    .sort()
    .map((file) => toSymbol(file, getIconId(file, root)))
    .filter(Boolean)
    .join('')

  if (!symbols) return ''

  return {
    tag: 'svg',
    attrs: {
      xmlns: 'http://www.w3.org/2000/svg',
      style: 'position:absolute;width:0;height:0;overflow:hidden',
      'aria-hidden': 'true'
    },
    children: symbols,
    injectTo: 'body-prepend'
  }
}

export const svgBuilder = (dirs = []) => {
  let root = ''
  let absoluteDirs = []

  const collectFiles = () =>
    absoluteDirs
      .flatMap((dir) => walkSvgFiles(dir))
      .filter((file) => {
        const relative = toPosixPath(path.relative(root, file))
        return (
          relative.startsWith('src/assets/icons/') ||
          /^src\/plugin\/[^/]+\/assets\/icons\//.test(relative)
        )
      })

  return {
    name: 'gva-svg-symbol-builder',
    enforce: 'pre',
    configResolved(config) {
      root = config.root
      absoluteDirs = dirs.map((dir) => path.resolve(root, dir))
    },
    buildStart() {
      collectFiles().forEach((file) => this.addWatchFile(file))
    },
    configureServer(server) {
      const reload = (file) => {
        if (!file.endsWith(SVG_EXT)) return
        const relative = toPosixPath(path.relative(root, file))
        if (
          relative.startsWith('src/assets/icons/') ||
          /^src\/plugin\/[^/]+\/assets\/icons\//.test(relative)
        ) {
          server.ws.send({ type: 'full-reload' })
        }
      }

      server.watcher.on('add', reload)
      server.watcher.on('change', reload)
      server.watcher.on('unlink', reload)
    },
    transformIndexHtml(html) {
      const sprite = createSprite(collectFiles(), root)
      if (!sprite) return html
      return {
        html,
        tags: [sprite]
      }
    }
  }
}
