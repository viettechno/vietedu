/// <reference types="vitest/config" />
import tailwindcss from '@tailwindcss/vite'
import react from '@vitejs/plugin-react'
import { defineConfig } from 'vite'

const backend = process.env.API_PROXY_TARGET ?? 'http://127.0.0.1:8090'

export default defineConfig({
  plugins: [react(), tailwindcss()],
  server: {
    // Same paths as Caddyfile: the browser only ever talks to one origin.
    // The Host header stays the browser's own, which the backend compares with Origin.
    proxy: Object.fromEntries(['/v1', '/readyz'].map((path) => [path, { target: backend, changeOrigin: false }])),
  },
  test: {
    environment: 'jsdom',
    setupFiles: ['./src/test/setup.ts'],
    css: false,
  },
})
