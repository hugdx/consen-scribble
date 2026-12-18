import {defineConfig, type Plugin} from 'vite'
import react from '@vitejs/plugin-react'
import {devCsp, prodCsp} from './src/csp'

// Injects the Content Security Policy (src/csp.ts): strict in the build,
// image-only under the dev server.
function csp(): Plugin {
  let policy = devCsp
  return {
    name: 'consen-csp',
    configResolved(c) {
      policy = c.command === 'build' ? prodCsp : devCsp
    },
    transformIndexHtml() {
      return [{tag: 'meta', attrs: {'http-equiv': 'Content-Security-Policy', content: policy}, injectTo: 'head-prepend'}]
    },
  }
}

// https://vitejs.dev/config/
export default defineConfig({
  plugins: [csp(), react()],
  // Go embeds the bundle (//go:embed all:frontend/dist in backend/), so it must live inside backend/.
  build: {
    outDir: '../backend/frontend/dist',
    emptyOutDir: true
  }
})
