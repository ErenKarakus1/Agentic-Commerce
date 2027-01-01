import { defineConfig, loadEnv } from 'vite'
import react from '@vitejs/plugin-react'

export default defineConfig(({ mode }) => {
  const env = loadEnv(mode, '.', '')
  const proxy = {
    '/api/commerce': {
      target: env.ECOMMERCE_API_TARGET || 'http://localhost:8080',
      changeOrigin: true,
      rewrite: (path: string) => path.replace(/^\/api\/commerce/, '/api/v1'),
    },
    '/api/agent': {
      target: env.AGENT_API_TARGET || 'http://localhost:8082',
      changeOrigin: true,
      rewrite: (path: string) => path.replace(/^\/api\/agent/, '/api/v1'),
    },
    '/api/payments': {
      target: env.PAYMENT_API_TARGET || 'http://localhost:8081',
      changeOrigin: true,
      rewrite: (path: string) => path.replace(/^\/api\/payments/, '/api/v1'),
    },
  }
  return {
    plugins: [react()],
    server: { port: 5173, strictPort: true, proxy },
    preview: { proxy },
  }
})
