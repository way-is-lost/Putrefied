import { defineConfig } from '@playwright/test';

export default defineConfig({
  testDir: './tests',
  timeout: 60_000,
  retries: 0,
  use: {
    baseURL: process.env.PUTRIFIED_E2E_URL || 'https://localhost',
    ignoreHTTPSErrors: true,
    headless: true,
    trace: 'retain-on-failure',
  },
});
