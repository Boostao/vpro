<script lang="ts">
  import { collectImportedPlotNumbers, type NormalizedBulkPhotoImportResult } from './bulkPhotoImport';

  interface Props {
    result: NormalizedBulkPhotoImportResult;
    project: string;
    disabled?: boolean;
    undoing?: boolean;
    onSelectPlot: (plotNumber: string) => void;
    onUndo: () => void | Promise<void>;
    onDismiss: () => void;
  }

  let { result, project, disabled = false, undoing = false, onSelectPlot, onUndo, onDismiss }: Props = $props();

  const importedPlots = $derived(collectImportedPlotNumbers(result));
</script>

<section
  class="bulk-summary-banner"
  role="status"
  data-bulk-photo-summary-banner
  aria-label="Bulk photo import summary"
>
  <div class="bulk-summary-main">
    <strong>
      Imported {result.importedCount} photo{result.importedCount === 1 ? '' : 's'} into {result.project || project}
    </strong>
    {#if result.skippedCount > 0}
      <span class="bulk-summary-note">({result.skippedCount} skipped)</span>
    {/if}
    {#if importedPlots.length > 0}
      <div class="bulk-plot-chips">
        <span>Plots:</span>
        {#each importedPlots as plotId (plotId)}
          <button
            type="button"
            class="bulk-plot-chip"
            data-bulk-imported-plot={plotId}
            disabled={disabled || undoing}
            onclick={() => onSelectPlot(plotId)}
          >
            {plotId}
          </button>
        {/each}
      </div>
    {/if}
  </div>
  <div class="bulk-summary-actions">
    {#if result.batchId}
      <button
        type="button"
        class="bulk-undo-btn"
        data-bulk-photo-undo
        disabled={disabled || undoing}
        onclick={() => void onUndo()}
      >
        {undoing ? 'Undoing Import...' : 'Undo Import'}
      </button>
    {/if}
    <button type="button" class="bulk-dismiss-btn" data-bulk-photo-dismiss disabled={undoing} onclick={onDismiss}>
      Dismiss
    </button>
  </div>
</section>

<style>
  .bulk-summary-banner {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    justify-content: space-between;
    gap: 0.75rem;
    margin: 0.75rem 0;
    padding: 0.65rem 0.85rem;
    background: var(--vpro-success-bg);
    border: 1px solid var(--vpro-border);
    border-left: 4px solid var(--vpro-success);
    border-radius: 0.3rem;
    font-size: 0.84rem;
  }
  .bulk-summary-main {
    display: grid;
    gap: 0.35rem;
    min-width: 0;
  }
  .bulk-summary-note {
    color: var(--vpro-ink-secondary);
  }
  .bulk-plot-chips {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 0.35rem;
  }
  .bulk-plot-chip,
  .bulk-undo-btn,
  .bulk-dismiss-btn {
    border: 1px solid var(--vpro-border-strong);
    border-radius: 0.25rem;
    background: var(--vpro-surface);
    color: var(--vpro-ink);
    padding: 0.3rem 0.6rem;
    cursor: pointer;
  }
  .bulk-plot-chip {
    font-family: var(--vpro-mono, ui-monospace, SFMono-Regular, Menlo, monospace);
    font-variant-numeric: tabular-nums;
    font-size: 0.78rem;
    padding: 0.15rem 0.45rem;
  }
  .bulk-summary-actions {
    display: flex;
    flex-wrap: wrap;
    gap: 0.5rem;
    align-items: center;
  }
  .bulk-undo-btn {
    border-color: var(--vpro-navy);
    color: var(--vpro-navy);
    font-weight: 600;
  }
  button:disabled {
    opacity: 0.5;
    cursor: not-allowed;
  }
</style>
