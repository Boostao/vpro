import { reviewManifest } from '../src/downloads.mjs';
import { deriveStandardsSummary, escapeHtml, feedbackChooseURL, ICONS, repoURL, webExplorerURL } from './shared.mjs';
import { renderDownloadsSection, renderInstallationSection } from './renderDownloadsSection.mjs';
import { renderDocumentationSection } from './renderDocsSection.mjs';

function renderMigrationSection() {
  return `    <section id="migration" class="section section-white" aria-labelledby="migration-heading">
      <div class="container">
        <div class="section-header">
          <h2 id="migration-heading">Migrating from VPro 64</h2>
          <p>Move existing Microsoft Access (<code>.accdb</code> / <code>.mdb</code>) ecological plot archives from <code>vuser.ca</code> VPro 64 workflows into VPro 2.0 in three steps.</p>
        </div>
        <div class="three-col-grid">
          <div class="card">
            <div>
              <span class="card-step-num">1</span>
              <h3>1. Install VPro 2.0 — No Access Needed</h3>
              <p>Install a self-contained desktop app that saves plots directly in fast, reliable VPro project files (<code>.db</code>). Eliminates 32-bit vs. 64-bit Microsoft Access driver conflicts on Ministry Windows 11 workstations.</p>
            </div>
            <a href="#downloads">Choose workstation package</a>
          </div>
          <div class="card">
            <div>
              <span class="card-step-num">2</span>
              <h3>2. Import Existing .accdb / .mdb Projects</h3>
              <p>Import legacy VPro 64 databases (including 71,000+ plot <code>BECMaster</code> archives) directly into VPro 2.0 project files with full audit history and an import quarantine log for any unmatched rows.</p>
            </div>
            <a href="#doc-migrating-from-vpro64">Read VPro 64 migration guide</a>
          </div>
          <div class="card">
            <div>
              <span class="card-step-num">3</span>
              <h3>3. Check Standards &amp; Publish Reports</h3>
              <p>Check plots against built-in <code>BECdb v13 (2026)</code>, <code>BCPlantTaxonomy v19 (2026)</code>, and <code>LMH25 (2023)</code> rules, run live BEC differential synthesis, browse live BGC maps with offline field caching, and export <code>VPro64 (.db)</code>, <code>.xlsx</code>, <code>.gpkg</code>, <code>TurboVeg 3</code>, or R <code>.rds</code>.</p>
            </div>
            <a href="#doc-standards-and-interchange">Explore standards &amp; exports</a>
          </div>
        </div>
      </div>
    </section>`;
}

function renderDataUseAgreementSection(dataUseAgreement) {
  const clausesHtml = dataUseAgreement.clauses.map(clause => `
          <li class="clause-item">${escapeHtml(clause)}</li>`).join('');

  return `    <section id="data-use-agreement" class="section section-white" aria-labelledby="dua-heading">
      <div class="container">
        <div class="section-header">
          <h2 id="dua-heading">${escapeHtml(dataUseAgreement.title)}</h2>
          <p><strong>Custodial Authority:</strong> ${escapeHtml(dataUseAgreement.authority)} · <a href="${escapeHtml(dataUseAgreement.sourceUrl)}" target="_blank" rel="noopener noreferrer">Official BECWeb Policy Source</a></p>
        </div>

        <div class="citation-callout">
          <div class="doc-card-header">
            <strong>Mandatory Attribution &amp; Database Version Citation</strong>
            <div class="doc-meta-badges">
              <span id="copy-citation-status" class="asset-size" aria-live="polite"></span>
              <button type="button" id="copy-citation-btn" class="copy-btn">Copy Citation</button>
            </div>
          </div>
          <p id="mandatory-citation-text" class="mono citation-text">${escapeHtml(dataUseAgreement.citation)}</p>
        </div>

        <ol class="clauses-list">
          ${clausesHtml}
        </ol>
      </div>
    </section>`;
}

