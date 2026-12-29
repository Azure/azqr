import { defineConfig, devices } from '@playwright/test'
import { baseURL, token } from './e2e/env'

// The suite runs against hack/code/e2e_server: the real Go API with a seeded store, serving the
// built UI. `make web-e2e` builds both before running Playwright.
export default defineConfig({
  testDir: './e2e',
  fullyParallel: true,
  forbidOnly: !!process.env.CI,
  retries: process.env.CI ? 1 : 0,
  reporter: process.env.CI ? [['list'], ['html', { open: 'never' }]] : 'list',
  use: {
    baseURL,
    trace: 'retain-on-failure',
  },
  projects: [{ name: 'chromium', use: { ...devices['Desktop Chrome'] } }],
  webServer: {
    command: `../bin/e2e_server --addr ${new URL(baseURL).host} --dist ../internal/webui/dist`,
    // Unauthenticated API requests get 401, which Playwright accepts as "server is up".
    url: `${baseURL}/api/v1/info`,
    env: { AZQR_E2E_TOKEN: token },
    reuseExistingServer: !process.env.CI,
    timeout: 120_000,
  },
})
