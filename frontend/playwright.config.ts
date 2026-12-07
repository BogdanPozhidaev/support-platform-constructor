import { defineConfig, devices } from '@playwright/test'

const live = process.env.SUPPORT_WEB_LIVE === '1'
const preview = process.env.SUPPORT_WEB_PREVIEW === '1'
const port = live ? 4177 : preview ? 4178 : 4176
const url = 'http://127.0.0.1:' + port

export default defineConfig({
  testDir: './e2e',
  outputDir: live ? 'test-results/live' : preview ? 'test-results/preview' : 'test-results/fixtures',
  use: { baseURL: url, ...devices['Desktop Chrome'], trace: 'retain-on-failure' },
  webServer: {
    command: 'npm run ' + (preview ? 'preview' : 'dev') + ' -- --port ' + port + ' --strictPort',
    url,
    reuseExistingServer: false,
  },
  reporter: 'list',
})
