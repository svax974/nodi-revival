import { defineConfig } from 'vite'
import react from '@vitejs/plugin-react'

const emulator = process.env.NODI_LCD_PROXY

export default defineConfig({
  plugins: [react()],
  server: {
    proxy: {
      '/api': process.env.NODI_API_PROXY ?? 'http://127.0.0.1:8787',
      ...(emulator ? { '^/screen(?:[/?]|$)': { target: emulator, changeOrigin: false } } : {}),
    },
  },
})
