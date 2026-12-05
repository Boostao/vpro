import fs from 'node:fs';
import path from 'node:path';
import { expect, test } from '@playwright/test';

// 1x1 transparent PNG for deterministic offline raster tile stubbing.
const TRANSPARENT_PNG = Buffer.from(
  'iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNkYAAAAAYAAjCB0C8AAAAASUVORK5CYII=',
  'base64'
);

const SCREENSHOT_DIR = (process.env.VPRO_E2E_SCREENSHOT_DIR || '').trim();

function isLoopbackUrl(rawUrl) {
  try {
    const parsed = new URL(rawUrl);
    return (
      parsed.protocol === 'data:' ||
      parsed.protocol === 'blob:' ||
      parsed.hostname === '127.0.0.1' ||
      parsed.hostname === 'localhost' ||
      parsed.hostname === '[::1]'
    );
  } catch {
    return true;
  }
}

async function stubExternalNetwork(page) {
  await page.route('**/*', async (route) => {
    const url = route.request().url();
    if (isLoopbackUrl(url)) {
      await route.continue();
      return;
    }
    if (
      /server\.arcgisonline\.com|tile\.openstreetmap\.org/i.test(url) ||
      /\.(png|jpe?g|webp)(\?|$)/i.test(url)
    ) {
      await route.fulfill({
        status: 200,
        contentType: 'image/png',
        body: TRANSPARENT_PNG,
      });
      return;
    }
    if (/tileserver\.thebeczone\.ca|\.pbf(\?|$)/i.test(url)) {
      await route.fulfill({
        status: 204,
        body: '',
      });
      return;
    }
    await route.fulfill({
      status: 204,
      body: '',
    });
  });
}

function attachRuntimeWatchers(page) {
  const pageErrors = [];
  const consoleErrors = [];
  const localHttpErrors = [];

  page.on('pageerror', (err) => {
    pageErrors.push(err instanceof Error ? `${err.name}: ${err.message}` : String(err));
  });

  page.on('console', (msg) => {
    if (msg.type() === 'error') {
      consoleErrors.push(msg.text());
    }
  });

  page.on('response', (resp) => {
    const url = resp.url();
    if (!isLoopbackUrl(url)) return;
    const status = resp.status();
    if (status >= 500 || (status >= 400 && !url.includes('/pmtiles/'))) {
      localHttpErrors.push(`${status} ${resp.request().method()} ${url}`);
    }
  });

  return {
    assertClean(contextLabel) {
      expect(pageErrors, `Uncaught pageerror(s) during ${contextLabel}`).toEqual([]);
      expect(consoleErrors, `Unexpected console.error(s) during ${contextLabel}`).toEqual([]);
      expect(localHttpErrors, `Unexpected local HTTP error(s) during ${contextLabel}`).toEqual([]);
    },
  };
}

async function assertNoHorizontalOverflow(page, label) {
  const metrics = await page.evaluate(() => ({
    scrollWidth: document.documentElement.scrollWidth,
    bodyScrollWidth: document.body ? document.body.scrollWidth : 0,
    innerWidth: window.innerWidth,
  }));
  expect(
    metrics.scrollWidth,
    `Horizontal document overflow at ${label}: scrollWidth=${metrics.scrollWidth} > innerWidth=${metrics.innerWidth}`
  ).toBeLessThanOrEqual(metrics.innerWidth + 1);
}

async function assertWithinViewportWidth(locator, label) {
  await expect(locator, `${label} should be visible`).toBeVisible();
  const box = await locator.boundingBox();
  expect(box, `${label} should have a non-null bounding box`).not.toBeNull();
  const vp = locator.page().viewportSize();
  expect(box.width, `${label} width should be > 0`).toBeGreaterThan(0);
  expect(box.height, `${label} height should be > 0`).toBeGreaterThan(0);
  expect(box.x, `${label} left edge should not clip off-screen`).toBeGreaterThanOrEqual(-1);
  expect(
    box.x + box.width,
    `${label} right edge (${Math.round(box.x + box.width)}) should stay within viewport width (${vp.width})`
  ).toBeLessThanOrEqual(vp.width + 1);
}

async function maybeCaptureScreenshot(page, filename) {
  if (!SCREENSHOT_DIR) return;
  fs.mkdirSync(SCREENSHOT_DIR, { recursive: true });
  await page.screenshot({
    path: path.join(SCREENSHOT_DIR, filename),
    fullPage: false,
  });
}

