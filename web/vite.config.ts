import { defineConfig } from 'vite'
import { configDefaults } from 'vitest/config'
import react from '@vitejs/plugin-react'
import { readdirSync, readFileSync, statSync, writeFileSync } from 'node:fs'
import { extname, join, resolve } from 'node:path'
import { brotliCompressSync, constants as zlibConstants, gzipSync } from 'node:zlib'

// emptyOutDir removes the tracked .gitkeep that keeps the embed directory present without a build.
const keepGitkeep = {
  name: 'keep-gitkeep',
  apply: 'build' as const,
  closeBundle() {
    writeFileSync(resolve(import.meta.dirname, '../internal/webui/dist/.gitkeep'), '')
  },
}

// The Go server sends these .br/.gz siblings when the browser accepts them, so the embedded UI is
// served compressed without spending CPU per request.
const compressible = new Set(['.js', '.css', '.svg', '.json', '.html'])
const precompress = {
  name: 'precompress',
  apply: 'build' as const,
  closeBundle() {
    const dir = resolve(import.meta.dirname, '../internal/webui/dist/assets')
    for (const name of readdirSync(dir)) {
      const file = join(dir, name)
      if (!compressible.has(extname(name)) || statSync(file).size <= 1024) continue
      const data = readFileSync(file)
      writeFileSync(`${file}.br`, brotliCompressSync(data, { params: { [zlibConstants.BROTLI_PARAM_QUALITY]: 11 } }))
      writeFileSync(`${file}.gz`, gzipSync(data, { level: 9 }))
    }
  },
}

// Dev server: run `azqr ui`, then `AZQR_UI_URL=http://127.0.0.1:8765 AZQR_UI_TOKEN=<token> npm run dev`.
// The token is only needed for the proxy; the built app relies on the cookie the Go server sets.
const target = process.env.AZQR_UI_URL ?? 'http://127.0.0.1:8765'
const token = process.env.AZQR_UI_TOKEN
const targetUrl = new URL(target)

export default defineConfig({
  plugins: [react(), keepGitkeep, precompress],
  resolve: {
    // The CommonJS icon entry points are not default-importable after bundling; use the ES module build.
    alias: [{ find: /^@mui\/icons-material\/(?!esm\/)(.+)$/, replacement: '@mui/icons-material/esm/$1' }],
  },
  build: {
    outDir: '../internal/webui/dist',
    emptyOutDir: true,
  },
  server: {
    proxy: {
      '/api': {
        target,
        // The Go API only accepts its own Host and Origin, not Vite's localhost:5173.
        changeOrigin: true,
        headers: token ? { 'X-Azqr-Token': token } : undefined,
        configure: (proxy) => {
          proxy.on('proxyReq', (proxyReq) => {
            if (proxyReq.getHeader('origin')) proxyReq.setHeader('Origin', targetUrl.origin)
          })
        },
      },
    },
  },
  test: {
    environment: 'jsdom',
    setupFiles: ['./src/test/setup.ts'],
    css: false,
    // Playwright specs under e2e/ run with `npm run test:e2e`, not Vitest.
    exclude: [...configDefaults.exclude, 'e2e/**'],
    // MUI + userEvent interaction tests can exceed the 5s default on a busy machine or CI runner.
    testTimeout: 20000,
  },
})
