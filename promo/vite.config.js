import { defineConfig } from 'vite'
import { fileURLToPath } from 'node:url'

export default defineConfig({
  base: process.env.VYRUCHI_BASE || '/viruchi-x5/',
  server: {
    fs: {
      allow: [
        fileURLToPath(new URL('./', import.meta.url)),
        fileURLToPath(new URL('../docs/demo/scenarios.json', import.meta.url)),
        fileURLToPath(new URL('../docs/screenshots/', import.meta.url)),
        fileURLToPath(new URL('../backend/internal/orders/infrastructure/demo_routes.json', import.meta.url)),
      ],
    },
  },
})
