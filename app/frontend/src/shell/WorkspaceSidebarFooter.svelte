<script lang="ts">
  import { Download } from '@lucide/svelte';
  import type { VPro64ExportOutcome } from '../../bindings/github.com/boostao/vpro/app/internal/interchange/models';

  let {
    isWebReadOnly,
    hasContextId,
    controlsDisabled,
    exportingVPro64,
    lastVPro64Export,
    projectCount,
    onExportVPro64,
  }: {
    isWebReadOnly: boolean;
    hasContextId: boolean;
    controlsDisabled: boolean;
    exportingVPro64: boolean;
    lastVPro64Export: VPro64ExportOutcome | null;
    projectCount: number;
    onExportVPro64: () => void;
  } = $props();
</script>

<!-- Export to VPro64 action -->
{#if !isWebReadOnly}
  <div class="ws-action-block">
    <button
      type="button"
      class="ws-export-btn"
      data-ws-export-vpro64
      title="Save a clean VPro64-compatible database (.db) ready to import into legacy Access VPro64"
      disabled={controlsDisabled || !hasContextId}
      onclick={onExportVPro64}
    >
      <Download size={14} aria-hidden="true" />
      <span>{exportingVPro64 ? 'Exporting to VPro64…' : 'Export to VPro64'}</span>
    </button>
    {#if lastVPro64Export}
      <div class="ws-meta-hint mt-1" title={lastVPro64Export.destinationPath}>
        Last export: {lastVPro64Export.targetProject} ({lastVPro64Export.plotCount} plots)
      </div>
    {/if}
  </div>
{/if}

<div class="sidebar-footer">
  {projectCount}
  {isWebReadOnly ? 'dataset' : 'project'}{projectCount === 1 ? '' : 's'}
</div>

<style>
  .ws-meta-hint {
    font-size: 0.67rem;
    color: var(--vpro-ink-secondary, #475569);
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .ws-action-block {
    padding: 0.65rem 0.75rem;
    border-top: 1px solid rgba(0, 51, 102, 0.08);
  }

  .ws-export-btn {
    width: 100%;
    display: inline-flex;
    align-items: center;
    justify-content: center;
    gap: 0.4rem;
    padding: 0.42rem 0.6rem;
    border: 1px solid var(--vpro-navy, #003366);
    border-radius: 4px;
    background: var(--vpro-surface, #ffffff);
    color: var(--vpro-navy, #003366);
    font-size: 0.75rem;
    font-weight: 600;
    cursor: pointer;
  }

  .ws-export-btn:hover:not(:disabled) {
    background: var(--vpro-navy, #003366);
    color: #ffffff;
  }

  .ws-export-btn:disabled {
    opacity: 0.5;
    cursor: not-allowed;
  }
</style>
