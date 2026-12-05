import crypto from 'node:crypto';
import fs from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import { repository } from '../src/downloads.mjs';
import { REQUIRED_FONTS } from './shared.mjs';
import { renderPortalHtml } from './renderMainPortal.mjs';
import { renderDevPortalHtml } from './renderDevPortal.mjs';
import { validateBuiltAssets } from './validateAssets.mjs';

const __dirname = path.dirname(fileURLToPath(import.meta.url));
export const defaultRepoRoot = path.resolve(__dirname, '..', '..');

function shortHash(content) {
  return crypto.createHash('sha256').update(content, 'utf8').digest('hex').slice(0, 8);
}

export function buildSite({
  repoRoot = defaultRepoRoot,
  outDir = path.join(repoRoot, 'site', 'dist'),
  syncDocs = false,
  manifestOverride = null,
  devManifestOverride = null,
} = {}) {
  const docsSrcDir = path.join(repoRoot, 'docs-src');
  const siteDir = path.join(repoRoot, 'site');
  const fontsSrcDir = path.join(siteDir, 'fonts');

  const lmh25 = JSON.parse(fs.readFileSync(path.join(docsSrcDir, 'lmh25_fields.json'), 'utf8'));
  const guides = JSON.parse(fs.readFileSync(path.join(docsSrcDir, 'guides.json'), 'utf8'));
  const whatsNew = JSON.parse(fs.readFileSync(path.join(docsSrcDir, 'whats_new.json'), 'utf8'));
  const shortcuts = JSON.parse(fs.readFileSync(path.join(docsSrcDir, 'shortcuts.json'), 'utf8'));
  const dataUseAgreement = JSON.parse(fs.readFileSync(path.join(docsSrcDir, 'data_use_agreement.json'), 'utf8'));
  const provenance = JSON.parse(fs.readFileSync(path.join(repoRoot, 'app', 'resources', 'standards-2026-provenance.json'), 'utf8'));
  const manifest = manifestOverride ?? JSON.parse(fs.readFileSync(path.join(siteDir, 'release-manifest.json'), 'utf8'));
  const devManifestPath = path.join(siteDir, 'dev-manifest.json');
  const devManifest = devManifestOverride ?? (fs.existsSync(devManifestPath)
    ? JSON.parse(fs.readFileSync(devManifestPath, 'utf8'))
    : { schemaVersion: 1, repository, maxBuilds: 5, builds: [] });

  const css = fs.readFileSync(path.join(siteDir, 'src', 'styles.css'), 'utf8');
  const downloadsJs = fs.readFileSync(path.join(siteDir, 'src', 'downloads.mjs'), 'utf8');
  const portalDocsJs = fs.readFileSync(path.join(siteDir, 'src', 'portal-docs.mjs'), 'utf8');
  const assetVersions = {
    css: shortHash(css),
    downloads: shortHash(downloadsJs),
    portalDocs: shortHash(portalDocsJs),
  };
  const html = renderPortalHtml({
    guides,
    lmh25,
    whatsNew,
    shortcuts,
    dataUseAgreement,
    provenance,
    manifest,
    assetVersions,
  });
  const devHtml = renderDevPortalHtml({
    devManifest,
    assetVersions,
  });
  const manifestJson = JSON.stringify(manifest, null, 2) + '\n';
  const devManifestJson = JSON.stringify(devManifest, null, 2) + '\n';

  validateBuiltAssets({ html, devHtml, css, downloadsJs, portalDocsJs });

  fs.rmSync(outDir, { recursive: true, force: true });
  fs.mkdirSync(path.join(outDir, 'fonts'), { recursive: true });
  fs.mkdirSync(path.join(outDir, 'dev'), { recursive: true });

  for (const fontFile of REQUIRED_FONTS) {
    const srcFont = path.join(fontsSrcDir, fontFile);
    if (!fs.existsSync(srcFont)) {
      throw new Error(`Missing required self-hosted WOFF2 font: ${srcFont}`);
    }
    fs.copyFileSync(srcFont, path.join(outDir, 'fonts', fontFile));
  }

  const faviconSrc = fs.existsSync(path.join(siteDir, 'favicon.ico'))
    ? path.join(siteDir, 'favicon.ico')
    : path.join(repoRoot, 'app', 'frontend', 'public', 'favicon.ico');
  if (!fs.existsSync(faviconSrc)) {
    throw new Error(`Missing required favicon.ico: ${faviconSrc}`);
  }
  fs.copyFileSync(faviconSrc, path.join(outDir, 'favicon.ico'));
  const rLogoSrc = path.join(repoRoot, 'r', 'man', 'figures', 'logo.svg');
  if (fs.existsSync(rLogoSrc)) {
    fs.copyFileSync(rLogoSrc, path.join(outDir, 'r-logo.svg'));
  }

  fs.writeFileSync(path.join(outDir, 'index.html'), html, 'utf8');
  fs.writeFileSync(path.join(outDir, 'dev', 'index.html'), devHtml, 'utf8');
  fs.writeFileSync(path.join(outDir, 'styles.css'), css, 'utf8');
  fs.writeFileSync(path.join(outDir, 'downloads.mjs'), downloadsJs, 'utf8');
  fs.writeFileSync(path.join(outDir, 'portal-docs.mjs'), portalDocsJs, 'utf8');
  fs.writeFileSync(path.join(outDir, 'release-manifest.json'), manifestJson, 'utf8');
  fs.writeFileSync(path.join(outDir, 'dev-manifest.json'), devManifestJson, 'utf8');
  fs.writeFileSync(path.join(outDir, '.nojekyll'), '', 'utf8');

  if (syncDocs) {
    const docsDir = path.join(repoRoot, 'docs');
    fs.mkdirSync(path.join(docsDir, 'dev'), { recursive: true });
    fs.copyFileSync(faviconSrc, path.join(docsDir, 'favicon.ico'));
    fs.writeFileSync(path.join(docsDir, 'index.html'), html, 'utf8');
    fs.writeFileSync(path.join(docsDir, 'dev', 'index.html'), devHtml, 'utf8');
    fs.writeFileSync(path.join(docsDir, 'styles.css'), css, 'utf8');
    fs.writeFileSync(path.join(docsDir, 'downloads.mjs'), downloadsJs, 'utf8');
    fs.writeFileSync(path.join(docsDir, 'portal-docs.mjs'), portalDocsJs, 'utf8');
    fs.writeFileSync(path.join(docsDir, 'release-manifest.json'), manifestJson, 'utf8');
    fs.writeFileSync(path.join(docsDir, 'dev-manifest.json'), devManifestJson, 'utf8');
  }

  return { outDir, fonts: REQUIRED_FONTS.length };
}
