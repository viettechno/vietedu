import { fileURLToPath } from 'node:url'
import tailwindcss from '@tailwindcss/vite'
import react from '@vitejs/plugin-react'
import { defineConfig } from 'vite'

const backend = process.env.OPS_PROXY_TARGET ?? 'http://127.0.0.1:8093'

/** The admin site for VietClass's own staff: a site of its own that shares components with src/. */
export default defineConfig({
  root: 'ops',
  // No manifest or icons: this is not an app to install.
  publicDir: false,
  plugins: [react(), tailwindcss()],
  build: { outDir: '../dist-ops', emptyOutDir: true },
  server: {
    port: 5174,
    strictPort: true,
    fs: { allow: [fileURLToPath(new URL('.', import.meta.url))] },
    proxy: Object.fromEntries(['/v1', '/readyz'].map((path) => [path, { target: backend, changeOrigin: false }])),
  },
})
