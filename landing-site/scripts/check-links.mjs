// Fails the build when a link to the guide or to a section of this page leads nowhere.
import { existsSync, readFileSync } from 'node:fs'
import { join } from 'node:path'
import { product } from '../src/product.mjs'

const root = join(import.meta.dirname, '..')
const html = readFileSync(join(root, 'dist/index.html'), 'utf8')
const hrefs = [...html.matchAll(/href="([^"]+)"/g)].map(([, href]) => href)

const broken = hrefs.filter((href) => {
  const section = href.match(/^\/?#(.+)/)?.[1]
  if (section) return !html.includes(`id="${section}"`)
  if (!href.startsWith(product.guide)) return false
  const path = href.slice(product.guide.length).replace(/^\/|\/$/g, '') || 'index'
  return !['.md', '.mdx'].some((end) => existsSync(join(root, '../help-site/src/content/docs', path + end)))
})

if (broken.length > 0) {
  console.error(`Link hỏng: ${broken.join(', ')}`)
  process.exit(1)
}
console.log('✓ Không có link hỏng')
