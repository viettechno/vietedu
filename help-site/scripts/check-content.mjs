// Keeps the guide true to the app: every **bold** text is a label and every _"italic"_ text is a message,
// and both must exist in web/src word for word. "…" stands for a part that changes, such as a number or a name.
import { globSync, readFileSync } from 'node:fs'
import { join } from 'node:path'
import { product } from '../src/product.mjs'

const root = join(import.meta.dirname, '..')
const read = (pattern, cwd) => globSync(pattern, { cwd }).map((file) => [file, readFileSync(join(cwd, file), 'utf8')])
const oneLine = (text) => text.replace(/\s+/g, ' ')

const app = oneLine(
  read('**/*.{ts,tsx}', join(root, '../web/src'))
    .filter(([file]) => !file.includes('.test.') && !file.startsWith('test/'))
    .map(([, text]) => text)
    .join('\n'),
)

const problems = []
for (const [file, text] of read('**/*.{md,mdx}', join(root, 'src/content/docs'))) {
  if (text.includes(product.name)) problems.push(`${file}: không ghi tên sản phẩm trong bài, viết "phần mềm"`)
  const quoted = [...text.matchAll(/\*\*([^*]+)\*\*/g), ...text.matchAll(/_"([^"]+)"_/g)]
  for (const [, label] of quoted) {
    const missing = oneLine(label)
      .split('…')
      .map((part) => part.trim())
      .filter((part) => part && !app.includes(part))
    if (missing.length > 0) problems.push(`${file}: ứng dụng không có chữ "${missing.join('", "')}"`)
  }
}

if (problems.length > 0) {
  console.error(problems.join('\n'))
  process.exit(1)
}
console.log('✓ Chữ trong hướng dẫn khớp với ứng dụng')
