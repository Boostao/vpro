import { releasesURL, reviewDevManifest } from '../src/downloads.mjs';
import { escapeHtml, feedbackChooseURL, ICONS, repoURL, webExplorerURL } from './shared.mjs';

export function formatDevTimestamp(iso) {
  const match = String(iso || '').match(/^(\d{4}-\d{2}-\d{2})(?:T(\d{2}:\d{2}))?/);
  if (!match) return String(iso || '');
  return match[2] ? `${match[1]} ${match[2]} UTC` : match[1];
}

export function renderDevDownloadPill(href, label, meta, muted = false) {
  if (!href) return '';
  const sizeText = meta?.formattedSize ? `<span class="dev-dl-pill-size">${escapeHtml(meta.formattedSize)}</span>` : '';
  const titleParts = [meta?.name || label];
  if (meta?.formattedSize) titleParts.push(meta.formattedSize);
  if (meta?.sha256) titleParts.push(`SHA-256: ${meta.sha256}`);
  const cls = muted ? 'dev-dl-pill dev-dl-pill-muted' : 'dev-dl-pill';
  return `<a class="${cls}" href="${escapeHtml(href)}" title="${escapeHtml(titleParts.join(' · '))}">${escapeHtml(label)}${sizeText}</a>`;
}

export function renderDevPortalHtml({
  devManifest,
  assetVersions = {},
}) {
  const reviewed = reviewDevManifest(devManifest);
  const cssHref = assetVersions.css ? `../styles.css?v=${encodeURIComponent(assetVersions.css)}` : '../styles.css';
  const downloadsSrc = assetVersions.downloads ? `../downloads.mjs?v=${encodeURIComponent(assetVersions.downloads)}` : '../downloads.mjs';
  const latestBuild = reviewed.builds[0] || null;
  const devFeedbackAttrs = latestBuild
    ? ` data-feedback-tag="${escapeHtml(latestBuild.tag)}" data-feedback-version="${escapeHtml(latestBuild.version)}"`
    : '';

  const rowsHtml = reviewed.builds.map((build, idx) => {
    const commitUrl = `${repoURL}/commit/${build.commit}`;
    const latestBadge = idx === 0 ? '<span class="status-verified">Latest</span>' : '';
    const pills = [
      renderDevDownloadPill(build.links.win, 'Win (.exe)', build.metadata.win),
      renderDevDownloadPill(build.links.rpm, 'RPM', build.metadata.rpm),
      renderDevDownloadPill(build.links.deb, 'DEB', build.metadata.deb),
      renderDevDownloadPill(build.links.mac, 'macOS (.dmg)', build.metadata.mac),
      renderDevDownloadPill(build.links.vpro64, 'VPro64 Bridge (.zip)', build.metadata.vpro64),
      renderDevDownloadPill(build.links.checksums, 'SHA-256', build.metadata.checksums, true),
    ].filter(Boolean).join('\n                  ');

    return `
              <tr data-dev-tag="${escapeHtml(build.tag)}">
                <td>
                  <div class="dev-build-tag-row">
                    <strong class="mono">${escapeHtml(build.tag)}</strong>
                    ${latestBadge}
                  </div>
                  <span class="dev-build-date mono">${escapeHtml(formatDevTimestamp(build.publishedAt))} · v${escapeHtml(build.version)}</span>
                </td>
                <td>
                  <div class="dev-commit-line">
                    <a class="dev-commit-sha mono" href="${escapeHtml(commitUrl)}" target="_blank" rel="noopener noreferrer">${escapeHtml(build.shortCommit)}</a>
                    <span class="dev-commit-subject">${escapeHtml(build.commitSubject)}</span>
                  </div>
                </td>
                <td class="dev-dl-cell">
                  <div class="dev-dl-links">
                  ${pills}
                  </div>
                </td>
              </tr>`;
  }).join('');

  const buildsContentHtml = reviewed.builds.length > 0
    ? `
        <div class="table-scroll">
          <table class="bcgov-table" id="dev-builds-table">
            <thead>
              <tr>
                <th>Build &amp; Date</th>
                <th>Changes</th>
                <th class="dev-dl-header">Downloads</th>
              </tr>
            </thead>
            <tbody>${rowsHtml}
            </tbody>
          </table>
        </div>`
    : `
        <div id="dev-builds-empty" class="dev-empty-card">
          <h3>No nightly development build published yet</h3>
          <p>Nightly test-drive installers appear here automatically once a verified build is published. Only the ${escapeHtml(reviewed.maxBuilds)} most recent builds are kept so older test files never accumulate.</p>
          <div class="doc-meta-badges">
            <a href="../#downloads">Go to Official Downloads</a>
            <a href="${escapeHtml(releasesURL)}" target="_blank" rel="noopener noreferrer">View GitHub Releases</a>
          </div>
        </div>`;

  return `<!DOCTYPE html>
<html lang="en">
<head>
  <meta charset="UTF-8">
  <meta name="viewport" content="width=device-width, initial-scale=1.0">
  <title>VPro Development Builds | B.C. Ministry of Forests BEC Program</title>
  <meta name="description" content="Latest nightly development builds for VPro (VENUS — Vegetation and Environment NexUS — Professional) for early evaluation and client testing.">
  <link rel="icon" href="../favicon.ico" sizes="any">
  <link rel="stylesheet" href="${cssHref}">
</head>
<body>
  <a class="skip-link" href="#main-content">Skip to main content</a>

  <header class="bcgov-header">
    <div class="container bcgov-header-inner">
      <a class="bcgov-brand" href="../">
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
        <a href="../#downloads">Downloads</a>
        <a href="./" class="is-current" aria-current="page">Dev Builds</a>
        <a href="${escapeHtml(webExplorerURL)}" target="_blank" rel="noopener noreferrer">Web Explorer</a>
        <a href="../r/">R Companion Package</a>
        <a href="../#migration">Migrating from VPro 64</a>
        <a href="../#installation">Checksum &amp; Setup</a>
        <a href="../#documentation">User Guide &amp; LMH25</a>
        <a href="../#changelog">Release History</a>
        <a href="https://www.for.gov.bc.ca/hre/becweb/" target="_blank" rel="noopener noreferrer">BECWeb</a>
        <a href="${escapeHtml(repoURL)}" target="_blank" rel="noopener noreferrer">${ICONS.github} GitHub</a>
        <a id="nav-feedback-link" class="nav-feedback-btn" href="${escapeHtml(feedbackChooseURL)}" target="_blank" rel="noopener noreferrer" data-portal-feedback-link${devFeedbackAttrs}>${ICONS.feedback}<span>Send Feedback</span></a>
      </nav>
    </div>
  </header>

  <main id="main-content">
    <section class="hero-section dev-hero-compact" aria-labelledby="dev-hero-heading">
      <div class="container">
        <div class="hero-eyebrow">
          ${ICONS.shield}
          <span>Nightly Test-Drive Channel · Rolling Last ${escapeHtml(reviewed.maxBuilds)} Builds</span>
        </div>
        <h1 id="dev-hero-heading">VPro Development Builds</h1>
        <p class="hero-lead">
          Early-access desktop installers built from the latest verified changes on <code>main</code> so you can test new features and report feedback before the next official release. Older builds are automatically cleaned up once more than ${escapeHtml(reviewed.maxBuilds)} exist.
        </p>
      </div>
    </section>

    <section id="dev-builds" class="section" aria-labelledby="dev-builds-heading">
      <div class="container">
        <div class="section-header">
          <h2 id="dev-builds-heading">Latest Development Releases (Up to ${escapeHtml(reviewed.maxBuilds)} Kept)</h2>
          <p>Each line lists one verified nightly or on-demand build with direct 64-bit x64 download links and its <code>SHA256SUMS.txt</code> file at the end of the row.</p>
        </div>

        <div class="advisory-box advisory-box-with-action">
          <div class="advisory-box-copy">
            <span class="alert-note">Development Build Notice:</span>
            These installers are unsigned pre-release builds meant for test-driving upcoming features. Always test on a copy of your project file—use an <a href="../#downloads">official stable release</a> for production <code>BECMaster</code> work.
          </div>
          <a id="dev-notice-feedback-link" class="feedback-cta-btn" href="${escapeHtml(feedbackChooseURL)}" target="_blank" rel="noopener noreferrer" data-portal-feedback-link${devFeedbackAttrs}>
            ${ICONS.feedback}
            <span>Send Feedback</span>
          </a>
        </div>

        <div id="card-web-explorer-dev" class="card web-explorer-card web-explorer-card-dev">
          <div class="web-explorer-body">
            <div>
              <h3>
                ${ICONS.globe}
                <span>VPro Web Explorer (Preview)</span>
                <span class="os-tag">Browser · No Install Needed</span>
              </h3>
              <p>Try the live browser version of VPro alongside these desktop development builds. Explore published <code>BECMaster</code> plots and live BGC v13 maps right in your browser, or sign in with your VPro Account—the desktop development installers below and R <code>vpro_login()</code> connect to this same preview account and Cloud <code>BECMaster</code> sync server.</p>
            </div>
            <div class="web-explorer-actions">
              <a id="dev-web-explorer-link" class="web-explorer-btn" href="${escapeHtml(webExplorerURL)}" target="_blank" rel="noopener noreferrer">
                ${ICONS.globe}
                <span>Open VPro Web Explorer</span>
              </a>
              <span class="web-explorer-host mono">vpro.devl.boostao.ca</span>
            </div>
          </div>
        </div>

        ${buildsContentHtml}
      </div>
    </section>

    <section id="dev-install-notes" class="section section-white" aria-labelledby="dev-install-heading">
      <div class="container">
        <div class="section-header">
          <h2 id="dev-install-heading">Quick Test-Drive Setup</h2>
          <p>Verify each package against its row's <code>SHA-256</code> file before installing.</p>
        </div>
        <div class="two-col-grid">
          <div class="card">
            <div>
              <h3>${ICONS.windows} Windows 10 / 11 (x64 Per-User Installer)</h3>
              <ol class="rules-list">
                <li>Download <strong>Win (.exe)</strong> from the row you want to test. The installer writes to your personal user folder—no local administrator rights are needed.</li>
                <li>Check the SHA-256 hash in PowerShell against the row's <code>SHA-256</code> file:
                  <pre class="code-block">Get-FileHash .\\vpro-windows-amd64-installer.exe -Algorithm SHA256</pre>
                </li>
                <li>If Windows Defender SmartScreen prompts on an unsigned dev build, confirm the hash matches before choosing <strong>More info</strong> &rarr; <strong>Run anyway</strong>.</li>
              </ol>
            </div>
          </div>
          <div class="card">
            <div>
              <h3>${ICONS.linux} Linux (x64 DEB &amp; RPM)</h3>
              <ol class="rules-list">
                <li>Download <strong>DEB</strong> (Debian / Ubuntu) or <strong>RPM</strong> (Fedora / RHEL / openSUSE) and its <code>SHA-256</code> file.</li>
                <li>Verify the checksum and install with your package manager:
                  <pre class="code-block">sha256sum -c --ignore-missing SHA256SUMS.txt
sudo apt install ./vpro-linux-amd64.deb
sudo dnf install ./vpro-linux-amd64.rpm</pre>
                </li>
              </ol>
            </div>
          </div>
        </div>
      </div>
    </section>
  </main>

  <footer class="bcgov-footer">
    <div class="container footer-inner">
      <div>
        <strong>Province of British Columbia — Ministry of Forests, Research Branch</strong>
        <div>Biogeoclimatic Ecosystem Classification (BEC) Program · VPro (VENUS — Vegetation and Environment NexUS — Professional)</div>
        <div class="footer-legacy-note">Need a production build? Return to <a href="../#downloads">Official VPro Downloads</a>.</div>
      </div>
      <div class="footer-links">
        <a href="../#downloads">Official Downloads</a>
        <a href="./">Dev Builds</a>
        <a href="${escapeHtml(webExplorerURL)}" target="_blank" rel="noopener noreferrer">Web Explorer (Preview)</a>
        <a href="../r/">R Companion Package</a>
        <a href="../#documentation">LMH25 (2023) Reference</a>
        <a href="${escapeHtml(repoURL)}" target="_blank" rel="noopener noreferrer">Source Repository</a>
        <a href="${escapeHtml(repoURL)}/issues" target="_blank" rel="noopener noreferrer">Issue Tracker</a>
      </div>
    </div>
  </footer>

  <script type="module" src="${downloadsSrc}"></script>
</body>
</html>
`;
}
