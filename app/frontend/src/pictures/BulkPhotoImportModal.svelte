<script lang="ts">
  import { untrack } from 'svelte';
  import type { BulkPhotoScanResult } from '../../bindings/github.com/boostao/vpro/app';
  import ModalDialogTrap from '../shared/ModalDialogTrap.svelte';
  import { formatError } from '../shared/readRequests';
  import { notifications } from '../shell/notificationService.svelte';
  import { IS_WEB_READONLY } from '../web/runtimeMode';
  import BulkPhotoPreviewTables from './BulkPhotoPreviewTables.svelte';
  import {
    candidateSelectionKey,
    defaultBulkPhotoImportPort,
    normalizeBulkPhotoImportResult,
    normalizeBulkPhotoScan,
    selectConfirmedCandidates,
    type BulkPhotoImportPort,
    type NormalizedBulkPhotoImportResult,
    type NormalizedBulkPhotoScan,
  } from './bulkPhotoImport';

  interface Props {
    open: boolean;
    contextId: string;
    project: string;
    initialDir?: string;
    port?: BulkPhotoImportPort;
    initialScan?: BulkPhotoScanResult | null;
    onBusyChange?: (busy: boolean) => void;
    onImported: (result: NormalizedBulkPhotoImportResult) => void;
    onClose: () => void;
  }

  let {
    open,
    contextId,
    project,
    initialDir = '',
    port = defaultBulkPhotoImportPort,
    initialScan = null,
    onBusyChange,
    onImported,
    onClose,
  }: Props = $props();

  const seedScan = untrack(() => normalizeBulkPhotoScan(initialScan));
  let folderPath = $state(seedScan?.folderPath ?? '');
  let recursive = $state(seedScan?.recursive ?? false);
  let scan = $state.raw<NormalizedBulkPhotoScan | null>(seedScan);
  let selectedKeys = $state<Set<string>>(
    new Set(seedScan ? seedScan.matched.map((item) => candidateSelectionKey(item)) : [])
  );
  let picking = $state(false);
  let scanning = $state(false);
  let importing = $state(false);
  let errorMessage = $state('');
  let scanGen = 0;

  const busy = $derived(picking || scanning || importing);
  const selectedCount = $derived(
    scan ? scan.matched.filter((item) => selectedKeys.has(candidateSelectionKey(item))).length : 0
  );

  $effect(() => {
    onBusyChange?.(busy);
  });

  function applyScan(next: NormalizedBulkPhotoScan | null) {
    scan = next;
    selectedKeys = new Set(next ? next.matched.map((item) => candidateSelectionKey(item)) : []);
  }

  function toggleCandidate(key: string, checked: boolean) {
    const next = new Set(selectedKeys);
    if (checked) next.add(key);
    else next.delete(key);
    selectedKeys = next;
  }

  function setAllCandidates(checked: boolean) {
    if (!scan) return;
    selectedKeys = checked ? new Set(scan.matched.map((item) => candidateSelectionKey(item))) : new Set();
  }

  function handleClose() {
    if (busy) return;
    scanGen += 1;
    errorMessage = '';
    onClose();
  }

  async function chooseFolder() {
    if (IS_WEB_READONLY || !contextId || busy) return;
    picking = true;
    errorMessage = '';
    try {
      const chosen = await port.chooseDirectory('Select Field Photo Folder', folderPath || initialDir);
      if (!chosen) return;
      folderPath = chosen;
    } catch (cause) {
      errorMessage = formatError(cause);
      notifications.error('Folder picker failed', errorMessage, {
        category: 'entry',
        source: 'Plot Pictures',
        contextTag: project || undefined,
      });
      return;
    } finally {
      picking = false;
    }
    await scanFolder();
  }

  async function scanFolder() {
    if (IS_WEB_READONLY || !contextId || !folderPath || busy) return;
    scanGen += 1;
    const currentGen = scanGen;
    scanning = true;
    errorMessage = '';
    try {
      const raw = await port.scanFolder(contextId, { folderPath, recursive });
      if (currentGen !== scanGen) return;
      const normalized = normalizeBulkPhotoScan(raw);
      if (!normalized) {
        throw new Error('Folder scan returned no preview data.');
      }
      folderPath = normalized.folderPath || folderPath;
      applyScan(normalized);
    } catch (cause) {
      if (currentGen === scanGen) {
        applyScan(null);
        errorMessage = formatError(cause);
        notifications.error('Photo folder scan failed', errorMessage, {
          category: 'entry',
          source: 'Plot Pictures',
          contextTag: project || undefined,
        });
      }
    } finally {
      if (currentGen === scanGen) {
        scanning = false;
      }
    }
  }

  function handleRecursiveChange(checked: boolean) {
    recursive = checked;
    if (folderPath && !busy) {
      void scanFolder();
    }
  }

  async function confirmImport() {
    if (IS_WEB_READONLY || !contextId || !scan || busy) return;
    const confirmed = selectConfirmedCandidates(scan.matched, selectedKeys);
    if (confirmed.length === 0) {
      errorMessage = 'Select at least one matched photo before importing.';
      return;
    }
    importing = true;
    errorMessage = '';
    try {
      const raw = await port.importPhotos(contextId, {
        folderPath: scan.folderPath || folderPath,
        confirmed,
      });
      const result = normalizeBulkPhotoImportResult(raw);
      if (!result) {
        throw new Error('Bulk photo import returned no summary.');
      }
      onImported(result);
    } catch (cause) {
      errorMessage = formatError(cause);
      notifications.error('Bulk photo import failed', errorMessage, {
        category: 'entry',
        source: 'Plot Pictures',
        contextTag: project || undefined,
      });
    } finally {
      importing = false;
    }
  }
