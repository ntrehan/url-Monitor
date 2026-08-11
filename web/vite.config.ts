import { defineConfig } from 'vite'
import react from '@vitejs/plugin-react'

// Built assets are embedded into the Go API binary and served under /ui/.
// See cmd/api/main.go (go:embed webdist) and cmd/api/webdist.
export default defineConfig({
  plugins: [react()],
  base: '/ui/',
  build: {
    outDir: '../cmd/api/webdist',
    emptyOutDir: true,
  },
  server: {
    proxy: {
      '/monitors': 'http://localhost:8080',
      '/alerts': 'http://localhost:8080',
      '/healthz': 'http://localhost:8080',
    },
  },
})