function renderChangelogSection(whatsNew, standards) {
  const changelogRowsHtml = whatsNew.map(entry => {
    const badgeClass = entry.channel === 'stable' ? 'status-verified' : 'status-preview';
    const items = (entry.highlights || []).map(h => `<li>${escapeHtml(h)}</li>`).join('');
    return `
              <tr>
                <td class="mono"><strong>v${escapeHtml(entry.version)}</strong></td>
                <td class="mono">${escapeHtml(entry.date)}</td>
                <td><span class="${badgeClass}">${escapeHtml(entry.channel)}</span></td>
                <td><ul class="rules-list">${items}</ul></td>
              </tr>`;
  }).join('');

  return `    <section id="changelog" class="section" aria-labelledby="changelog-heading">
      <div class="container">
        <div class="section-header">
          <h2 id="changelog-heading">Release History &amp; Standards Versions</h2>
          <p>Version history for VPro alongside the built-in 2026 BEC reference standards and verification checksums.</p>
        </div>

        <div class="table-scroll table-scroll-spaced">
          <table class="bcgov-table">
            <thead>
              <tr>
                <th>Version</th>
                <th>Date</th>
                <th>Channel</th>
                <th>Highlights &amp; Updates</th>
              </tr>
            </thead>
            <tbody>${changelogRowsHtml}
            </tbody>
          </table>
        </div>

        <div class="table-scroll">
          <table class="bcgov-table">
            <thead>
              <tr>
                <th>Built-in 2026 Reference Standard</th>
                <th>Release Stamp</th>
                <th>SHA-256 Checksum</th>
              </tr>
            </thead>
            <tbody>
              <tr>
                <td><strong>BECdb Master Classification</strong></td>
                <td class="mono">BECdb_v13_2026 (2026-05-28)</td>
                <td class="mono sha-digest-cell">${escapeHtml(standards.becSha256)}</td>
              </tr>
              <tr>
                <td><strong>B.C. Provincial Plant Taxonomy</strong></td>
                <td class="mono">BCPlantTaxonomy v19 (2026-02-09)</td>
                <td class="mono sha-digest-cell">${escapeHtml(standards.taxonomySha256)}</td>
              </tr>
              <tr>
                <td><strong>Built-in Reference Lists</strong></td>
                <td class="mono">VLists.db</td>
                <td class="mono sha-digest-cell">${escapeHtml(standards.vlistsSha256)}</td>
              </tr>
            </tbody>
          </table>
        </div>
      </div>
    </section>`;
}

