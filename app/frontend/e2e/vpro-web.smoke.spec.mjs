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

async function assertLiveDomA11yInvariants(page, label) {
  const audit = await page.evaluate(() => {
    const idCounts = new Map();
    for (const el of document.querySelectorAll('[id]')) {
      const id = (el.getAttribute('id') || '').trim();
      if (!id) continue;
      idCounts.set(id, (idCounts.get(id) || 0) + 1);
    }
    const duplicateIds = [...idCounts.entries()]
      .filter(([, count]) => count > 1)
      .map(([id, count]) => `${id} (${count}x)`);

    const unnamedButtons = [];
    for (const btn of document.querySelectorAll('button')) {
      const style = getComputedStyle(btn);
      if (style.display === 'none' || style.visibility === 'hidden' || btn.hidden) continue;
      const rect = btn.getBoundingClientRect();
      if (rect.width === 0 && rect.height === 0) continue;
      const ariaLabel = (btn.getAttribute('aria-label') || '').trim();
      const ariaLabelledBy = (btn.getAttribute('aria-labelledby') || '').trim();
      const hasLabelledBy = ariaLabelledBy
        ? ariaLabelledBy
            .split(/\s+/)
            .some((id) => Boolean((document.getElementById(id)?.textContent || '').trim()))
        : false;
      const visibleText = (btn.innerText || btn.textContent || '').replace(/\s+/g, ' ').trim();
      if (!ariaLabel && !hasLabelledBy && !visibleText) {
        unnamedButtons.push(btn.outerHTML.slice(0, 140));
      }
    }
    return { duplicateIds, unnamedButtons };
  });

  expect(audit.duplicateIds, `Duplicate non-empty DOM id(s) at ${label}`).toEqual([]);
  expect(audit.unnamedButtons, `Visible button(s) missing accessible name at ${label}`).toEqual([]);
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
    const viewportWidth = page.viewportSize()?.width ?? 1440;
    const isNarrow = viewportWidth <= 640;
    const startsFilterCollapsed = viewportWidth < 1200;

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
    if (startsFilterCollapsed) {
      const filterToggle = page.locator('[data-filter-collapse-btn]');
      await expect(filterToggle).toHaveAttribute('aria-expanded', 'false');
      await assertWithinViewportWidth(filterToggle, `${projectName} Filters toggle pill`);
    } else {
      await assertWithinViewportWidth(page.locator('[data-filter-apply-btn]'), `${projectName} Apply button`);
      await assertWithinViewportWidth(page.locator('[data-filter-clear-btn]'), `${projectName} Clear button`);
    }
    await assertWithinViewportWidth(page.locator('[data-web-download-btn]'), `${projectName} Download button`);
    await assertNoHorizontalOverflow(page, `${projectName} explorer-initial`);
    await assertLiveDomA11yInvariants(page, `${projectName} explorer-initial`);

    // Keyboard Tab focus sanity on initial Explorer topbar
    const mapTabBtn = page.locator('[data-web-tab="map"]');
    await mapTabBtn.focus();
    await page.keyboard.press('Tab');
    const focusedAfterTab = await page.evaluate(() => {
      const el = document.activeElement;
      return Boolean(el && el !== document.body && el.isConnected);
    });
    expect(focusedAfterTab, `${projectName} Tab focus should land on a connected interactive control`).toBe(true);

    if (projectName === 'desktop-1440x900') {
      await maybeCaptureScreenshot(page, 'vpro-web-desktop-1440x900-explorer.png');
    } else if (projectName === 'narrow-390x844') {
      await maybeCaptureScreenshot(page, 'vpro-web-narrow-390x844-explorer.png');
    }

    // 2. Exercise Filter Controls (expand floating filter card on <1200px viewports -> select a BGC zone chip -> Apply -> verify filtered count -> Clear -> collapse/expand)
    if (startsFilterCollapsed) {
      await page.locator('[data-filter-collapse-btn]').click();
      await expect(page.locator('[data-filter-collapse-btn]')).toHaveAttribute('aria-expanded', 'true');
      await assertWithinViewportWidth(page.locator('[data-filter-apply-btn]'), `${projectName} Apply button (expanded)`);
      await assertWithinViewportWidth(page.locator('[data-filter-clear-btn]'), `${projectName} Clear button (expanded)`);
      await assertNoHorizontalOverflow(page, `${projectName} filter-opened`);
      await assertLiveDomA11yInvariants(page, `${projectName} filter-opened`);
    }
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
    await expect(page.locator('[data-filter-collapse-btn]')).toHaveAttribute('aria-expanded', 'false');
    await assertWithinViewportWidth(page.locator('[data-filter-collapse-btn]'), `${projectName} collapsed Filters pill`);
    await assertNoHorizontalOverflow(page, `${projectName} filter-collapsed`);
    await page.locator('[data-filter-collapse-btn]').click();
    await expect(page.locator('[data-filter-collapse-btn]')).toHaveAttribute('aria-expanded', 'true');
    await expect(page.locator('[data-filter-apply-btn]')).toBeVisible();
    await assertNoHorizontalOverflow(page, `${projectName} filter-expanded`);

    // 3. Datasheet View & Plot Card Drawer (Classic FS882 tabs)
    await page.locator('[data-web-tab="datasheet"]').click();
    await expect(page.locator('[data-web-datasheet-view]')).toBeVisible();
    const firstOpenFormBtn = page.locator('.vpro-ds-open-plot').first();
    await expect(firstOpenFormBtn).toBeVisible();
    await assertNoHorizontalOverflow(page, `${projectName} datasheet`);
    await assertLiveDomA11yInvariants(page, `${projectName} datasheet`);

    await firstOpenFormBtn.click();
    const plotModal = page.locator('[data-field-card-modal]');
    await expect(plotModal).toBeVisible();
    await expect(plotModal.locator('[data-field-card-sheet="front"]')).toBeVisible();
    await expect(plotModal.locator('[data-field-card-sheet="back"]')).toBeVisible();
    await assertLiveDomA11yInvariants(page, `${projectName} plot-card-modal`);

    // Keyboard Tab focus trap stays inside the open Plot Card modal
    await expect
      .poll(() =>
        page.evaluate(() => {
          const modal = document.querySelector('[data-field-card-modal]');
          return Boolean(modal && document.activeElement && modal.contains(document.activeElement));
        })
      )
      .toBe(true);
    for (let step = 0; step < 6; step += 1) {
      await page.keyboard.press('Tab');
      const stayedInside = await page.evaluate(() => {
        const modal = document.querySelector('[data-field-card-modal]');
        return Boolean(modal && document.activeElement && modal.contains(document.activeElement));
      });
      expect(stayedInside, `${projectName} Plot Card Tab step ${step + 1} escaped modal`).toBe(true);
    }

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

    // Pressing Escape closes the open Plot Card drawer and keeps focus connected
    await page.keyboard.press('Escape');
    await expect(plotModal).toHaveCount(0);
    const focusConnectedAfterPlotCardClose = await page.evaluate(() => Boolean(document.activeElement?.isConnected));
    expect(focusConnectedAfterPlotCardClose, `${projectName} focus should stay connected after Escape closes Plot Card`).toBe(
      true
    );

    // 4. Reports View — verify all 6 BEC report tabs render & preview cleanly + Escape closes HTML Report modal
    await page.locator('[data-web-tab="reports"]').click();
    await expect(page.locator('[data-web-reports-view]')).toBeVisible();

    const reportTabs = [
      { id: 'summary-veg', contentPattern: /Summary Vegetation|Species|Sample/i },
      { id: 'long-veg', contentPattern: /Long Vegetation|Species|Sample/i },
      { id: 'lifeform-summary', contentPattern: /Lifeform|Species|Sample/i },
      { id: 'summary-env', contentPattern: /Summary Environment|Site Unit|Sample/i },
      { id: 'long-env', contentPattern: /Long Environment|Plot|Sample/i },
      { id: 'subzone-matrix', contentPattern: /Subzone|Matrix|Hierarchy|Sample/i },
    ];

    for (const tabSpec of reportTabs) {
      await page.locator(`[data-web-report-tab="${tabSpec.id}"]`).click();
      await expect(page.locator('[data-compact-report-shell]')).toBeVisible();

      if (tabSpec.id === 'subzone-matrix') {
        await expect(page.locator('[data-subzone-matrix-report]')).toBeVisible();
        const hierarchySelect = page.locator('[data-web-hierarchy-select]');
        await expect(hierarchySelect).toBeVisible();
        const nonNoneValues = await hierarchySelect.evaluate((sel) =>
          Array.from(sel.options)
            .map((o) => o.value)
            .filter((v) => v && v !== 'None')
        );
        expect(nonNoneValues.length, `${projectName} should have a selectable Hierarchy for Subzone Matrix`).toBeGreaterThan(0);
        await hierarchySelect.selectOption(nonNoneValues[0]);
      }

      const displayReportBtn = page.locator('[data-compact-display-report]');
      const exportBtn = page.locator('[data-compact-export-spreadsheet]');
      await expect(displayReportBtn, `${projectName} ${tabSpec.id} Display Report should be enabled`).toBeEnabled();
      await assertWithinViewportWidth(displayReportBtn, `${projectName} ${tabSpec.id} Display Report button`);
      await assertWithinViewportWidth(exportBtn, `${projectName} ${tabSpec.id} Export Spreadsheet button`);
      await assertNoHorizontalOverflow(page, `${projectName} reports-${tabSpec.id}`);
      await assertLiveDomA11yInvariants(page, `${projectName} reports-${tabSpec.id}`);

      await displayReportBtn.click();
      const htmlModal = page.locator('[data-html-report-modal]');
      await expect(htmlModal).toBeVisible();
      await assertWithinViewportWidth(
        htmlModal.locator('[data-html-report-close]'),
        `${projectName} ${tabSpec.id} html-report close`
      );
      await assertWithinViewportWidth(
        htmlModal.locator('[data-html-report-save]'),
        `${projectName} ${tabSpec.id} html-report save`
      );
      await assertNoHorizontalOverflow(page, `${projectName} ${tabSpec.id} html-report-modal`);
      await assertLiveDomA11yInvariants(page, `${projectName} ${tabSpec.id} html-report-modal`);

      const reportFrame = htmlModal.locator('[data-html-report-iframe]');
      await expect(reportFrame).toBeVisible();
      const srcdoc = await reportFrame.getAttribute('srcdoc');
      expect(srcdoc && srcdoc.length, `${tabSpec.id} HTML report srcdoc should be non-empty`).toBeGreaterThan(200);
      await expect(reportFrame.contentFrame().locator('body')).toContainText(tabSpec.contentPattern);

      if (tabSpec.id === 'summary-veg' && projectName === 'desktop-1440x900') {
        await maybeCaptureScreenshot(page, 'vpro-web-desktop-1440x900-report-preview.png');
      }

      // Verify Tab navigation across modal header controls and Escape dismissal
      await htmlModal.locator('[data-html-report-print]').focus();
      await page.keyboard.press('Tab');
      await expect(htmlModal.locator('[data-html-report-save]')).toBeFocused();
      await page.keyboard.press('Tab');
      await expect(htmlModal.locator('[data-html-report-close]')).toBeFocused();
      await page.keyboard.press('Escape');
      await expect(htmlModal).toHaveCount(0);
    }

    // 5. Analysis View — Synthesis Matrix, Pairwise Similarity & Edatopic Grid keyboard accessibility
    const suSelect = page.locator('[data-web-su-select]');
    await expect(suSelect).toBeVisible();
    const nonNoneSUs = await suSelect.evaluate((sel) =>
      Array.from(sel.options)
        .map((o) => o.value)
        .filter((v) => v && v !== 'None')
    );
    expect(nonNoneSUs.length, `${projectName} should have a selectable SU table for Synthesis`).toBeGreaterThan(0);
    await suSelect.selectOption(nonNoneSUs[0]);

    await page.locator('[data-web-tab="analysis"]').click();
    await expect(page.locator('[data-web-analysis-view]')).toBeVisible();
    const edatopicTab = page.getByRole('tab', { name: /Edatopic Grid/i });
    const similarityTab = page.getByRole('tab', { name: /Pairwise Similarity/i });
    await expect(edatopicTab).toBeVisible();
    await expect(similarityTab).toBeVisible();
    await assertNoHorizontalOverflow(page, `${projectName} analysis-synthesis`);
    await assertLiveDomA11yInvariants(page, `${projectName} analysis-synthesis`);

    await edatopicTab.click();
    const firstEdaBtn = page.locator('.eda-cell-btn').first();
    await expect(firstEdaBtn).toBeVisible();
    await expect(firstEdaBtn).toHaveAttribute('aria-label', /rSMR .*rSNR /);
    await firstEdaBtn.focus();
    await page.keyboard.press('Enter');
    await expect(firstEdaBtn).toHaveAttribute('aria-pressed', 'true');
    await assertLiveDomA11yInvariants(page, `${projectName} analysis-edatopic`);
    if (projectName === 'desktop-1440x900') {
      await maybeCaptureScreenshot(page, 'vpro-web-desktop-1440x900-analysis-edatopic.png');
    }

    await similarityTab.click();
    const firstSimBtn = page.locator('.sim-cell-btn').first();
    await expect(firstSimBtn).toBeVisible();
    await expect(firstSimBtn).toHaveAttribute('aria-label', /Compare .+ and .+:/);
    await firstSimBtn.focus();
    await page.keyboard.press('Enter');
    await expect(firstSimBtn).toHaveAttribute('aria-pressed', 'true');
    await assertLiveDomA11yInvariants(page, `${projectName} analysis-similarity`);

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
