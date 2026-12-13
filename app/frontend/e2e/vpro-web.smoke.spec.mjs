import fs from 'node:fs';
import path from 'node:path';
import { expect, test } from '@playwright/test';

// 1x1 transparent PNG for deterministic offline raster tile stubbing.
const TRANSPARENT_PNG = Buffer.from(
  'iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNkYAAAAAYAAjCB0C8AAAAASUVORK5CYII=',
  'base64'
);

const SCREENSHOT_DIR = (process.env.VPRO_E2E_SCREENSHOT_DIR || '').trim();

const REPORT_TABS = [
  { id: 'summary-veg', contentPattern: /Summary Vegetation|Species|Sample/i },
  { id: 'long-veg', contentPattern: /Long Vegetation|Species|Sample/i },
  { id: 'lifeform-summary', contentPattern: /Lifeform|Species|Sample/i },
  { id: 'summary-env', contentPattern: /Summary Environment|Site Unit|Sample/i },
  { id: 'long-env', contentPattern: /Long Environment|Plot|Sample/i },
  { id: 'subzone-matrix', contentPattern: /Subzone|Matrix|Hierarchy|Sample/i },
  { id: 'sus-with-plots', contentPattern: /Site Units with Plots|Site Unit|Sample/i },
];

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
  const tracker = {
    bcProxyRoads: [],
    bcProxyBasemap: [],
    bcProxyWms: [],
    externalTiles: [],
  };

  await page.route('**/*', async (route) => {
    const url = route.request().url();

    // Stub local BC tile proxy routes deterministically so offline CI never hits upstream DataBC.
    const proxyMatch = url.match(/\/maps\/bc-proxy\/(roads|basemap|wms)(?:\/|\?|$)/i);
    if (proxyMatch) {
      const kind = proxyMatch[1].toLowerCase();
      if (kind === 'roads') tracker.bcProxyRoads.push(url);
      else if (kind === 'basemap') tracker.bcProxyBasemap.push(url);
      else tracker.bcProxyWms.push(url);
      await route.fulfill({
        status: 200,
        contentType: 'image/png',
        body: TRANSPARENT_PNG,
      });
      return;
    }

    if (isLoopbackUrl(url)) {
      await route.continue();
      return;
    }
    if (/server\.arcgisonline\.com|tile\.openstreetmap\.org/i.test(url) || /\.(png|jpe?g|webp)(\?|$)/i.test(url)) {
      tracker.externalTiles.push(url);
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

  return tracker;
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
        ? ariaLabelledBy.split(/\s+/).some((id) => Boolean((document.getElementById(id)?.textContent || '').trim()))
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

async function assertNoBrokenImages(page, label) {
  const broken = await page.evaluate(() => {
    const out = [];
    for (const img of document.querySelectorAll('img')) {
      const style = getComputedStyle(img);
      if (style.display === 'none' || style.visibility === 'hidden' || img.hidden) continue;
      const rect = img.getBoundingClientRect();
      if (rect.width === 0 && rect.height === 0) continue;
      if (!img.complete || img.naturalWidth === 0) {
        out.push(img.getAttribute('src') || img.outerHTML.slice(0, 120));
      }
    }
    return out;
  });
  expect(broken, `Broken visible image(s) at ${label}`).toEqual([]);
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

async function bootWebExplorer(page) {
  const network = await stubExternalNetwork(page);
  const watcher = attachRuntimeWatchers(page);

  await page.goto('/', { waitUntil: 'domcontentloaded' });
  await expect(page.locator('[data-web-becmaster-explorer]')).toBeVisible();
  await expect(page.locator('[data-web-topbar]')).toBeVisible();
  await expect(page.locator('[data-web-snapshot-badge]')).toContainText(/smoke-sample · \d{4}-\d{2}-\d{2} · 52 plots/);
  await expect(page.locator('[data-web-selected-count]')).toContainText('52 of 52');
  await expect(page.locator('[data-web-error-banner]')).toHaveCount(0);

  return { network, watcher };
}

async function assertPlotCardDrawerFlow(page, projectName, { captureDesktopScreenshot = false } = {}) {
  const plotModal = page.locator('[data-field-card-modal]');
  await expect(plotModal).toBeVisible();
  await expect(plotModal.locator('[data-field-card-sheet="front"]')).toBeVisible();
  await expect(plotModal.locator('[data-field-card-sheet="back"]')).toBeVisible();
  await assertLiveDomA11yInvariants(page, `${projectName} plot-card-modal`);

  // Keyboard Tab focus trap stays inside the open Plot Card modal.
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
    `${projectName} plot-card front`
  );
  await assertWithinViewportWidth(plotModal.locator('[data-field-card-side="back"]'), `${projectName} plot-card back`);
  await assertWithinViewportWidth(plotModal.locator('[data-field-card-side="both"]'), `${projectName} plot-card both`);
  await assertNoHorizontalOverflow(page, `${projectName} plot-card-modal`);

  // Assert FS882 card sheets and ruled blocks never bleed past their paper borders.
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

  // Switch Classic FS882 tabs: Front -> Back -> Crisp B&W -> Classic -> Both.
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

  if (captureDesktopScreenshot && projectName === 'desktop-1440x900') {
    await maybeCaptureScreenshot(page, 'vpro-web-desktop-1440x900-plot-card.png');
  }

  // Pressing Escape closes the open Plot Card drawer and keeps focus connected.
  await page.keyboard.press('Escape');
  await expect(plotModal).toHaveCount(0);
  const focusConnectedAfterClose = await page.evaluate(() => Boolean(document.activeElement?.isConnected));
  expect(focusConnectedAfterClose, `${projectName} focus should stay connected after Escape closes Plot Card`).toBe(
    true
  );
}

test.describe('1. Map Explorer, Filters & Layers', () => {
  test('boots cleanly, renders plots, filters BGC zones, switches roads/basemap, and inspects plot card from map', async ({
    page,
  }, testInfo) => {
    const projectName = testInfo.project.name;
    const viewportWidth = page.viewportSize()?.width ?? 1440;
    const startsFilterCollapsed = viewportWidth < 1200;

    const { network, watcher } = await bootWebExplorer(page);

    // Primary topbar tabs, landmarks, and buttons are visible and unclipped.
    for (const tab of ['map', 'datasheet', 'reports', 'analysis']) {
      await assertWithinViewportWidth(page.locator(`[data-web-tab="${tab}"]`), `${projectName} tab:${tab}`);
    }
    await assertWithinViewportWidth(page.locator('[data-web-filter-sidebar]'), `${projectName} filter sidebar`);
    await assertWithinViewportWidth(page.locator('[data-web-map-canvas]'), `${projectName} map canvas`);
    await assertWithinViewportWidth(page.locator('[data-web-download-card]'), `${projectName} download card`);
    await assertWithinViewportWidth(page.locator('[data-web-download-btn]'), `${projectName} Download button`);

    // Verify MapLibre canvas rendered and HUD strip reflects the geocoded plots in view (39 of 52 Sample.db plots have coordinates).
    const mapCanvas = page.locator('[data-web-map-canvas] canvas.maplibregl-canvas');
    await expect(mapCanvas).toBeVisible();
    const canvasBox = await mapCanvas.boundingBox();
    expect(canvasBox?.width ?? 0, `${projectName} MapLibre canvas width`).toBeGreaterThan(100);
    expect(canvasBox?.height ?? 0, `${projectName} MapLibre canvas height`).toBeGreaterThan(100);
    await expect(page.locator('[data-map-hud-strip]')).toBeVisible();
    await expect(page.locator('[data-map-viewport-count]')).toContainText(/^[1-9]\d*\s*\/\s*39 plots$/);

    if (startsFilterCollapsed) {
      const filterToggle = page.locator('[data-filter-collapse-btn]');
      await expect(filterToggle).toHaveAttribute('aria-expanded', 'false');
      await assertWithinViewportWidth(filterToggle, `${projectName} Filters toggle pill`);
    } else {
      await assertWithinViewportWidth(page.locator('[data-filter-apply-btn]'), `${projectName} Apply button`);
      await assertWithinViewportWidth(page.locator('[data-filter-clear-btn]'), `${projectName} Clear button`);
    }
    await assertNoHorizontalOverflow(page, `${projectName} explorer-initial`);
    await assertLiveDomA11yInvariants(page, `${projectName} explorer-initial`);

    // Keyboard Tab focus sanity on initial Explorer topbar.
    await page.locator('[data-web-tab="map"]').focus();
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

    // Exercise BGC zone filter workflow (expand on <1200px -> select chip -> Apply -> Clear -> collapse/expand).
    if (startsFilterCollapsed) {
      await page.locator('[data-filter-collapse-btn]').click();
      await expect(page.locator('[data-filter-collapse-btn]')).toHaveAttribute('aria-expanded', 'true');
      await assertWithinViewportWidth(
        page.locator('[data-filter-apply-btn]'),
        `${projectName} Apply button (expanded)`
      );
      await assertWithinViewportWidth(
        page.locator('[data-filter-clear-btn]'),
        `${projectName} Clear button (expanded)`
      );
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

    await page.locator('[data-filter-clear-btn]').click();
    await expect(page.locator('[data-web-selected-count]')).toContainText('52 of 52');
    await expect(page.locator('[data-active-filter-count]')).toHaveCount(0);

    // Collapse filter sidebar (keeping it collapsed on <1200px so right-side layers popover stays unobstructed).
    await page.locator('[data-filter-collapse-btn]').click();
    await expect(page.locator('[data-filter-collapse-btn]')).toHaveAttribute('aria-expanded', 'false');
    await assertWithinViewportWidth(
      page.locator('[data-filter-collapse-btn]'),
      `${projectName} collapsed Filters pill`
    );
    await assertNoHorizontalOverflow(page, `${projectName} filter-collapsed`);
    if (!startsFilterCollapsed) {
      await page.locator('[data-filter-collapse-btn]').click();
      await expect(page.locator('[data-filter-collapse-btn]')).toHaveAttribute('aria-expanded', 'true');
      await expect(page.locator('[data-filter-apply-btn]')).toBeVisible();
      await assertNoHorizontalOverflow(page, `${projectName} filter-expanded`);
    }

    // Toggle BC Roads & FSRs + BGC labels + basemap switches cleanly without broken imagery or duplicate live-BGC banners.
    const layersToggle = page.locator('[data-map-layers-toggle]');
    await assertWithinViewportWidth(layersToggle, `${projectName} Map Layers toggle`);
    await layersToggle.click();

    const layersPopover = page.locator('[data-map-layers-popover]');
    await expect(layersPopover).toBeVisible();
    await assertWithinViewportWidth(layersPopover, `${projectName} Map Layers popover`);
    await assertLiveDomA11yInvariants(page, `${projectName} map-layers-open`);

    const roadsToggle = layersPopover.locator('[data-layer-toggle="bcGovRoads"]');
    await expect(roadsToggle).toBeVisible();
    await roadsToggle.check();
    await expect(roadsToggle).toBeChecked();
    await expect(layersPopover.locator('input[aria-label="BC Roads and FSRs opacity"]')).toBeVisible();
    await expect
      .poll(() => network.bcProxyRoads.length, { message: `${projectName} BC Roads & FSRs should request proxy tiles` })
      .toBeGreaterThan(0);

    const bgcLabelsToggle = layersPopover.locator('[data-layer-toggle="bgcLabels"]');
    if ((await bgcLabelsToggle.count()) > 0) {
      const initiallyChecked = await bgcLabelsToggle.isChecked();
      await bgcLabelsToggle.setChecked(!initiallyChecked);
      await expect(bgcLabelsToggle).toBeChecked({ checked: !initiallyChecked });
      await bgcLabelsToggle.setChecked(initiallyChecked);
      await expect(bgcLabelsToggle).toBeChecked({ checked: initiallyChecked });
    }

    // Basemap switching: BC Gov Topo -> Esri Topo -> Offline Neutral -> Satellite Hybrid.
    const bcGovTopoBtn = layersPopover.locator('[data-basemap-option="bc-gov-topo"]');
    await bcGovTopoBtn.click();
    await expect(bcGovTopoBtn).toHaveAttribute('aria-checked', 'true');
    await expect
      .poll(() => network.bcProxyBasemap.length, { message: `${projectName} BC Gov Topo should request proxy tiles` })
      .toBeGreaterThan(0);

    const esriTopoBtn = layersPopover.locator('[data-basemap-option="esri-topo"]');
    await esriTopoBtn.click();
    await expect(esriTopoBtn).toHaveAttribute('aria-checked', 'true');

    const offlineBtn = layersPopover.locator('[data-basemap-option="offline-neutral"]');
    await offlineBtn.click();
    await expect(offlineBtn).toHaveAttribute('aria-checked', 'true');

    const hybridBtn = layersPopover.locator('[data-basemap-option="esri-hybrid"]');
    await hybridBtn.click();
    await expect(hybridBtn).toHaveAttribute('aria-checked', 'true');

    // Close layers popover via Escape and verify no broken images or duplicate live-BGC banners.
    await page.keyboard.press('Escape');
    await expect(layersPopover).toHaveCount(0);
    await assertNoBrokenImages(page, `${projectName} map-after-layer-switches`);
    await expect(page.locator('[data-web-error-banner]')).toHaveCount(0);
    expect(
      await page.locator('[data-stage-warning-banner]').count(),
      `${projectName} should never render duplicate live-BGC warning banners`
    ).toBeLessThanOrEqual(1);

    // Search for a plot on the map and inspect its FS882 Site & Veg summary card directly from MapSearchJumpBar.
    const mapSearchInput = page.locator('[data-map-search-input]');
    await assertWithinViewportWidth(mapSearchInput, `${projectName} Map plot search input`);
    await mapSearchInput.fill('108050');
    const plotSearchOption = page.locator('[data-map-search-plot="108050"]');
    await expect(plotSearchOption).toBeVisible();
    await plotSearchOption.click();

    const plotModal = page.locator('[data-field-card-modal]');
    await expect(plotModal).toBeVisible();
    await expect(plotModal.locator('[data-field-card-sheet="front"]')).toContainText('108050');
    await expect(plotModal.locator('[data-field-card-sheet="back"]')).toBeVisible();
    await page.keyboard.press('Escape');
    await expect(plotModal).toHaveCount(0);

    watcher.assertClean(projectName);
  });
});

test.describe('2. Datasheet & Plot Card', () => {
  test('toggles compact density presets, renders clean dates, and inspects the FS882 Plot Card', async ({
    page,
  }, testInfo) => {
    const projectName = testInfo.project.name;
    const { watcher } = await bootWebExplorer(page);

    await page.locator('[data-web-tab="datasheet"]').click();
    await expect(page.locator('[data-web-datasheet-view]')).toBeVisible();
    const firstOpenFormBtn = page.locator('.vpro-ds-open-plot').first();
    await expect(firstOpenFormBtn).toBeVisible();
    await expect(page.locator('[data-datasheet-readonly-badge]')).toBeVisible();
    await assertNoHorizontalOverflow(page, `${projectName} datasheet`);
    await assertLiveDomA11yInvariants(page, `${projectName} datasheet`);

    // Density switcher defaults to Compact and transitions cleanly across Ultra / Comfortable / Compact.
    const densitySwitcher = page.locator('[data-datasheet-density-switcher]');
    const viewportEl = page.locator('[data-datasheet-density]');
    await assertWithinViewportWidth(densitySwitcher, `${projectName} datasheet density switcher`);
    await expect(viewportEl).toHaveAttribute('data-datasheet-density', 'compact');

    const ultraBtn = densitySwitcher.getByRole('button', { name: 'Ultra', exact: true });
    const compactBtn = densitySwitcher.getByRole('button', { name: 'Compact', exact: true });
    const comfortableBtn = densitySwitcher.getByRole('button', { name: 'Comfortable', exact: true });
    await expect(compactBtn).toHaveAttribute('aria-pressed', 'true');

    await ultraBtn.click();
    await expect(viewportEl).toHaveAttribute('data-datasheet-density', 'ultra');
    await expect(ultraBtn).toHaveAttribute('aria-pressed', 'true');

    await comfortableBtn.click();
    await expect(viewportEl).toHaveAttribute('data-datasheet-density', 'comfortable');
    await expect(comfortableBtn).toHaveAttribute('aria-pressed', 'true');

    await compactBtn.click();
    await expect(viewportEl).toHaveAttribute('data-datasheet-density', 'compact');
    await expect(compactBtn).toHaveAttribute('aria-pressed', 'true');
    await assertNoHorizontalOverflow(page, `${projectName} datasheet-after-density`);
    await assertLiveDomA11yInvariants(page, `${projectName} datasheet-after-density`);

    // Verify clean ISO dates without midnight timestamp clutter (00:00:00).
    const renderedDates = await page
      .locator('input.vpro-ds-cell-input[data-column="Date"]')
      .evaluateAll((inputs) => inputs.map((el) => el.value.trim()).filter(Boolean));
    expect(renderedDates.length, `${projectName} should display at least one Survey Date in _Env`).toBeGreaterThan(0);
    for (const dateText of renderedDates) {
      expect(dateText, `${projectName} Date cell should strip midnight timestamp clutter`).not.toMatch(/00:00:00/);
      expect(dateText, `${projectName} Date cell should render clean YYYY-MM-DD`).toMatch(/^\d{4}-\d{2}-\d{2}$/);
    }

    // Open FS882 Plot Card drawer and exercise tabs, themes, focus trap, and Escape dismissal.
    await firstOpenFormBtn.click();
    await assertPlotCardDrawerFlow(page, projectName, { captureDesktopScreenshot: true });

    watcher.assertClean(projectName);
  });
});

test.describe('3. Reports HTML Previews', () => {
  test('renders all 6 standard BEC report HTML previews cleanly with modal keyboard navigation', async ({
    page,
  }, testInfo) => {
    const projectName = testInfo.project.name;
    const { watcher } = await bootWebExplorer(page);

    await page.locator('[data-web-tab="reports"]').click();
    await expect(page.locator('[data-web-reports-view]')).toBeVisible();

    for (const tabSpec of REPORT_TABS) {
      await page.locator(`[data-web-report-tab="${tabSpec.id}"]`).click();
      await expect(page.locator('[data-compact-report-shell]')).toBeVisible();

      if (tabSpec.id === 'sus-with-plots') {
        await expect(page.locator('[data-sus-with-plots-report]')).toBeVisible();
        await expect(page.locator('[data-sus-plots-table]')).toBeVisible();
      }

      if (tabSpec.id === 'subzone-matrix') {
        await expect(page.locator('[data-subzone-matrix-report]')).toBeVisible();
        const hierarchySelect = page.locator('[data-web-hierarchy-select]');
        await expect(hierarchySelect).toBeVisible();
        const nonNoneValues = await hierarchySelect.evaluate((sel) =>
          Array.from(sel.options)
            .map((o) => o.value)
            .filter((v) => v && v !== 'None')
        );
        expect(
          nonNoneValues.length,
          `${projectName} should have a selectable Hierarchy for Subzone Matrix`
        ).toBeGreaterThan(0);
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

      // Verify Tab navigation across modal header controls and Escape dismissal.
      await htmlModal.locator('[data-html-report-print]').focus();
      await page.keyboard.press('Tab');
      await expect(htmlModal.locator('[data-html-report-save]')).toBeFocused();
      await page.keyboard.press('Tab');
      await expect(htmlModal.locator('[data-html-report-close]')).toBeFocused();
      await page.keyboard.press('Escape');
      await expect(htmlModal).toHaveCount(0);
    }

    watcher.assertClean(projectName);
  });
});

test.describe('4. Analysis Edatopic & Similarity', () => {
  test('renders BEC Diagnostic Synthesis, Edatopic Grid, and Pairwise Similarity interactively', async ({
    page,
  }, testInfo) => {
    const projectName = testInfo.project.name;
    const { watcher } = await bootWebExplorer(page);

    const suSelect = page.locator('[data-web-su-select]');
    await expect(suSelect).toBeVisible();
    const nonNoneSUs = await suSelect.evaluate((sel) =>
      Array.from(sel.options)
        .map((o) => o.value)
        .filter((v) => v && v !== 'None')
    );
    expect(nonNoneSUs.length, `${projectName} should have a selectable SU table for Synthesis`).toBeGreaterThan(0);
    await suSelect.selectOption(nonNoneSUs[0]);
    await expect(suSelect).toBeEnabled();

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

    watcher.assertClean(projectName);
  });
});

test.describe('5. Web Explorer Feedback Button & Keyboard Shortcuts', () => {
  test('opens FeedbackModal with sanitized diagnostics, toggles mode, copies offline report, and supports Alt+1..4, /, and Esc', async ({
    page,
  }, testInfo) => {
    const projectName = testInfo.project.name;
    await page.context().grantPermissions(['clipboard-read', 'clipboard-write']);
    const { watcher } = await bootWebExplorer(page);

    // 1. Open FeedbackModal via [data-web-feedback-button].
    const feedbackBtn = page.locator('[data-web-feedback-button]');
    await assertWithinViewportWidth(feedbackBtn, `${projectName} Feedback button`);
    await feedbackBtn.click();

    const feedbackModal = page.locator('[data-feedback-modal]');
    await expect(feedbackModal).toBeVisible();
    await expect(feedbackModal.locator('[data-feedback-title-input]')).toBeFocused();
    await assertNoHorizontalOverflow(page, `${projectName} feedback-modal`);
    await assertLiveDomA11yInvariants(page, `${projectName} feedback-modal`);

    // 2. Verify sanitized diagnostics preview contains Browser / Server Mode and ZERO PII, paths, or PlotNumbers.
    const diagDetails = feedbackModal.locator('[data-feedback-diagnostics]');
    await diagDetails.locator('summary').click();
    await expect(diagDetails).toHaveAttribute('open', '');
    const diagText = await diagDetails.innerText();
    expect(diagText, `${projectName} diagnostics should report Browser / Server Mode`).toContain(
      'Browser / Server Mode'
    );
    expect(diagText, `${projectName} diagnostics should report VPro Web Explorer stamp`).toContain('VPro Web Explorer');
    expect(diagText, `${projectName} diagnostics should report snapshot id`).toContain('smoke-sample');
    expect(diagText, `${projectName} diagnostics must not contain filesystem paths`).not.toMatch(
      /\/(?:home|Users|tmp|var|opt)\/|[A-Za-z]:\\/i
    );
    expect(diagText, `${projectName} diagnostics must not contain emails`).not.toMatch(
      /[A-Za-z0-9._%+-]+@[A-Za-z0-9.-]+\.[A-Za-z]{2,}/
    );
    expect(diagText, `${projectName} diagnostics must not contain PlotNumbers or DB filenames`).not.toMatch(
      /\b(?:00337|108050|8529670)\b|\.(?:db|accdb|mdb)\b/i
    );

    // 3. Verify Bug / Improvement toggle.
    const bugBtn = feedbackModal.locator('[data-feedback-mode="bug"]');
    const featureBtn = feedbackModal.locator('[data-feedback-mode="feature"]');
    await expect(bugBtn).toHaveAttribute('aria-pressed', 'true');
    await expect(featureBtn).toHaveAttribute('aria-pressed', 'false');

    await featureBtn.click();
    await expect(featureBtn).toHaveAttribute('aria-pressed', 'true');
    await expect(feedbackModal.locator('[data-feedback-persona-select]')).toBeVisible();

    await bugBtn.click();
    await expect(bugBtn).toHaveAttribute('aria-pressed', 'true');
    await expect(feedbackModal.locator('[data-feedback-persona-select]')).toHaveCount(0);

    // 4. Verify privacy redaction + offline report copy to clipboard.
    await feedbackModal.locator('[data-feedback-title-input]').fill('Smoke test feedback check');
    await feedbackModal
      .locator('[data-feedback-description-input]')
      .fill('Checking redaction for plot 00337 at /home/alice/Sample.db sent by alice@example.com');
    await expect(feedbackModal.locator('[data-feedback-redaction-notice]')).toBeVisible();

    await feedbackModal.locator('[data-feedback-copy-report-btn]').click();
    await expect(feedbackModal.locator('[data-feedback-action-status]')).toContainText(
      /Copied sanitized report to clipboard/i
    );

    const copiedReport = await page.evaluate(() => navigator.clipboard.readText());
    expect(copiedReport, `${projectName} copied report should include Browser / Server Mode`).toContain(
      'Browser / Server Mode'
    );
    expect(copiedReport, `${projectName} copied report should scrub PlotNumber`).toContain('[redacted-plot]');
    expect(copiedReport, `${projectName} copied report should scrub filesystem path`).toContain('[redacted-path]');
    expect(copiedReport, `${projectName} copied report should scrub email`).toContain('[redacted-email]');
    expect(copiedReport, `${projectName} copied report must not leak raw PII/paths/PlotNumbers`).not.toMatch(
      /\b00337\b|\/home\/alice|Sample\.db|alice@example\.com/i
    );

    // 5. Close FeedbackModal cleanly with Esc.
    await page.keyboard.press('Escape');
    await expect(feedbackModal).toHaveCount(0);

    // 6. Verify Alt+1..Alt+4 tab switching and / search focus.
    const blurActiveElement = () =>
      page.evaluate(() => {
        if (document.activeElement instanceof HTMLElement) {
          document.activeElement.blur();
        }
      });

    await blurActiveElement();
    await page.keyboard.press('Alt+2');
    await expect(page.locator('[data-web-tab="datasheet"]')).toHaveAttribute('aria-current', 'page');
    await expect(page.locator('[data-web-datasheet-view]')).toBeVisible();
    const datasheetSearch = page.locator('[data-web-datasheet-view] input[type="search"]');
    await expect(datasheetSearch).toBeVisible();

    await blurActiveElement();
    await page.keyboard.press('/');
    await expect(datasheetSearch).toBeFocused();

    await blurActiveElement();
    await page.keyboard.press('Alt+3');
    await expect(page.locator('[data-web-tab="reports"]')).toHaveAttribute('aria-current', 'page');
    await expect(page.locator('[data-web-reports-view]')).toBeVisible();

    await page.keyboard.press('Alt+4');
    await expect(page.locator('[data-web-tab="analysis"]')).toHaveAttribute('aria-current', 'page');
    await expect(page.locator('[data-web-analysis-view]')).toBeVisible();

    await page.keyboard.press('Alt+1');
    await expect(page.locator('[data-web-tab="map"]')).toHaveAttribute('aria-current', 'page');
    await expect(page.locator('[data-web-map-workspace]')).toBeVisible();

    await blurActiveElement();
    await page.keyboard.press('/');
    await expect(page.locator('[data-filter-collapse-btn]')).toHaveAttribute('aria-expanded', 'true');
    await expect
      .poll(() =>
        page.evaluate(() => {
          const sidebar = document.querySelector('[data-web-filter-sidebar]');
          const el = document.activeElement;
          return Boolean(sidebar && el instanceof HTMLInputElement && sidebar.contains(el));
        })
      )
      .toBe(true);

    watcher.assertClean(projectName);
  });
});

test.describe('6. HelpService & Fast Catalog RPC Smoke', () => {
  test('verifies HelpService, ContextService.ListPlotCatalog, ListAllPlotNumbers, and Plot Inspector RPC contracts', async ({
    page,
  }, testInfo) => {
    const projectName = testInfo.project.name;
    const { watcher } = await bootWebExplorer(page);

    const rpcCheck = await page.evaluate(async (sessionId) => {
      const callRpc = async (service, method, args = []) => {
        const res = await fetch(`/api/rpc/${service}/${method}`, {
          method: 'POST',
          headers: {
            'Content-Type': 'application/json',
            'X-VPro-Web-Session': sessionId,
          },
          body: JSON.stringify({ args }),
        });
        const json = await res.json();
        return { status: res.status, result: json?.result };
      };

      const [bundle, search, state] = await Promise.all([
        callRpc('HelpService', 'GetHelpBundle', []),
        callRpc('HelpService', 'SearchHelp', ['LMH25']),
        callRpc('ContextService', 'GetState', []),
      ]);

      const contextId = state.result?.contextId || '';
      const [catalog, allNumbers, inspector, plotBundle] = await Promise.all([
        callRpc('ContextService', 'ListPlotCatalog', [contextId, 2000]),
        callRpc('ContextService', 'ListAllPlotNumbers', [contextId]),
        callRpc('ClassificationService', 'GetPlotInspectorSummary', [contextId, '108050']),
        callRpc('ContextService', 'GetPlotBundle', [contextId, '108050', false]),
      ]);

      const catalogPlots = Array.isArray(catalog.result?.plots) ? catalog.result.plots : [];
      const catalogNumbers = catalogPlots.map((p) => p?.plotNumber);
      const numberList = Array.isArray(allNumbers.result) ? allNumbers.result : [];

      return {
        bundleStatus: bundle.status,
        tourCount: bundle.result?.tours?.length ?? 0,
        guideCount: bundle.result?.guides?.length ?? 0,
        fieldCount: bundle.result?.fields?.length ?? 0,
        searchStatus: search.status,
        searchCount: Array.isArray(search.result) ? search.result.length : 0,
        stateStatus: state.status,
        contextId,
        catalogStatus: catalog.status,
        catalogTotal: catalog.result?.total ?? 0,
        catalogLen: catalogPlots.length,
        catalogHasLeadingZero: catalogNumbers.includes('00337'),
        catalogHasSamplePlot: catalogNumbers.includes('108050'),
        allNumbersStatus: allNumbers.status,
        allNumbersLen: numberList.length,
        allNumbersHasLeadingZero: numberList.includes('00337'),
        allNumbersMatchesCatalog:
          numberList.length === catalogNumbers.length &&
          numberList.every((plotNum, idx) => plotNum === catalogNumbers[idx]),
        inspectorStatus: inspector.status,
        inspectorPlotNumber: inspector.result?.plotNumber ?? '',
        plotBundleStatus: plotBundle.status,
        plotBundleVegCount: plotBundle.result?.vegetation?.records?.length ?? 0,
      };
    }, `e2e-rpc-smoke-${projectName}`);

    expect(rpcCheck.bundleStatus).toBe(200);
    expect(rpcCheck.tourCount).toBeGreaterThanOrEqual(4);
    expect(rpcCheck.guideCount).toBeGreaterThan(0);
    expect(rpcCheck.fieldCount).toBeGreaterThan(0);
    expect(rpcCheck.searchStatus).toBe(200);
    expect(rpcCheck.searchCount).toBeGreaterThan(0);

    expect(rpcCheck.stateStatus).toBe(200);
    expect(rpcCheck.contextId.length).toBeGreaterThan(0);

    expect(rpcCheck.catalogStatus).toBe(200);
    expect(rpcCheck.catalogTotal).toBe(52);
    expect(rpcCheck.catalogLen).toBe(52);
    expect(rpcCheck.catalogHasLeadingZero).toBe(true);
    expect(rpcCheck.catalogHasSamplePlot).toBe(true);

    expect(rpcCheck.allNumbersStatus).toBe(200);
    expect(rpcCheck.allNumbersLen).toBe(52);
    expect(rpcCheck.allNumbersHasLeadingZero).toBe(true);
    expect(rpcCheck.allNumbersMatchesCatalog).toBe(true);

    expect(rpcCheck.inspectorStatus).toBe(200);
    expect(rpcCheck.inspectorPlotNumber).toBe('108050');
    expect(rpcCheck.plotBundleStatus).toBe(200);
    expect(rpcCheck.plotBundleVegCount).toBeGreaterThan(0);

    watcher.assertClean(projectName);
  });
});
