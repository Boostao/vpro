import { assetLinks, releasesURL, repository } from '../src/downloads.mjs';
import { escapeHtml, ICONS, webExplorerURL } from './shared.mjs';

export function renderAssetRow(id, label, recommended = false) {
  return `
              <div class="asset-row">
                <div class="asset-row-top">
                  <a id="${escapeHtml(id)}" class="download-link" aria-disabled="true">${escapeHtml(label)}${recommended ? ' (Recommended)' : ''}</a>
                  <span id="${escapeHtml(id)}-size" class="asset-size">Unavailable</span>
                </div>
                <div class="asset-row-bottom">
                  <code id="${escapeHtml(id)}-sha256" class="asset-sha">SHA-256 pending</code>
                  <button type="button" id="${escapeHtml(id)}-copy" class="copy-btn" disabled aria-disabled="true">Copy SHA-256</button>
                </div>
              </div>`;
}

export function renderNoscriptFallback(reviewedManifest) {
  const active = reviewedManifest.channels[reviewedManifest.defaultChannel]
    || reviewedManifest.channels.stable
    || reviewedManifest.channels.preview;
  if (!active) {
    return `
      <noscript>
        <div class="noscript-box">
          <strong>JavaScript is disabled:</strong> No published desktop release is currently listed.
          Browse <a href="${escapeHtml(releasesURL)}">published GitHub releases</a> directly and verify downloaded files against <code>SHA256SUMS.txt</code>.
        </div>
      </noscript>`;
  }
  const items = Object.entries(assetLinks)
    .filter(([id]) => Boolean(active.links[id]))
    .map(([id, name]) => {
      const meta = active.metadata[id];
      const details = meta ? ` (${escapeHtml(meta.formattedSize)}, SHA-256: <code>${escapeHtml(meta.sha256)}</code>)` : '';
      return `<li><a href="${escapeHtml(active.links[id])}">${escapeHtml(name)}</a>${details}</li>`;
    })
    .join('\n            ');
  return `
      <noscript>
        <div class="noscript-box">
          <strong>Direct Downloads (${escapeHtml(active.tag)}${active.prerelease ? ' — Preview/UAT' : ''}):</strong>
          <p>Verify every downloaded package against <a href="${escapeHtml(active.sha256sumsUrl)}">SHA256SUMS.txt</a> before installing.</p>
          <ul>
            ${items}
          </ul>
        </div>
      </noscript>`;
}

