import { defineConfig } from '@playwright/test'

export default defineConfig({
  testDir: './tests/app',
  workers: 1,
  timeout: 120_000,
  expect: { timeout: 15_000 },
  use: {
    baseURL: process.env.VYRUCHI_APP_URL || 'http://127.0.0.1:8080',
    browserName: 'chromium',
    viewport: { width: 390, height: 844 },
    locale: 'ru-RU',
  },
})
