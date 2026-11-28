import { defineConfig } from '@playwright/test'

const base = process.env.VYRUCHI_BASE || '/viruchi-x5/'
const baseURL = `http://127.0.0.1:4180${base}`

export default defineConfig({
  testDir: './tests/browser',
  retries: process.env.CI ? 1 : 0,
  use: { baseURL, browserName: 'chromium' },
  webServer: {
    command: 'npm run preview -- --port 4180 --strictPort',
    url: baseURL,
    reuseExistingServer: !process.env.CI,
  },
})