export function renderDownloadsSection(reviewedManifest) {
  return `    <section id="downloads" class="section" aria-labelledby="downloads-heading">
      <div class="container">
        <div class="section-header">
          <h2 id="downloads-heading">Desktop Downloads &amp; File Verification</h2>
          <p>Download details are published directly with this portal so links and checksums load reliably behind Government of B.C. network gateways.</p>
        </div>

        <div class="advisory-box">
          <span class="alert-note">Unsigned Installer Notice:</span>
          Initial desktop installers and portable archives are unsigned builds (macOS <code>VPro.app</code> is not Apple-notarized yet). Verify package SHA-256 checksums against <code>SHA256SUMS.txt</code> before opening on workplace computers. Standalone <code>VTrees</code> mensuration, CWD, and WHA modules are planned for a future phase.
        </div>

        <div class="three-col-grid">
          <div id="card-windows" class="card">
            <div>
              <h3>
                ${ICONS.windows}
                <span>Windows</span>
                <span class="os-tag">Windows 10 / 11</span>
              </h3>
              <p>Native Windows 10 and 11 desktop app. The portable <code>.zip</code> runs without administrator rights.</p>

              <div class="arch-heading">64-bit Intel / AMD (x64)</div>
              <div class="asset-list">
                ${renderAssetRow('dl-win-x64-installer', 'Standard Installer (.exe)', true)}
                ${renderAssetRow('dl-win-x64-zip', 'Portable Archive (.zip)')}
                ${renderAssetRow('dl-win-x64-exe', 'Standalone Executable (.exe)')}
              </div>

              <div class="arch-heading">ARM64 (Surface Pro / Snapdragon)</div>
              <div class="asset-list">
                ${renderAssetRow('dl-win-arm64-installer', 'Standard Installer (.exe)')}
                ${renderAssetRow('dl-win-arm64-zip', 'Portable Archive (.zip)')}
                ${renderAssetRow('dl-win-arm64-exe', 'Standalone Executable (.exe)')}
              </div>
            </div>
          </div>

          <div id="card-macos" class="card">
            <div>
              <h3>
                ${ICONS.apple}
                <span>macOS</span>
                <span class="os-tag">macOS 12+ Universal</span>
              </h3>
              <p>Universal <code>VPro.app</code> application supporting both Apple Silicon (M1–M4) and Intel Macs.</p>

              <div class="arch-heading">Universal (Apple Silicon &amp; Intel)</div>
              <div class="asset-list">
                ${renderAssetRow('dl-mac-dmg', 'Disk Image (.dmg)', true)}
                ${renderAssetRow('dl-mac-zip', 'VPro.app Zip Archive (.zip)')}
              </div>
            </div>
          </div>

          <div id="card-linux" class="card">
            <div>
              <h3>
                ${ICONS.linux}
                <span>Linux</span>
                <span class="os-tag">Linux Desktop</span>
              </h3>
              <p>Native <code>.deb</code> for Debian and Ubuntu, <code>.rpm</code> for Fedora, RHEL, and openSUSE, plus a portable <code>.tar.gz</code> archive.</p>

              <div class="arch-heading">64-bit Intel / AMD (x64)</div>
              <div class="asset-list">
                ${renderAssetRow('dl-linux-deb', 'Debian / Ubuntu (.deb)', true)}
                ${renderAssetRow('dl-linux-rpm', 'Fedora / RHEL / openSUSE (.rpm)')}
                ${renderAssetRow('dl-linux-tar', 'Portable Archive (.tar.gz)')}
              </div>

              <div class="arch-heading">ARM64 (aarch64)</div>
              <div class="asset-list">
                ${renderAssetRow('dl-linux-arm64-deb', 'Debian / Ubuntu (.deb)')}
                ${renderAssetRow('dl-linux-arm64-rpm', 'Fedora / RHEL / openSUSE (.rpm)')}
                ${renderAssetRow('dl-linux-arm64-tar', 'Portable Archive (.tar.gz)')}
              </div>
            </div>
          </div>
        </div>

        <div id="card-web-explorer" class="card web-explorer-card">
          <div class="web-explorer-body">
            <div>
              <h3>
                ${ICONS.globe}
                <span>VPro Web Explorer (Preview)</span>
                <span class="os-tag">Browser · No Install Needed</span>
              </h3>
              <p>Browse published <code>BECMaster</code> snapshots on a live BGC v13 map, filter by region, project, or map area, inspect read-only FS882 plot cards and reports, and download subsets with automatic 10 km rare-species coordinate protection—no install needed. Sign in with your VPro Account to check your access or manage team roles (custodians); use VPro Desktop or R to edit projects and sync with Cloud <code>BECMaster</code>.</p>
            </div>
            <div class="web-explorer-actions">
              <a id="web-explorer-link" class="web-explorer-btn" href="${escapeHtml(webExplorerURL)}" target="_blank" rel="noopener noreferrer">
                ${ICONS.globe}
                <span>Open VPro Web Explorer</span>
              </a>
              <span class="web-explorer-host mono">vpro.devl.boostao.ca</span>
            </div>
          </div>
        </div>

        <div id="card-r-sdk" class="card" style="margin-top: 1.25rem;">
          <div style="display: flex; flex-wrap: wrap; gap: 1.25rem; align-items: flex-start;">
            <a href="./r/" aria-label="Open vpro R Companion Package Documentation" style="flex: 0 0 auto;">
              <img src="./r-logo.svg" width="112" height="130" alt="vpro R Companion Package Hex Sticker" style="display: block;" />
            </a>
            <div style="flex: 1 1 320px;">
              <h3>
                ${ICONS.book}
                <span>R Companion Package (<code>vpro</code>)</span>
                <span class="os-tag">R &gt;= 4.4.0 · Scriptable</span>
              </h3>
              <p>Scriptable R package (92 functions) sharing the same VPro project files (<code>.db</code>), <code>BECdb v13</code>, <code>BCPlantTaxonomy v19</code>, and <code>LMH25 (2023)</code> standards—including BEC differential synthesis, climate and aSMR edatopic grids, Quarto guides, and unified VPro Account Cloud <code>BECMaster</code> sync via <code>vpro_login()</code> with no separate database credentials required.</p>
              <div class="arch-heading">Install from GitHub Subdirectory (<code>r/</code>)</div>
              <pre class="code-block mono" style="margin: 0.5rem 0 0.9rem; padding: 0.65rem 0.85rem; background: #F2F2F2; border-left: 3px solid #003366; overflow-x: auto;"><code>pak::pak("${escapeHtml(repository)}/r")
# or: remotes::install_github("${escapeHtml(repository)}", subdir = "r")</code></pre>
              <div class="arch-heading">Source Archive &amp; Reference Documentation</div>
              <div class="asset-list">
                ${renderAssetRow('dl-r-sdk', 'R Source Package (vpro-r-sdk.tar.gz)')}
              </div>
              <div class="doc-meta-badges" style="margin-top: 0.75rem;">
                <a href="./r/">Open R Package Reference &amp; Vignettes (/r/)</a>
                <a href="./r/articles/index.html">Workflow Vignettes</a>
                <a href="./r/reference/index.html">Function Reference</a>
              </div>
            </div>
          </div>
        </div>

        <div id="card-vpro64-bridge" class="card" style="margin-top: 1.25rem;">
          <div>
            <h3>
              ${ICONS.windows}
              <span>Legacy VPro64 (Microsoft Access) Bridge</span>
              <span class="os-tag">Windows 64-bit Access · Companion</span>
            </h3>
            <p>Import projects exported from VPro 2.0 (<strong>Interchange &rarr; VPro64</strong> or <strong>Work Space &rarr; Export to VPro64</strong>) directly into your existing 64-bit <code>VPro64.accdb</code> without downloading a separate full VPro64 package. VPro 2.0 Desktop can also save <code>V7mdlImportSQLite.bas</code> beside any exported project offline.</p>
            <div class="arch-heading">Bridge Package (VBA Module, Windows Setup Helper &amp; Guide)</div>
            <div class="asset-list">
              ${renderAssetRow('dl-vpro64-bridge', 'VPro64 SQLite Import Bridge (vpro64-sqlite-bridge.zip)')}
            </div>
            <div class="arch-heading">3-Step One-Time Setup on Windows</div>
            <ol class="rules-list">
              <li>Install Christian Werner's 64-bit SQLite3 ODBC Driver (<a href="http://www.ch-werner.de/sqliteodbc/sqliteodbc_w64.exe" target="_blank" rel="noopener noreferrer"><code>sqliteodbc_w64.exe</code></a>) and restart Microsoft Access.</li>
              <li>Right-click <code>vpro64-sqlite-bridge.zip</code> &rarr; <strong>Properties</strong> &rarr; check <strong>Unblock</strong> &rarr; <strong>OK</strong>, then extract to a folder.</li>
              <li>Run <code>Install-VPro64Bridge.ps1</code> (or press <code>Alt+F11</code> in <code>VPro64.accdb</code> &rarr; <strong>File</strong> &rarr; <strong>Import File...</strong> &rarr; <code>V7mdlImportSQLite.bas</code>), then run <code>ImportSQLiteProject</code> from the Immediate Window (<code>Ctrl+G</code>).</li>
            </ol>
          </div>
        </div>

        <div class="checksum-bar">
          <div class="checksum-bar-info">
            ${ICONS.shield}
            <strong>File Checksum Verification:</strong>
            Verify downloaded packages against <a id="dl-checksums" class="download-link" aria-disabled="true">SHA256SUMS.txt</a>
            (<span id="dl-checksums-size" class="asset-size">Unavailable</span>, <code id="dl-checksums-sha256" class="asset-sha">SHA-256 pending</code>).
          </div>
          <div class="doc-meta-badges">
            <button type="button" id="dl-checksums-copy" class="copy-btn" disabled aria-disabled="true">Copy SHA-256</button>
            <a href="${escapeHtml(releasesURL)}">View all GitHub releases</a>
          </div>
        </div>
        ${renderNoscriptFallback(reviewedManifest)}
      </div>
    </section>`;
}

