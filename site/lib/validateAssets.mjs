import { assetLinks } from '../src/downloads.mjs';
import { webExplorerURL } from './shared.mjs';

const FORBIDDEN_PATTERNS = Object.freeze([
  [/cdn\.tailwindcss\.com/i, 'Tailwind Play CDN'],
  [/api\.github\.com/i, 'runtime GitHub REST API URL'],
  [/fonts\.googleapis\.com|fonts\.gstatic\.com/i, 'external Google Fonts CDN'],
  [/Wails Edition/i, 'internal "Wails Edition" label'],
  [/vprouser\.ca/i, 'inaccurate "vprouser.ca" domain'],
  [/VPRO 6\.x/i, 'inaccurate "VPRO 6.x" version name'],
  [/vpro-wails\.app/i, 'legacy "vpro-wails.app" bundle name'],
]);

export function validateBuiltAssets({ html, devHtml = '', css, downloadsJs, portalDocsJs }) {
  const combined = [html, devHtml, css, downloadsJs, portalDocsJs].join('\n');
  const emojiMatch = combined.match(/\p{Extended_Pictographic}/u);
  if (emojiMatch) {
    throw new Error(`Forbidden emoji character detected in portal output: ${emojiMatch[0]}`);
  }
  for (const [pattern, description] of FORBIDDEN_PATTERNS) {
    if (pattern.test(combined)) {
      throw new Error(`Forbidden ${description} found in compiled portal.`);
    }
  }
  if (!css.includes('--vpro-navy') || !css.includes('--vpro-forest') || !css.includes('--vpro-gold')) {
    throw new Error('Compiled CSS is missing synchronized --vpro-* design tokens.');
  }
  if (!html.includes('data-vpro-crest="topbar"')) {
    throw new Error('Compiled HTML is missing canonical Shield + Conifer Tree VPro crest SVG.');
  }
  const tableCount = (html.match(/<table class="bcgov-table"/g) || []).length;
  const scrollWrapCount = (html.match(/<div class="table-scroll(?:\s+[^"]*)?">\s*<table class="bcgov-table"/g) || []).length;
  if (tableCount === 0 || tableCount !== scrollWrapCount) {
    throw new Error(`Expected every .bcgov-table (${tableCount}) to be wrapped in .table-scroll (${scrollWrapCount}).`);
  }
  if (devHtml) {
    if (!devHtml.includes('data-vpro-crest="topbar"')) {
      throw new Error('Compiled dev/index.html is missing canonical Shield + Conifer Tree VPro crest SVG.');
    }
    if (!devHtml.includes('id="card-web-explorer-dev"') || !devHtml.includes(webExplorerURL)) {
      throw new Error('Compiled dev/index.html is missing VPro Web Explorer (Preview) link.');
    }
    if (!devHtml.includes('id="nav-feedback-link"') || !devHtml.includes('id="dev-notice-feedback-link"')) {
      throw new Error('Compiled dev/index.html is missing Send Feedback links.');
    }
    const devTableCount = (devHtml.match(/<table class="bcgov-table"/g) || []).length;
    const devWrapCount = (devHtml.match(/<div class="table-scroll(?:\s+[^"]*)?">\s*<table class="bcgov-table"/g) || []).length;
    if (devTableCount !== devWrapCount) {
      throw new Error(`Expected every .bcgov-table in dev/index.html (${devTableCount}) to be wrapped in .table-scroll (${devWrapCount}).`);
    }
  }
  const uniqueIds = [
    ...Object.keys(assetLinks),
    'detected-platform-label',
    'detected-platform-name',
    'platform-switcher',
    'plat-btn-win-amd64',
    'plat-btn-win-arm64',
    'plat-btn-mac-universal',
    'plat-btn-linux-amd64',
    'plat-btn-linux-arm64',
    'primary-download-btn',
    'primary-download-text',
    'release-version-tag',
    'download-status',
    'card-windows',
    'card-macos',
    'card-linux',
    'card-web-explorer',
    'web-explorer-link',
    'channel-btn-stable',
    'channel-btn-preview',
    'nav-feedback-link',
  ];
  for (const id of uniqueIds) {
    const matches = html.match(new RegExp(`id="${id}"`, 'g')) || [];
    if (matches.length !== 1) {
      throw new Error(`Expected id="${id}" exactly once in index.html, found ${matches.length}.`);
    }
  }
}
