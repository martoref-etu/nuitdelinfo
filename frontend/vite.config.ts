import { fileURLToPath, URL } from 'node:url'

import { defineConfig } from 'vite'
import vue from '@vitejs/plugin-vue'
import vueDevTools from 'vite-plugin-vue-devtools'

// https://vite.dev/config/
export default defineConfig(({ command }) => ({
  plugins: [
    vue(),
    // Charge Vue DevTools uniquement en développement (zéro empreinte en production).
    ...(command === 'serve' ? [vueDevTools()] : []),
  ],
  resolve: {
    alias: {
      '@': fileURLToPath(new URL('./src', import.meta.url)),
    },
  },
  build: {
    target: 'es2022',
    sourcemap: false,
    cssCodeSplit: true,
    assetsInlineLimit: 4096,
    reportCompressedSize: true,
  },
  server: {
    host: true,
    // En dev, les appels /api sont redirigés vers le backend Go.
    proxy: {
      '/api': process.env.API_URL ?? 'http://localhost:8080',
      '/mcp': process.env.API_URL ?? 'http://localhost:8080',
    },
  },
}))
