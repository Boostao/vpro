import { escapeHtml, ICONS } from './shared.mjs';

export function renderGuidesCards(guides) {
  return guides.map(guide => {
    const anchorId = `doc-${guide.id}`;
    const searchBlob = [
      guide.category,
      guide.title,
      guide.summary,
      ...(guide.sections || []).flatMap(sec => [sec.heading, sec.body]),
    ].join(' ');
    const sectionsHtml = (guide.sections || []).map(sec => {
      const secAnchorAttr = sec.id ? ` id="doc-${escapeHtml(guide.id)}-${escapeHtml(sec.id)}"` : '';
      return `
              <div${secAnchorAttr} class="guide-subcard">
                <h4>${escapeHtml(sec.heading)}</h4>
                <p>${escapeHtml(sec.body)}</p>
              </div>`;
    }).join('');
    return `
          <article id="${escapeHtml(anchorId)}" class="doc-card" data-doc-item data-doc-kind="guide" data-search-text="${escapeHtml(searchBlob)}">
            <div class="doc-card-header">
              <div class="doc-meta-badges">
                <span class="code-chip">User Guide</span>
                <span class="page-chip">${escapeHtml(guide.category)}</span>
              </div>
              <div class="doc-meta-badges">
                <a class="anchor-link" href="#${escapeHtml(anchorId)}">#${escapeHtml(anchorId)}</a>
                <button type="button" class="copy-btn" data-copy-anchor="${escapeHtml(anchorId)}">Copy Link</button>
              </div>
            </div>
            <h3>${escapeHtml(guide.title)}</h3>
            <p class="doc-summary">${escapeHtml(guide.summary)}</p>
            <div class="guide-sections">${sectionsHtml}
            </div>
          </article>`;
  }).join('\n');
}

export function renderDecisionKeysCards(decisionKeys) {
  return decisionKeys.map(key => {
    const anchorId = `doc-${key.id}`;
    const searchBlob = [
      key.code,
      key.title,
      `LMH25 page ${key.lmh25Page}`,
      ...(key.steps || []).flatMap(st => [st.prompt, st.yes || '', st.no || '']),
    ].join(' ');
    const hasYesNo = (key.steps || []).some(st => st.yes || st.no);
    const rowsHtml = (key.steps || []).map(st => hasYesNo
      ? `<tr>
                  <td class="mono">${escapeHtml(st.step)}</td>
                  <td>${escapeHtml(st.prompt)}</td>
                  <td><strong>${escapeHtml(st.yes || '—')}</strong></td>
                  <td>${escapeHtml(st.no || '—')}</td>
                </tr>`
      : `<tr>
                  <td class="mono">${escapeHtml(st.step)}</td>
                  <td colspan="3">${escapeHtml(st.prompt)}</td>
                </tr>`).join('\n                ');
    return `
          <article id="${escapeHtml(anchorId)}" class="doc-card" data-doc-item data-doc-kind="key" data-search-text="${escapeHtml(searchBlob)}">
            <div class="doc-card-header">
              <div class="doc-meta-badges">
                <span class="code-chip">${escapeHtml(key.code)}</span>
                <span class="page-chip">LMH25 (2023) p. ${escapeHtml(key.lmh25Page)}</span>
              </div>
              <div class="doc-meta-badges">
                <a class="anchor-link" href="#${escapeHtml(anchorId)}">#${escapeHtml(anchorId)}</a>
                <button type="button" class="copy-btn" data-copy-anchor="${escapeHtml(anchorId)}">Copy Link</button>
              </div>
            </div>
            <h3>${escapeHtml(key.title)}</h3>
            <div class="table-scroll">
              <table class="bcgov-table">
                <thead>
                  <tr>
                    <th>Step</th>
                    <th>Diagnostic Criterion / Reference Scale</th>
                    ${hasYesNo ? '<th>If Yes</th><th>If No</th>' : '<th colspan="2">Reference</th>'}
                  </tr>
                </thead>
                <tbody>
                  ${rowsHtml}
                </tbody>
              </table>
            </div>
          </article>`;
  }).join('\n');
}

export function renderFieldsCards(fields) {
  return fields.map(field => {
    const anchorId = `field-${field.id}`;
    const searchBlob = [
      field.id,
      field.code,
      field.section,
      field.title,
      field.column,
      field.unit,
      `LMH25 page ${field.lmh25Page}`,
      field.summary,
      ...(field.rules || []),
      ...(field.codes || []).flatMap(c => [c.code, c.label]),
    ].join(' ');
    const rulesHtml = (field.rules || []).length > 0
      ? `<ul class="rules-list">${field.rules.map(r => `<li>${escapeHtml(r)}</li>`).join('')}</ul>`
      : '';
    const codesHtml = (field.codes || []).length > 0
      ? `<div class="codes-grid">${field.codes.map(c => `<div><code class="mono"><strong>${escapeHtml(c.code)}</strong></code> — ${escapeHtml(c.label)}</div>`).join('')}</div>`
      : '';
    const keyLinkHtml = field.keyRef
      ? `<a class="anchor-link" href="#doc-${escapeHtml(field.keyRef)}">See Decision Key (${escapeHtml(field.keyRef)})</a>`
      : '';
    return `
          <article id="${escapeHtml(anchorId)}" class="doc-card" data-doc-item data-doc-kind="field" data-search-text="${escapeHtml(searchBlob)}">
            <div class="doc-card-header">
              <div class="doc-meta-badges">
                <span class="code-chip">${escapeHtml(field.code)}</span>
                <span class="page-chip">LMH25 (2023) p. ${escapeHtml(field.lmh25Page)}</span>
                <span class="page-chip">${escapeHtml(field.section)}</span>
              </div>
              <div class="doc-meta-badges">
                ${keyLinkHtml}
                <a class="anchor-link" href="#${escapeHtml(anchorId)}">#${escapeHtml(anchorId)}</a>
                <button type="button" class="copy-btn" data-copy-anchor="${escapeHtml(anchorId)}">Copy Link</button>
              </div>
            </div>
            <h3>${escapeHtml(field.title)}</h3>
            <p class="doc-summary">${escapeHtml(field.summary)}</p>
            <p class="doc-summary"><strong>Field Column:</strong> <code>${escapeHtml(field.column)}</code> · <strong>Format &amp; Units:</strong> <code>${escapeHtml(field.unit)}</code></p>
            ${rulesHtml}
            ${codesHtml}
          </article>`;
  }).join('\n');
}

