import { defineConfig } from '@playwright/test';

const externalBaseURL = process.env.PLAYWRIGHT_BASE_URL;

export default defineConfig({
  testDir: './e2e',
  fullyParallel: true,
  forbidOnly: !!process.env.CI,
  retries: process.env.CI ? 2 : 0,
  workers: process.env.CI ? 1 : undefined,
  reporter: 'line',
  use: {
    baseURL: externalBaseURL || 'http://localhost:3002/customer/',
    trace: 'on-first-retry',
  },
  ...(externalBaseURL
    ? {}
    : {
        webServer: {
          command: 'npm run build && npm run start',
          url: 'http://localhost:3002/customer/',
          reuseExistingServer: !process.env.CI,
          timeout: 300_000,
        },
      }),
});
