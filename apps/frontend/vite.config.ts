import { fileURLToPath, URL } from 'node:url'
import vue from '@vitejs/plugin-vue'
import { defineConfig } from 'vite'

// Where the dev server proxies to. Compose sets it to the backend service.
const backendURL = process.env.BUDDY_SSH_BACKEND_URL ?? 'http://localhost:8443'

// https://vite.dev/config/
export default defineConfig({
  plugins: [vue()],
  resolve: {
    alias: {
      '@': fileURLToPath(new URL('./src', import.meta.url)),
      '@buddy-ssh/shared': fileURLToPath(
        new URL('../../packages/shared/src/index.ts', import.meta.url),
      ),
    },
  },
  server: {
    port: 5173,
    proxy: {
      // Proxy WebSocket + HTTP to the Go backend during dev (ADR-0009).
      '/ws': {
        target: backendURL,
        ws: true,
      },
      '/healthz': {
        target: backendURL,
      },
    },
  },
  build: {
    target: 'es2022',
    sourcemap: true,
  },
})
