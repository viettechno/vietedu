import { defineConfig } from 'astro/config'
import { product } from './src/product.mjs'

export default defineConfig({
  site: product.site,
  devToolbar: { enabled: false },
  // Screenshots come from ../help-site, so retaking them there updates this page too.
  vite: { server: { fs: { allow: ['..'] } } },
})
