import { defineConfig } from 'vite'
import vue from '@vitejs/plugin-vue'

export default defineConfig({
  base: '/assets/',
  plugins: [vue()],
  server: {
    port: 5173,
    proxy: {
      '/api': {
        target: 'http://127.0.0.1:8085',
        changeOrigin: true
      }
    }
  },
  build: {
    outDir: 'dist',
    assetsDir: '',          // 产物扁平化到 dist 根：dist/index-xxxx.js，避免 /assets/assets/ 双层路径
    sourcemap: false
  }
})
