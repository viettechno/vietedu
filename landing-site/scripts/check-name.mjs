// The product name may only be written in src/product.mjs, so that it is changed in one place.
import { globSync, readFileSync } from 'node:fs'
import { join } from 'node:path'
import { product } from '../src/product.mjs'

const src = join(import.meta.dirname, '../src')
const found = globSync('**/*.{astro,ts,mjs,css}', { cwd: src }).filter(
  (file) => file !== 'product.mjs' && readFileSync(join(src, file), 'utf8').includes(product.name),
)

if (found.length > 0) {
  console.error(`Không viết tên sản phẩm trong các file này, dùng product.name: ${found.join(', ')}`)
  process.exit(1)
}
console.log('✓ Tên sản phẩm chỉ nằm ở src/product.mjs')