</script>

{#if !IS_WEB_READONLY && open}
  <div class="bulk-modal-backdrop" data-bulk-photo-modal>
    <div
      class="bulk-modal-dialog"
      role="dialog"
      aria-modal="true"
      aria-labelledby="bulk-photo-modal-title"
      tabindex="-1"
    >
      <ModalDialogTrap
        onEscape={handleClose}
        escapeDisabled={busy}
        initialFocusSelector="[data-bulk-photo-choose-folder]"
      />

      <header class="bulk-modal-header">
        <div>
          <p class="bulk-eyebrow">OPT-IN FOLDER IMPORT</p>
          <h2 id="bulk-photo-modal-title">Import Plot Photos from Folder</h2>
          <p class="bulk-subtitle">
            Project <strong>{project}</strong> · Matches filenames like <code>PlotNumber-1.jpg</code>,
            <code>PlotNumber_1.jpg</code>, or <code>PlotNumber.jpg</code>.
          </p>
        </div>
        <button type="button" class="btn-header-close" data-bulk-photo-close disabled={busy} onclick={handleClose}>
          Close
        </button>
      </header>

      <div class="bulk-modal-body">
        <section class="step-card" aria-label="Step 1: Choose photo folder">
          <div class="step-row">
            <button
              type="button"
              class="btn-primary"
              data-bulk-photo-choose-folder
              disabled={busy}
              onclick={() => void chooseFolder()}
            >
              {picking ? 'Opening Folder Picker...' : folderPath ? 'Change Folder...' : 'Choose Folder...'}
            </button>
            <label class="recursive-toggle">
              <input
                type="checkbox"
                data-bulk-photo-recursive
                checked={recursive}
                disabled={busy}
                onchange={(e) => handleRecursiveChange(e.currentTarget.checked)}
              />
              <span>Include subfolders</span>
            </label>
            {#if folderPath}
              <button
                type="button"
                class="btn-outline"
                data-bulk-photo-scan
                disabled={busy}
                onclick={() => void scanFolder()}
              >
                {scanning ? 'Scanning...' : 'Rescan Folder'}
              </button>
            {/if}
          </div>
          <p class="folder-readout" data-bulk-photo-folder-path>
            {#if folderPath}
              Folder: <code>{folderPath}</code>
            {:else}
              Choose a local folder of JPEG, PNG, or WebP field photos to preview matches before importing.
            {/if}
          </p>
        </section>

        {#if errorMessage}
          <p class="bulk-error" role="alert" data-bulk-photo-error>{errorMessage}</p>
        {/if}

        {#if scan}
          <BulkPhotoPreviewTables
            {scan}
            {selectedKeys}
            {busy}
            onToggleCandidate={toggleCandidate}
            onSetAll={setAllCandidates}
          />
        {/if}
      </div>

      <footer class="bulk-modal-footer">
        <p class="footer-note">
          Scanning never writes files or database rows. Imported batches can be reversed with one click.
        </p>
        <div class="footer-actions">
          <button type="button" class="btn-outline" data-bulk-photo-cancel disabled={busy} onclick={handleClose}>
            Cancel
          </button>
          <button
            type="button"
            class="btn-primary"
            data-bulk-photo-confirm
            disabled={busy || !scan || selectedCount === 0}
            onclick={() => void confirmImport()}
          >
            {#if importing}
              Importing Photos...
            {:else}
              Import {selectedCount} Selected Photo{selectedCount === 1 ? '' : 's'}
            {/if}
          </button>
        </div>
      </footer>
    </div>
  </div>
{/if}

<style>
  .bulk-modal-backdrop {
    position: fixed;
    inset: 0;
    z-index: 60;
    background: rgba(15, 23, 42, 0.58);
    display: grid;
    place-items: center;
    padding: 1rem;
  }
  .bulk-modal-dialog {
    width: min(980px, 96vw);
    max-height: min(88vh, 840px);
    background: var(--vpro-surface);
    border: 1px solid var(--vpro-border);
    border-radius: 6px;
    display: flex;
    flex-direction: column;
    overflow: hidden;
    box-shadow: 0 20px 50px rgba(0, 0, 0, 0.28);
  }
  .bulk-modal-header {
    flex: 0 0 auto;
    background: var(--vpro-navy);
    color: var(--vpro-surface);
    border-bottom: 4px solid var(--vpro-gold);
    padding: 0.85rem 1.1rem;
    display: flex;
    align-items: flex-start;
    justify-content: space-between;
    gap: 0.75rem;
  }
  .bulk-eyebrow {
    margin: 0;
    font-size: 0.7rem;
    letter-spacing: 0.08em;
    font-weight: 700;
    color: var(--vpro-gold);
  }
  .bulk-modal-header h2 {
    margin: 0.15rem 0 0.2rem;
    font-size: 1.1rem;
    color: var(--vpro-surface);
  }
  .bulk-subtitle {
    margin: 0;
    font-size: 0.8rem;
    opacity: 0.92;
  }
  .bulk-subtitle code {
    font-family: var(--vpro-mono, ui-monospace, SFMono-Regular, Menlo, monospace);
    font-size: 0.78rem;
  }
  .btn-header-close {
    background: rgba(255, 255, 255, 0.14);
    color: var(--vpro-surface);
    border: 1px solid rgba(255, 255, 255, 0.35);
    border-radius: 4px;
    padding: 0.4rem 0.75rem;
    font-weight: 600;
    font-size: 0.82rem;
    cursor: pointer;
  }
  .bulk-modal-body {
    flex: 1 1 auto;
    min-height: 0;
    overflow-y: auto;
    padding: 1rem 1.1rem;
    display: grid;
    gap: 0.85rem;
    align-content: start;
    background: var(--vpro-canvas);
  }
  .step-card {
    display: grid;
    gap: 0.55rem;
    padding: 0.75rem 0.9rem;
    background: var(--vpro-surface);
    border: 1px solid var(--vpro-border);
    border-radius: 0.35rem;
  }
  .step-row {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 0.75rem;
  }
  .recursive-toggle {
    display: inline-flex;
    align-items: center;
    gap: 0.4rem;
    font-size: 0.84rem;
    color: var(--vpro-ink);
  }
  .folder-readout {
    margin: 0;
    font-size: 0.82rem;
    color: var(--vpro-ink-secondary);
    overflow-wrap: anywhere;
  }
  .bulk-error {
    margin: 0;
    padding: 0.55rem 0.8rem;
    background: var(--vpro-error-bg);
    border-left: 4px solid var(--vpro-error);
    border-radius: 0.3rem;
    color: var(--vpro-error);
    font-size: 0.84rem;
    font-weight: 600;
  }
  .bulk-modal-footer {
    flex: 0 0 auto;
    padding: 0.75rem 1.1rem;
    background: var(--vpro-surface);
    border-top: 1px solid var(--vpro-border);
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    justify-content: space-between;
    gap: 0.75rem;
  }
  .footer-note {
    margin: 0;
    font-size: 0.78rem;
    color: var(--vpro-ink-secondary);
  }
  .footer-actions {
    display: flex;
    flex-wrap: wrap;
    gap: 0.5rem;
  }
  .btn-primary {
    min-height: 2.3rem;
    padding: 0.42rem 0.85rem;
    border: 1px solid var(--vpro-navy);
    border-radius: 0.3rem;
    background: var(--vpro-navy);
    color: var(--vpro-surface);
    font-weight: 600;
    font-size: 0.84rem;
    cursor: pointer;
  }
  .btn-outline {
    min-height: 2.3rem;
    padding: 0.42rem 0.8rem;
    border: 1px solid var(--vpro-border-strong);
    border-radius: 0.3rem;
    background: var(--vpro-surface);
    color: var(--vpro-navy);
    font-weight: 600;
    font-size: 0.84rem;
    cursor: pointer;
  }
  button:disabled {
    opacity: 0.55;
    cursor: not-allowed;
  }
</style>
