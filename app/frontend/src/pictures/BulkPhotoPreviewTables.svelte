<script lang="ts">
  import {
    candidateSelectionKey,
    formatPhotoFileSize,
    formatPhotoMatchKind,
    formatPhotoSlot,
    type NormalizedBulkPhotoScan,
  } from './bulkPhotoImport';

  interface Props {
    scan: NormalizedBulkPhotoScan;
    selectedKeys: ReadonlySet<string>;
    busy?: boolean;
    onToggleCandidate: (key: string, checked: boolean) => void;
    onSetAll: (checked: boolean) => void;
  }

  let { scan, selectedKeys, busy = false, onToggleCandidate, onSetAll }: Props = $props();

  const matchedCount = $derived(scan.matched.length);
  const selectedCount = $derived(scan.matched.filter((item) => selectedKeys.has(candidateSelectionKey(item))).length);
  const allSelected = $derived(matchedCount > 0 && selectedCount === matchedCount);
</script>

<div class="scan-summary" role="status" data-bulk-photo-scan-summary>
  <span><strong>{scan.totalFilesScanned}</strong> image file{scan.totalFilesScanned === 1 ? '' : 's'} scanned</span>
  <span><strong>{scan.matched.length}</strong> ready to import</span>
  <span><strong>{selectedCount}</strong> selected</span>
  {#if scan.alreadyImported.length > 0}
    <span><strong>{scan.alreadyImported.length}</strong> already linked</span>
  {/if}
  {#if scan.unmatched.length > 0}
    <span><strong>{scan.unmatched.length}</strong> unmatched / skipped</span>
  {/if}
</div>

<section class="preview-section" data-bulk-photo-matched-section aria-label="Matched plot photos">
  <div class="section-head">
    <h3>Matched Photos Ready to Import ({selectedCount} of {scan.matched.length} selected)</h3>
    {#if scan.matched.length > 0}
      <div class="section-actions">
        <button
          type="button"
          class="btn-link"
          data-bulk-photo-select-all-btn
          disabled={busy || allSelected}
          onclick={() => onSetAll(true)}
        >
          Select All
        </button>
        <button
          type="button"
          class="btn-link"
          data-bulk-photo-select-none-btn
          disabled={busy || selectedCount === 0}
          onclick={() => onSetAll(false)}
        >
          Select None
        </button>
      </div>
    {/if}
  </div>

  {#if scan.matched.length === 0}
    <p class="empty-note" data-bulk-photo-no-matches>No new photos in this folder matched existing project plots.</p>
  {:else}
    <div class="table-scroll">
      <table class="bulk-table" data-bulk-photo-matched-table>
        <thead>
          <tr>
            <th scope="col" class="check-col">
              <input
                type="checkbox"
                aria-label="Select all matched photos"
                data-bulk-photo-select-all
                checked={allSelected}
                disabled={busy}
                onchange={(e) => onSetAll(e.currentTarget.checked)}
              />
            </th>
            <th scope="col">PlotNumber</th>
            <th scope="col">File</th>
            <th scope="col">Slot</th>
            <th scope="col">Image Info</th>
          </tr>
        </thead>
        <tbody>
          {#each scan.matched as item (candidateSelectionKey(item))}
            {@const itemKey = candidateSelectionKey(item)}
            {@const checked = selectedKeys.has(itemKey)}
            <tr data-bulk-candidate-row={item.plotNumber}>
              <td class="check-col">
                <input
                  type="checkbox"
                  aria-label={`Import ${item.fileName} for plot ${item.plotNumber}`}
                  data-bulk-photo-candidate-check
                  {checked}
                  disabled={busy}
                  onchange={(e) => onToggleCandidate(itemKey, e.currentTarget.checked)}
                />
              </td>
              <td class="mono-cell" data-bulk-candidate-plot={item.plotNumber}>{item.plotNumber}</td>
              <td class="file-cell">{item.relativePath || item.fileName}</td>
              <td class="slot-cell">{formatPhotoSlot(item)}</td>
              <td class="meta-cell">
                {item.width} × {item.height} · {formatPhotoFileSize(item.fileSize)}
                {#if item.matchKind === 'case_insensitive'}
                  <span class="match-pill">{formatPhotoMatchKind(item.matchKind)}</span>
                {/if}
              </td>
            </tr>
          {/each}
        </tbody>
      </table>
    </div>
  {/if}
</section>

{#if scan.alreadyImported.length > 0}
  <details class="secondary-section" data-bulk-photo-already-imported>
    <summary>Already Linked Photos ({scan.alreadyImported.length})</summary>
    <div class="table-scroll">
      <table class="bulk-table">
        <thead>
          <tr>
            <th scope="col">PlotNumber</th>
            <th scope="col">File</th>
            <th scope="col">Status</th>
          </tr>
        </thead>
        <tbody>
          {#each scan.alreadyImported as dup (candidateSelectionKey(dup))}
            <tr>
              <td class="mono-cell">{dup.plotNumber}</td>
              <td class="file-cell">{dup.relativePath || dup.fileName}</td>
              <td>{dup.duplicateReason || 'Already linked to this plot'}</td>
            </tr>
          {/each}
        </tbody>
      </table>
    </div>
  </details>
{/if}

{#if scan.unmatched.length > 0}
  <section class="preview-section" data-bulk-photo-unmatched-section aria-label="Unmatched or skipped files">
    <h3>Unmatched / Skipped Files ({scan.unmatched.length})</h3>
    <div class="table-scroll">
      <table class="bulk-table" data-bulk-photo-unmatched-table>
        <thead>
          <tr>
            <th scope="col">File</th>
            <th scope="col">Parsed Plot</th>
            <th scope="col">Reason Skipped</th>
          </tr>
        </thead>
        <tbody>
          {#each scan.unmatched as skipped (`${skipped.sourcePath}:${skipped.fileName}`)}
            <tr data-bulk-unmatched-row>
              <td class="file-cell">{skipped.relativePath || skipped.fileName}</td>
              <td class="mono-cell">{skipped.parsedPlotHint || '—'}</td>
              <td>{skipped.reason}</td>
            </tr>
          {/each}
        </tbody>
      </table>
    </div>
  </section>
{/if}

<style>
  .scan-summary {
    display: flex;
    flex-wrap: wrap;
    gap: 0.9rem;
    padding: 0.55rem 0.8rem;
    background: var(--vpro-surface);
    border: 1px solid var(--vpro-border);
    border-left: 4px solid var(--vpro-navy);
    border-radius: 0.3rem;
    font-size: 0.82rem;
    color: var(--vpro-ink);
  }
  .preview-section,
  .secondary-section {
    display: grid;
    gap: 0.45rem;
    padding: 0.7rem 0.85rem;
    background: var(--vpro-surface);
    border: 1px solid var(--vpro-border);
    border-radius: 0.35rem;
  }
  .secondary-section > summary {
    cursor: pointer;
    font-weight: 600;
    font-size: 0.86rem;
    color: var(--vpro-navy);
  }
  .section-head {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    justify-content: space-between;
    gap: 0.5rem;
  }
  .preview-section h3 {
    margin: 0;
    font-size: 0.9rem;
    color: var(--vpro-navy);
  }
  .section-actions {
    display: flex;
    gap: 0.65rem;
  }
  .btn-link {
    border: 0;
    background: transparent;
    color: var(--vpro-navy);
    font-weight: 600;
    font-size: 0.8rem;
    cursor: pointer;
    text-decoration: underline;
    padding: 0;
  }
  .btn-link:disabled {
    opacity: 0.5;
    cursor: not-allowed;
  }
  .empty-note {
    margin: 0;
    font-size: 0.82rem;
    color: var(--vpro-ink-secondary);
  }
  .table-scroll {
    max-width: 100%;
    max-height: 260px;
    overflow: auto;
    border: 1px solid var(--vpro-border);
    border-radius: 0.25rem;
  }
  .bulk-table {
    width: 100%;
    border-collapse: collapse;
    font-size: 0.82rem;
  }
  .bulk-table th,
  .bulk-table td {
    padding: 0.42rem 0.55rem;
    text-align: left;
    border-bottom: 1px solid var(--vpro-border);
    vertical-align: top;
  }
  .bulk-table thead th {
    position: sticky;
    top: 0;
    background: var(--vpro-canvas);
    color: var(--vpro-navy);
    font-weight: 700;
    white-space: nowrap;
  }
  .check-col {
    width: 2rem;
    text-align: center;
  }
  .mono-cell {
    font-family: var(--vpro-mono, ui-monospace, SFMono-Regular, Menlo, monospace);
    font-variant-numeric: tabular-nums;
    font-weight: 600;
    white-space: nowrap;
  }
  .file-cell {
    overflow-wrap: anywhere;
  }
  .slot-cell,
  .meta-cell {
    white-space: nowrap;
  }
  .match-pill {
    display: inline-block;
    margin-left: 0.35rem;
    padding: 0.08rem 0.35rem;
    border-radius: 999px;
    border: 1px solid var(--vpro-border);
    background: var(--vpro-canvas);
    font-size: 0.72rem;
    color: var(--vpro-ink-secondary);
  }
</style>
