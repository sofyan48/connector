import { fileURLToPath, URL } from 'node:url'
import tailwindcss from '@tailwindcss/vite'
import vue from '@vitejs/plugin-vue'
import { defineConfig } from 'vite'

// The Connector instance that `npm run dev` talks to
const backend = process.env.CONNECTOR_URL ?? 'http://localhost:8000'

export default defineConfig({
  plugins: [vue(), tailwindcss()],
  resolve: {
    alias: { '@': fileURLToPath(new URL('./app', import.meta.url)) },
  },
  server: {
    proxy: {
      '^/(api|plugin\\.ui|web\\.ssh)/': { target: backend },
      // The built page, which has a CSRF token. See app/lib/api.ts
      '/backend-page': { target: backend, rewrite: () => '/' },
    },
  },
})
