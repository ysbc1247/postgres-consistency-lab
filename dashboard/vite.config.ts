import { defineConfig, loadEnv } from 'vite'
import react from '@vitejs/plugin-react'

export default defineConfig(({ mode }) => ({
  plugins: [react()],
  server: {
    port: 15174,
    strictPort: true,
    proxy: {
      '/api': {
        target: loadEnv(mode, '.', '').VITE_API_PROXY_TARGET ?? 'http://host.docker.internal:18082',
        changeOrigin: false,
      },
    },
  },
}))