export function renderPortalHtml({
  guides,
  lmh25,
  whatsNew,
  shortcuts,
  dataUseAgreement,
  provenance,
  manifest,
  assetVersions = {},
}) {
  const reviewedManifest = reviewManifest(manifest);
  if (!Array.isArray(dataUseAgreement?.clauses) || dataUseAgreement.clauses.length !== 9) {
    throw new Error(`Expected 9 BECWeb Data Use Agreement clauses, got ${dataUseAgreement?.clauses?.length}`);
  }
  const standards = deriveStandardsSummary(provenance);
  const fields = Array.isArray(lmh25?.fields) ? lmh25.fields : [];
  const decisionKeys = Array.isArray(lmh25?.decisionKeys) ? lmh25.decisionKeys : [];

  const cssHref = assetVersions.css ? `./styles.css?v=${encodeURIComponent(assetVersions.css)}` : './styles.css';
  const downloadsSrc = assetVersions.downloads ? `./downloads.mjs?v=${encodeURIComponent(assetVersions.downloads)}` : './downloads.mjs';
  const portalDocsSrc = assetVersions.portalDocs ? `./portal-docs.mjs?v=${encodeURIComponent(assetVersions.portalDocs)}` : './portal-docs.mjs';

  return `<!DOCTYPE html>
<html lang="en">
<head>
  <meta charset="UTF-8">
  <meta name="viewport" content="width=device-width, initial-scale=1.0">
  <title>VPro — VENUS (Vegetation and Environment NexUS) Professional | B.C. Ministry of Forests BEC Program</title>
  <meta name="description" content="Official release portal, LMH25 (2023) field reference, and BECWeb Data Use Agreement for VPro (VENUS — Vegetation and Environment NexUS — Professional), B.C. Ministry of Forests, Research Branch — Biogeoclimatic Ecosystem Classification (BEC) Program.">
  <link rel="icon" href="./favicon.ico" sizes="any">
  <link rel="stylesheet" href="${cssHref}">
</head>
<body>
  <a class="skip-link" href="#main-content">Skip to main content</a>

  <header class="bcgov-header">
    <div class="container bcgov-header-inner">
      <a class="bcgov-brand" href="#main-content">
        <span class="bcgov-crest">${ICONS.crest}</span>
        <span>
          <span class="bcgov-brand-title">
            <span>VPro</span>
            <span class="bec-badge">BEC Program</span>
          </span>
          <span class="bcgov-brand-subtitle">B.C. Ministry of Forests · Research Branch · Biogeoclimatic Ecosystem Classification</span>
        </span>
      </a>
      <nav class="bcgov-nav" aria-label="Primary navigation">
        <a href="#downloads">Downloads</a>
        <a href="./dev/">Dev Builds</a>
        <a href="${escapeHtml(webExplorerURL)}" target="_blank" rel="noopener noreferrer">Web Explorer</a>
        <a href="./r/">R Companion Package</a>
        <a href="#migration">Migrating from VPro 64</a>
        <a href="#installation">Checksum &amp; Setup</a>
        <a href="#documentation">User Guide &amp; LMH25</a>
        <a href="#data-use-agreement">Data Use Agreement</a>
        <a href="#changelog">Release History</a>
        <a href="https://www.for.gov.bc.ca/hre/becweb/" target="_blank" rel="noopener noreferrer">BECWeb</a>
        <a href="${escapeHtml(repoURL)}" target="_blank" rel="noopener noreferrer">${ICONS.github} GitHub</a>
        <a id="nav-feedback-link" class="nav-feedback-btn" href="${escapeHtml(feedbackChooseURL)}" target="_blank" rel="noopener noreferrer" data-portal-feedback-link>${ICONS.feedback}<span>Send Feedback</span></a>
      </nav>
    </div>
  </header>

  <main id="main-content">
    <section class="hero-section" aria-labelledby="hero-heading">
      <div class="container hero-grid">
        <div>
          <div class="hero-eyebrow">
            ${ICONS.shield}
            <span>Successor to VPro 64 at vuser.ca</span>
          </div>
          <h1 id="hero-heading">VPro — VENUS (Vegetation and Environment NexUS) Professional</h1>
          <p class="hero-lead">
            Official cross-platform desktop software for ecological plot entry, field validation, classification, and synthesis for the
            <strong>B.C. Ministry of Forests, Research Branch — Biogeoclimatic Ecosystem Classification (BEC) Program</strong>.
            Runs standalone on Windows, macOS, and Linux with self-contained project files—no Microsoft Access needed.
          </p>
          <div class="standards-strip" aria-label="Bundled 2026 Provincial Reference Standards">
            <span class="standard-pill" title="SHA-256: ${escapeHtml(standards.becSha256)}">
              <span>Master BEC:</span>
              <strong id="standard-bec-version">${escapeHtml(standards.becVersion)}</strong>
            </span>
            <span class="standard-pill" title="SHA-256: ${escapeHtml(standards.taxonomySha256)}">
              <span>Taxonomy:</span>
              <strong id="standard-taxonomy-version">${escapeHtml(standards.taxonomyVersion)}</strong>
            </span>
            <span class="standard-pill">
              <span>Field Manual:</span>
              <strong id="standard-lmh25-version">${escapeHtml(standards.lmh25Edition)}</strong>
            </span>
          </div>
        </div>

        <div class="download-panel" aria-label="Recommended Desktop Package">
          <div class="channel-bar">
            <span id="release-channel-badge" class="channel-bar-label">Official Stable Channel</span>
            <div id="channel-switcher" class="channel-switcher" role="group" aria-label="Select release channel">
              <button type="button" id="channel-btn-stable" class="channel-btn is-active" data-channel="stable" aria-pressed="true">Stable</button>
              <button type="button" id="channel-btn-preview" class="channel-btn" data-channel="preview" aria-pressed="false">Preview / UAT</button>
            </div>
          </div>

          <div id="detected-platform-banner" class="detected-row">
            <span id="detected-platform-label">Detected workstation:</span> <strong id="detected-platform-name">Detecting...</strong>
          </div>

          <div id="platform-switcher" class="platform-switcher" role="group" aria-label="Select workstation platform">
            <button type="button" id="plat-btn-win-amd64" class="platform-pill" aria-pressed="false">Windows x64</button>
            <button type="button" id="plat-btn-win-arm64" class="platform-pill" aria-pressed="false">Windows ARM64</button>
            <button type="button" id="plat-btn-mac-universal" class="platform-pill" aria-pressed="false">macOS</button>
            <button type="button" id="plat-btn-linux-amd64" class="platform-pill" aria-pressed="false">Linux x64</button>
            <button type="button" id="plat-btn-linux-arm64" class="platform-pill" aria-pressed="false">Linux ARM64</button>
          </div>

          <a id="primary-download-btn" href="#downloads" class="primary-btn">
            ${ICONS.download}
            <span id="primary-download-text">Browse All Downloads</span>
          </a>

          <div class="release-meta-row">
            <span id="release-version-tag" class="mono">Version: Loading...</span>
            <span id="release-published-date"></span>
            <span id="primary-download-meta" class="mono"></span>
          </div>

          <div id="primary-sha256-row" class="primary-sha-row" hidden>
            <span class="primary-sha-label">SHA-256: <code id="primary-sha256-value" class="mono"></code></span>
            <button type="button" id="primary-sha256-copy" class="copy-btn">Copy SHA-256</button>
          </div>

          <p id="download-status" class="status-banner" role="status" aria-live="polite">
            Loading release information...
          </p>
        </div>
      </div>
    </section>

${renderMigrationSection()}

${renderDownloadsSection(reviewedManifest)}

${renderInstallationSection()}

${renderDocumentationSection({ guides, decisionKeys, fields, shortcuts })}

${renderDataUseAgreementSection(dataUseAgreement)}

${renderChangelogSection(whatsNew, standards)}
  </main>

  <footer class="bcgov-footer">
    <div class="container footer-inner">
      <div>
        <strong>Province of British Columbia — Ministry of Forests, Research Branch</strong>
        <div>Biogeoclimatic Ecosystem Classification (BEC) Program · VPro (VENUS — Vegetation and Environment NexUS — Professional)</div>
        <div class="footer-legacy-note">Successor to VPro 64 formerly distributed via <code>vuser.ca</code>.</div>
      </div>
      <div class="footer-links">
        <a href="https://www.for.gov.bc.ca/hre/becweb/" target="_blank" rel="noopener noreferrer">BECWeb Home</a>
        <a href="./dev/">Dev Builds</a>
        <a href="${escapeHtml(webExplorerURL)}" target="_blank" rel="noopener noreferrer">Web Explorer (Preview)</a>
        <a href="./r/">R Companion Package</a>
        <a href="#data-use-agreement">Data Use Agreement</a>
        <a href="#documentation">LMH25 (2023) Reference</a>
        <a href="${escapeHtml(repoURL)}" target="_blank" rel="noopener noreferrer">Source Repository</a>
        <a href="${escapeHtml(repoURL)}/issues" target="_blank" rel="noopener noreferrer">Issue Tracker</a>
      </div>
    </div>
  </footer>

  <script type="module" src="${downloadsSrc}"></script>
  <script type="module" src="${portalDocsSrc}"></script>
</body>
</html>
`;
}
