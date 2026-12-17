import {defineConfig} from 'vite'
import react from '@vitejs/plugin-react'

// https://vitejs.dev/config/
export default defineConfig({
  plugins: [react()],
  // Go embeds the bundle (//go:embed all:frontend/dist in backend/), so it must live inside backend/.
  build: {
    outDir: '../backend/frontend/dist',
    emptyOutDir: true
  }
})
