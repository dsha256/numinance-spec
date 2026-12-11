// The binding's Playwright configuration for the recordings: Chromium, one worker, no retries, a screenshot of every failure.
// PW_CHROME names the headless shell testdata/record.sh runs with; unset, Playwright uses its own.
import { defineConfig } from 'playwright/test';

export default defineConfig({
  testDir: './tests',
  retries: 0,
  workers: 1,
  use: { browserName: 'chromium', screenshot: 'only-on-failure', launchOptions: { executablePath: process.env.PW_CHROME } },
});