test.describe('VPro Web Read-Only Smoke & Responsive Visual QA', () => {
  test('Explorer initial render, filter workflow, Plot Card drawer, Reports Display preview, and HelpService contract', async ({
    page,
  }, testInfo) => {
    const projectName = testInfo.project.name;
    const isNarrow = (page.viewportSize()?.width ?? 1440) <= 640;

    await stubExternalNetwork(page);
    const watcher = attachRuntimeWatchers(page);

    // 1. Load Map-First BECMaster Explorer
    await page.goto('/', { waitUntil: 'domcontentloaded' });

    await expect(page.locator('[data-web-becmaster-explorer]')).toBeVisible();
    await expect(page.locator('[data-web-topbar]')).toBeVisible();
    await expect(page.locator('[data-web-snapshot-badge]')).toContainText(/smoke-sample · \d{4}-\d{2}-\d{2} · 52 plots/);
    await expect(page.locator('[data-web-selected-count]')).toContainText('52 of 52');
    await expect(page.locator('[data-web-error-banner]')).toHaveCount(0);

    // Verify primary topbar navigation tabs, landmarks, and buttons are visible and unclipped
    for (const tab of ['map', 'datasheet', 'reports', 'analysis']) {
      await assertWithinViewportWidth(page.locator(`[data-web-tab="${tab}"]`), `${projectName} tab:${tab}`);
    }
    await assertWithinViewportWidth(page.locator('[data-web-filter-sidebar]'), `${projectName} filter sidebar`);
    await assertWithinViewportWidth(page.locator('[data-web-map-canvas]'), `${projectName} map canvas`);
    await assertWithinViewportWidth(page.locator('[data-web-download-card]'), `${projectName} download card`);
    await assertWithinViewportWidth(page.locator('[data-filter-apply-btn]'), `${projectName} Apply button`);
    await assertWithinViewportWidth(page.locator('[data-filter-clear-btn]'), `${projectName} Clear button`);
    await assertWithinViewportWidth(page.locator('[data-web-download-btn]'), `${projectName} Download button`);
    await assertNoHorizontalOverflow(page, `${projectName} explorer-initial`);

    if (projectName === 'desktop-1440x900') {
      await maybeCaptureScreenshot(page, 'vpro-web-desktop-1440x900-explorer.png');
    } else if (projectName === 'narrow-390x844') {
      await maybeCaptureScreenshot(page, 'vpro-web-narrow-390x844-explorer.png');
    }

    // 2. Exercise Filter Controls (select a BGC zone chip -> Apply -> verify filtered count -> Clear -> collapse/expand)
    const firstZoneChip = page.locator('[data-zone-chip]').first();
    await expect(firstZoneChip).toBeVisible();
    await firstZoneChip.click();
    await expect(page.locator('[data-active-filter-count]')).toHaveText('1');
    await page.locator('[data-filter-apply-btn]').click();
    await expect(page.locator('[data-filter-apply-btn]')).toHaveText('Apply');
    await expect(page.locator('[data-web-selected-count]')).toContainText('of 52');

    // Clear selections restores all 52 plots
    await page.locator('[data-filter-clear-btn]').click();
    await expect(page.locator('[data-web-selected-count]')).toContainText('52 of 52');
    await expect(page.locator('[data-active-filter-count]')).toHaveCount(0);

    // Collapse & expand filter panel
    await page.locator('[data-filter-collapse-btn]').click();
    if (isNarrow) {
      await expect(page.locator('[data-web-filter-sidebar] .web-filter-heading')).toBeVisible();
    }
    await assertNoHorizontalOverflow(page, `${projectName} filter-collapsed`);
    await page.locator('[data-filter-collapse-btn]').click();
    await expect(page.locator('[data-filter-apply-btn]')).toBeVisible();
    await assertNoHorizontalOverflow(page, `${projectName} filter-expanded`);

    // 3. Datasheet View & Plot Card Drawer (Classic FS882 tabs)
    await page.locator('[data-web-tab="datasheet"]').click();
    await expect(page.locator('[data-web-datasheet-view]')).toBeVisible();
    const firstOpenFormBtn = page.locator('.vpro-ds-open-plot').first();
    await expect(firstOpenFormBtn).toBeVisible();
    await assertNoHorizontalOverflow(page, `${projectName} datasheet`);

    await firstOpenFormBtn.click();
    const plotModal = page.locator('[data-field-card-modal]');
    await expect(plotModal).toBeVisible();
    await expect(plotModal.locator('[data-field-card-sheet="front"]')).toBeVisible();
    await expect(plotModal.locator('[data-field-card-sheet="back"]')).toBeVisible();

    await assertWithinViewportWidth(plotModal.locator('[data-field-card-close]'), `${projectName} plot-card close`);
    await assertWithinViewportWidth(
      plotModal.locator('[data-field-card-side="front"]'),
      `${projectName} plot-card front tab`
    );
    await assertWithinViewportWidth(
      plotModal.locator('[data-field-card-side="back"]'),
      `${projectName} plot-card back tab`
    );
    await assertWithinViewportWidth(
      plotModal.locator('[data-field-card-side="both"]'),
      `${projectName} plot-card both tab`
    );
    await assertNoHorizontalOverflow(page, `${projectName} plot-card-modal`);

    // Assert FS882 card sheets and ruled blocks never bleed past their paper borders
    const cardOverflows = await plotModal.evaluate((root) => {
      const bad = [];
      for (const el of root.querySelectorAll('.field-card-scroll, .field-card-sheets, .fc-sheet, .fc-block')) {
        if (el.clientWidth > 0 && el.scrollWidth > el.clientWidth + 2) {
          bad.push(`${el.className} (${el.scrollWidth}>${el.clientWidth})`);
        }
      }
      return bad;
    });
    expect(cardOverflows, `${projectName} plot-card internal horizontal overflow`).toEqual([]);

    // Switch Classic FS882 tabs: Front -> Back -> Crisp B&W -> Classic -> Both
    await plotModal.locator('[data-field-card-side="front"]').click();
    await expect(plotModal.locator('[data-field-card-sheet="front"]')).toBeVisible();
    await expect(plotModal.locator('[data-field-card-sheet="back"]')).toHaveCount(0);

    await plotModal.locator('[data-field-card-side="back"]').click();
    await expect(plotModal.locator('[data-field-card-sheet="back"]')).toBeVisible();
    await expect(plotModal.locator('[data-field-card-sheet="front"]')).toHaveCount(0);

    await plotModal.locator('[data-field-card-theme="bw"]').click();
    await expect(plotModal.locator('[data-paper-theme="bw"]')).toBeVisible();

    await plotModal.locator('[data-field-card-theme="classic"]').click();
    await plotModal.locator('[data-field-card-side="both"]').click();
    await expect(plotModal.locator('[data-paper-theme="classic"]')).toBeVisible();

    if (projectName === 'desktop-1440x900') {
      await maybeCaptureScreenshot(page, 'vpro-web-desktop-1440x900-plot-card.png');
    }

    await plotModal.locator('[data-field-card-close]').click();
    await expect(plotModal).toHaveCount(0);

    // 4. Reports View & HTML Display Report Preview
    await page.locator('[data-web-tab="reports"]').click();
    await expect(page.locator('[data-web-reports-view]')).toBeVisible();
    await expect(page.locator('[data-compact-report-shell]')).toBeVisible();

    const displayReportBtn = page.locator('[data-compact-display-report]');
    const exportBtn = page.locator('[data-compact-export-spreadsheet]');
    await assertWithinViewportWidth(displayReportBtn, `${projectName} Display Report button`);
    await assertWithinViewportWidth(exportBtn, `${projectName} Export Spreadsheet button`);
    await assertNoHorizontalOverflow(page, `${projectName} reports-summary-veg`);

    await displayReportBtn.click();
    const htmlModal = page.locator('[data-html-report-modal]');
    await expect(htmlModal).toBeVisible();
    await assertWithinViewportWidth(htmlModal.locator('[data-html-report-close]'), `${projectName} html-report close`);
    await assertWithinViewportWidth(htmlModal.locator('[data-html-report-save]'), `${projectName} html-report save`);
    await assertNoHorizontalOverflow(page, `${projectName} html-report-modal`);

    const reportFrame = htmlModal.locator('[data-html-report-iframe]');
    await expect(reportFrame).toBeVisible();
    const srcdoc = await reportFrame.getAttribute('srcdoc');
    expect(srcdoc && srcdoc.length, 'Rendered HTML report srcdoc should be non-empty').toBeGreaterThan(200);
    await expect(reportFrame.contentFrame().locator('body')).toContainText(/Summary Vegetation|Species|Sample/i);

    if (projectName === 'desktop-1440x900') {
      await maybeCaptureScreenshot(page, 'vpro-web-desktop-1440x900-report-preview.png');
    }

    await htmlModal.locator('[data-html-report-close]').click();
    await expect(htmlModal).toHaveCount(0);

    // Spot-check Site Unit Summary (Env) sub-tab and Analysis tab
    await page.locator('[data-web-report-tab="summary-env"]').click();
    await expect(page.locator('[data-compact-report-shell]')).toBeVisible();
    await assertNoHorizontalOverflow(page, `${projectName} reports-summary-env`);

    await page.locator('[data-web-tab="analysis"]').click();
    await expect(page.locator('[data-web-analysis-view]')).toBeVisible();
    await assertNoHorizontalOverflow(page, `${projectName} analysis-synthesis`);

    // 5. Verify live HelpService offline help bundle & guided tours RPC contract against vpro-web
    if (!isNarrow) {
      const helpCheck = await page.evaluate(async () => {
        const bundleRes = await fetch('/api/rpc/HelpService/GetHelpBundle', {
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify({ args: [] }),
        });
        const bundleJson = await bundleRes.json();
        const searchRes = await fetch('/api/rpc/HelpService/SearchHelp', {
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify({ args: ['LMH25'] }),
        });
        const searchJson = await searchRes.json();
        return {
          bundleStatus: bundleRes.status,
          tourCount: bundleJson?.result?.tours?.length ?? 0,
          guideCount: bundleJson?.result?.guides?.length ?? 0,
          fieldCount: bundleJson?.result?.fields?.length ?? 0,
          searchStatus: searchRes.status,
          searchCount: Array.isArray(searchJson?.result) ? searchJson.result.length : 0,
        };
      });
      expect(helpCheck.bundleStatus).toBe(200);
      expect(helpCheck.tourCount).toBeGreaterThanOrEqual(4);
      expect(helpCheck.guideCount).toBeGreaterThan(0);
      expect(helpCheck.fieldCount).toBeGreaterThan(0);
      expect(helpCheck.searchStatus).toBe(200);
      expect(helpCheck.searchCount).toBeGreaterThan(0);
    }

    watcher.assertClean(projectName);
  });
});
