// Rehype plugins that let docs/vi stay plain Markdown that GitHub can show.
//  - docsLinks: turns relative links between documents into site routes, and relative links to
//    any other file of the repository into GitHub URLs. A link to a missing file fails the build.
//  - dropTitleHeading: removes the leading "# Title", because Starlight renders the frontmatter title.
import { existsSync } from 'node:fs'
import path from 'node:path'
import { fileURLToPath } from 'node:url'
import { slug } from 'github-slugger'

const repoRoot = fileURLToPath(new URL('../../../', import.meta.url))
const docsRoot = path.join(repoRoot, 'docs/vi')
const github = 'https://github.com/viettechno/vietedu/blob/master'
const external = /^([a-z][a-z0-9+.-]*:|\/|#)/i

export function siteLink(href, fromFile) {
  if (external.test(href)) return href
  const [target, hash] = href.split('#')
  const abs = path.resolve(path.dirname(fromFile), decodeURI(target))
  if (!existsSync(abs)) throw new Error(`${path.relative(repoRoot, fromFile)}: broken link ${href}`)
  const suffix = hash ? `#${hash}` : ''
  if (abs.startsWith(docsRoot + path.sep) && abs.endsWith('.md')) {
    const steps = path.relative(docsRoot, abs).slice(0, -'.md'.length).split(path.sep)
    if (steps.at(-1) === 'index') steps.pop()
    return `/${steps.map((step) => `${slug(step)}/`).join('')}${suffix}`
  }
  return `${github}/${path.relative(repoRoot, abs)}${suffix}`
}

export function docsLinks() {
  return (tree, file) => {
    const walk = (node) => {
      if (node.tagName === 'a' && typeof node.properties?.href === 'string') {
        node.properties.href = siteLink(node.properties.href, file.path)
      }
      node.children?.forEach(walk)
    }
    walk(tree)
  }
}

export function dropTitleHeading() {
  return (tree) => {
    const i = tree.children.findIndex((n) => n.tagName === 'h1')
    if (i !== -1) tree.children.splice(i, 1)
  }
}
