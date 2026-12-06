'use strict';

// Browser tests: the real app in Chromium, answering from a recorded switch
// that takes writes (test/e2e/support/serve.js). npm run test:e2e
const { defineConfig, devices } = require('@playwright/test');

const PORT = Number(process.env.E2E_PORT) || 3917;

module.exports = defineConfig({
  testDir: 'test/e2e',
  // One app and one recorded switch: the tests take turns, and each starts
  // from the recording (fixtures.js).
  workers: 1,
  fullyParallel: false,
  forbidOnly: !!process.env.CI,
  retries: 0,
  timeout: 30000,
  expect: { timeout: 10000 },
  reporter: process.env.CI ? [['list'], ['html', { open: 'never' }]] : 'list',
  use: {
    baseURL: 'http://localhost:' + PORT,
    viewport: { width: 1400, height: 900 },
    trace: process.env.CI ? 'retain-on-failure' : 'off',
    screenshot: 'only-on-failure'
  },
  projects: [{ name: 'chromium', use: { ...devices['Desktop Chrome'], viewport: { width: 1400, height: 900 } } }],
  // E2E_SERVER=go: the Go server alone (test/e2e/support/serve-go.js).
  webServer: {
    command: process.env.E2E_SERVER === 'go' ? 'node test/e2e/support/serve-go.js' : 'node test/e2e/support/serve.js',
    url: 'http://localhost:' + PORT + '/api/state',
    reuseExistingServer: !process.env.CI,
    timeout: 60000,
    stdout: 'ignore',
    stderr: 'pipe'
  }
});