export function renderShortcutsCard(shortcuts) {
  const shortcutsSearchBlob = [
    'Keyboard Shortcuts Accelerators F1 Enter Ctrl+S Ctrl+F Esc',
    ...shortcuts.flatMap(s => [s.keys, s.scope, s.action]),
  ].join(' ');
  const shortcutsRows = shortcuts.map(s => `
                <tr>
                  <td><kbd>${escapeHtml(s.keys)}</kbd></td>
                  <td>${escapeHtml(s.scope)}</td>
                  <td>${escapeHtml(s.action)}</td>
                </tr>`).join('');
  return `
          <article id="doc-keyboard-shortcuts" class="doc-card" data-doc-item data-doc-kind="shortcut" data-search-text="${escapeHtml(shortcutsSearchBlob)}">
            <div class="doc-card-header">
              <div class="doc-meta-badges">
                <span class="code-chip">Keyboard Reference</span>
                <span class="page-chip">Desktop Entry &amp; Navigation</span>
              </div>
              <div class="doc-meta-badges">
                <a class="anchor-link" href="#doc-keyboard-shortcuts">#doc-keyboard-shortcuts</a>
                <button type="button" class="copy-btn" data-copy-anchor="doc-keyboard-shortcuts">Copy Link</button>
              </div>
            </div>
            <h3>VPro 2.0 Keyboard Shortcuts &amp; High-Speed Card Entry</h3>
            <div class="table-scroll">
              <table class="bcgov-table">
                <thead>
                  <tr>
                    <th>Shortcut</th>
                    <th>Context / Form Scope</th>
                    <th>Action</th>
                  </tr>
                </thead>
                <tbody>${shortcutsRows}
                </tbody>
              </table>
            </div>
          </article>`;
}

export function renderDocumentationSection({ guides, decisionKeys, fields, shortcuts }) {
  const totalDocEntries = guides.length + fields.length + decisionKeys.length + 1;
  const guidesHtml = renderGuidesCards(guides);
  const keysHtml = renderDecisionKeysCards(decisionKeys);
  const fieldsHtml = renderFieldsCards(fields);
  const shortcutsHtml = renderShortcutsCard(shortcuts);

  return `    <section id="documentation" class="section" aria-labelledby="documentation-heading">
      <div class="container">
        <div class="section-header">
          <h2 id="documentation-heading">${ICONS.book} Online User Guide &amp; LMH25 (2023) Field Reference</h2>
          <p>The same offline reference built into VPro's in-app <code>F1</code> Field &amp; Key Inspector. Copy any section link (<code>#doc-*</code> or <code>#field-*</code>) to share directly in email or Teams support messages.</p>
        </div>

        <div class="docs-toolbar" role="search" aria-label="Filter User Guide and LMH25 Field Reference">
          <div class="search-input-wrap">
            ${ICONS.search}
            <input
              id="docs-search-input"
              class="docs-search-input"
              type="search"
              placeholder="Search LMH25 fields (rSMR, Humus, Cover6, PlotNumber), keys (9.4, 9.6), or VPro guides..."
              aria-label="Search documentation and LMH25 fields"
            >
          </div>
          <div class="filter-pills" role="group" aria-label="Filter by category">
            <button type="button" id="docs-filter-all" class="filter-pill is-active" data-doc-filter="all" aria-pressed="true">All (${totalDocEntries})</button>
            <button type="button" id="docs-filter-guides" class="filter-pill" data-doc-filter="guide" aria-pressed="false">User Guides (${guides.length})</button>
            <button type="button" id="docs-filter-keys" class="filter-pill" data-doc-filter="key" aria-pressed="false">LMH25 Keys (${decisionKeys.length})</button>
            <button type="button" id="docs-filter-fields" class="filter-pill" data-doc-filter="field" aria-pressed="false">LMH25 Fields (${fields.length})</button>
            <button type="button" id="docs-filter-shortcuts" class="filter-pill" data-doc-filter="shortcut" aria-pressed="false">Shortcuts (1)</button>
            <button type="button" id="docs-search-clear" class="copy-btn" hidden>Reset Filter</button>
          </div>
        </div>

        <div id="docs-results-count" class="docs-count" aria-live="polite">
          Showing ${totalDocEntries} of ${totalDocEntries} reference entries
        </div>

        <p id="docs-empty-state" class="advisory-box" hidden>
          No User Guide or LMH25 (2023) entries matched your search query. Try searching by field code (<code>SITE 7</code>, <code>SOIL 4</code>, <code>VEG 2</code>), database column (<code>MoistureRegime</code>), or key number (<code>9.4</code>).
        </p>

        <div class="docs-stack">
          ${guidesHtml}
          ${keysHtml}
          ${fieldsHtml}
          ${shortcutsHtml}
        </div>
      </div>
    </section>`;
}
