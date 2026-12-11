import os from 'node:os';
import path from 'node:path';
import { defineConfig } from '@playwright/test';

const baseURL = process.env.VPRO_E2E_BASE_URL || 'http://127.0.0.1:18080';
const outputDir = (process.env.VPRO_E2E_OUTPUT_DIR || '').trim() || path.join(os.tmpdir(), 'vpro-playwright-results');
const isDesktopMode = process.env.VPRO_E2E_MODE === 'desktop';

const chromiumLaunchOptions = {
  headless: true,
  args: [
    '--use-gl=angle',
    '--use-angle=swiftshader',
    '--enable-unsafe-swiftshader',
    '--ignore-gpu-blocklist',
    '--no-sandbox',
  ],
};

const projects = isDesktopMode
  ? [
      {
        name: 'desktop-1440x900',
        use: { viewport: { width: 1440, height: 900 } },
      },
    ]
  : [
      {
        name: 'desktop-1440x900',
        use: { viewport: { width: 1440, height: 900 } },
      },
      {
        name: 'laptop-1366x768',
        use: { viewport: { width: 1366, height: 768 } },
      },
      {
        name: 'tablet-1024x768',
        use: { viewport: { width: 1024, height: 768 } },
      },
      {
        name: 'narrow-390x844',
        use: { viewport: { width: 390, height: 844 } },
      },
    ];

export default defineConfig({
  testDir: '.',
  testMatch: isDesktopMode ? 'vpro-desktop.e2e.spec.mjs' : 'vpro-web.smoke.spec.mjs',
  outputDir,
  timeout: 45_000,
  expect: {
    timeout: 15_000,
  },
  fullyParallel: true,
  workers: process.env.CI ? 2 : 4,
  retries: process.env.CI ? 1 : 0,
  reporter: [['list']],
  use: {
    baseURL,
    browserName: 'chromium',
    launchOptions: chromiumLaunchOptions,
    locale: 'en-CA',
    timezoneId: 'America/Vancouver',
    reducedMotion: 'reduce',
    trace: 'on-first-retry',
    screenshot: 'only-on-failure',
    video: 'off',
  },
  projects,
});