export function renderInstallationSection() {
  return `    <section id="installation" class="section section-white" aria-labelledby="installation-heading">
      <div class="container">
        <div class="section-header">
          <h2 id="installation-heading">Workstation Installation &amp; SHA-256 Verification</h2>
          <p>Verify each download against its SHA-256 checksum before installing on Ministry of Forests or research computers.</p>
        </div>
        <div class="install-grid">
          <div class="card">
            <div>
              <h3>${ICONS.windows} Windows 10 / 11</h3>
              <ol class="rules-list">
                <li>Download <code>vpro-windows-amd64-installer.exe</code> (or the portable <code>.zip</code> when installing without local admin rights).</li>
                <li>Verify the SHA-256 hash in PowerShell against <code>SHA256SUMS.txt</code>:
                  <pre class="code-block">Get-FileHash .\\vpro-windows-amd64-installer.exe -Algorithm SHA256</pre>
                </li>
                <li>If Windows Defender SmartScreen prompts on an unsigned build, confirm the SHA-256 checksum matches <code>SHA256SUMS.txt</code> before selecting <strong>More info</strong> &rarr; <strong>Run anyway</strong>.</li>
              </ol>
            </div>
          </div>

          <div class="card">
            <div>
              <h3>${ICONS.apple} macOS Universal (VPro.app)</h3>
              <ol class="rules-list">
                <li>Download <code>vpro-macos-universal.dmg</code> and verify its SHA-256 digest in Terminal:
                  <pre class="code-block">shasum -a 256 vpro-macos-universal.dmg</pre>
                </li>
                <li>Mount the disk image and drag <strong>VPro.app</strong> to your <strong>Applications</strong> folder.</li>
                <li>Because initial builds are not Apple-notarized, Control-click <strong>VPro.app</strong> in Applications and select <strong>Open</strong> on first launch after verifying the checksum.</li>
              </ol>
            </div>
          </div>

          <div class="card">
            <div>
              <h3>${ICONS.linux} Linux (x64 &amp; ARM64)</h3>
              <ol class="rules-list">
                <li>Verify the downloaded package against <code>SHA256SUMS.txt</code>:
                  <pre class="code-block">sha256sum -c --ignore-missing SHA256SUMS.txt</pre>
                </li>
                <li>Install the native package for your distribution:
                  <pre class="code-block">sudo apt install ./vpro-linux-amd64.deb
sudo dnf install ./vpro-linux-amd64.rpm</pre>
                </li>
                <li>Or extract and run <code>VPro</code> from <code>vpro-linux-amd64.tar.gz</code> (requires GTK4 and WebKitGTK 6.0).</li>
              </ol>
            </div>
          </div>
        </div>
      </div>
    </section>`;
}
