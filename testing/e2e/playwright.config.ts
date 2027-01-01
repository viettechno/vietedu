import { defineConfig, devices } from '@playwright/test'
import { webURL } from './src/settings'

const ci = Boolean(process.env.CI)

/** The scenarios are described in docs/vi/kiem-thu. Every title starts with the ID of its scenario. */
export default defineConfig({
  testDir: './tests',
  fullyParallel: true,
  forbidOnly: ci,
  // A test that passes only the second time is reported as flaky, and is a bug to fix.
  retries: ci ? 1 : 0,
  workers: ci ? 2 : undefined,
  reporter: ci ? [['github'], ['html', { open: 'never' }]] : [['list'], ['html', { open: 'never' }]],
  timeout: 60_000,
  expect: { timeout: 10_000 },
  use: {
    baseURL: webURL,
    // The app is used on phones first.
    ...devices['Pixel 7'],
    locale: 'vi-VN',
    timezoneId: 'Asia/Ho_Chi_Minh',
    trace: 'retain-on-failure',
    screenshot: 'only-on-failure',
  },
  projects: [{ name: 'phone' }],
})
