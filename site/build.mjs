#!/usr/bin/env node
import path from 'node:path';
import { pathToFileURL } from 'node:url';
import { buildSite, defaultRepoRoot } from './lib/buildSite.mjs';

export { escapeHtml, webExplorerURL } from './lib/shared.mjs';
export { renderPortalHtml } from './lib/renderMainPortal.mjs';
export { renderDevPortalHtml } from './lib/renderDevPortal.mjs';
export { validateBuiltAssets } from './lib/validateAssets.mjs';
export { buildSite } from './lib/buildSite.mjs';

if (process.argv[1] && import.meta.url === pathToFileURL(path.resolve(process.argv[1])).href) {
  const started = performance.now();
  const result = buildSite();
  const elapsedMs = (performance.now() - started).toFixed(1);
  console.log(`Built BC Gov VPro portal -> ${path.relative(defaultRepoRoot, result.outDir)} (${result.fonts} WOFF2 fonts) in ${elapsedMs}ms`);
}
