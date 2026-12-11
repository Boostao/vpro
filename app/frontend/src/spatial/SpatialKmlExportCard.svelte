<script lang="ts">
  import { ExternalLink, Globe } from '@lucide/svelte';
  import { SpatialService } from '../../bindings/github.com/boostao/vpro/app';
  import { IS_WEB_READONLY } from '../web/runtimeMode';
  import { buildDefaultKmlPlaceName, openExportedKmlFile, type OneStepKmlExportResult } from './spatialExportDialogs';

  let {
    contextId,
    project,
    su,
    plotCount = 0,
    exporting = false,
    outcome = null,
    loading = false,
    mutating = false,
    onExportKml,
    onOpenKmlFile,
  }: {
    contextId: string;
    project: string;
    su: string;
    plotCount?: number;
    exporting?: boolean;
    outcome?: OneStepKmlExportResult | null;
    loading?: boolean;
    mutating?: boolean;
    onExportKml?: (opts: {
      placeName: string;
      descriptionField: string;
      openAfterExport: boolean;
    }) => Promise<void> | void;
    onOpenKmlFile?: (path: string) => Promise<boolean> | Promise<void> | void;
  } = $props();

  let customPlaceName = $state('');
  let customDescriptionField = $state('');
  let availableFields = $state<string[]>([]);
  let fieldsLoadedForContext = $state('');
  let loadingFields = $state(false);
  let openStatusNote = $state('');

  const hasActiveSu = $derived(Boolean(su && su !== 'None'));
  const defaultPlaceName = $derived(buildDefaultKmlPlaceName(project, su));
  const effectivePlaceName = $derived(customPlaceName.trim() || defaultPlaceName);
  const scopeSummary = $derived(
    hasActiveSu
      ? `Site Unit: ${su} (${plotCount} ${plotCount === 1 ? 'plot' : 'plots'})`
      : `Project: ${project || 'Active Project'} (${plotCount} ${plotCount === 1 ? 'plot' : 'plots'})`
  );

  async function ensureDescriptionFieldsLoaded() {
    if (!contextId || loadingFields || fieldsLoadedForContext === contextId) return;
    if (typeof SpatialService?.GetGoogleEarthDescriptionFields !== 'function') return;
    loadingFields = true;
    try {
      const res = await SpatialService.GetGoogleEarthDescriptionFields(contextId);
      availableFields = (res?.fields ?? []).map((f) => f.name).filter(Boolean);
      fieldsLoadedForContext = contextId;
    } catch {
      // Keep default PlotRepresenting / Zone fallback cleanly
    } finally {
      loadingFields = false;
    }
  }

  function triggerExport(openAfterExport: boolean) {
    openStatusNote = '';
    void onExportKml?.({
      placeName: effectivePlaceName,
      descriptionField: customDescriptionField.trim(),
      openAfterExport,
    });
  }

  async function reopenSavedKml() {
    if (!outcome?.path) return;
    const res = await openExportedKmlFile(outcome.path, onOpenKmlFile);
    openStatusNote = res.note;
  }
</script>

<div class="wb-card wb-kml-card" data-kml-export-panel>
  <div class="wb-card-head">
    <h2 class="wb-kml-title">
      <Globe size={15} aria-hidden="true" />
      <span>{IS_WEB_READONLY ? 'Download Google Earth KML (.kml)' : 'Google Earth KML (.kml)'}</span>
    </h2>
    <span class="wb-kml-scope-pill" data-kml-scope-pill>{scopeSummary}</span>
  </div>

  <p class="wb-muted">
    {IS_WEB_READONLY
      ? 'Download all plotted coordinates in the current scope as a Google Earth KML file.'
      : hasActiveSu
        ? `Export all plotted coordinates in the active Site Unit table (${su}) in one step.`
        : 'Export all plotted coordinates in the active project in one step.'}
  </p>

  <div class="wb-btn-row">
    <button
      type="button"
      class="wb-btn wb-btn-primary"
      data-kml-export-run
      disabled={exporting || loading || mutating || !contextId}
      onclick={() => triggerExport(false)}
    >
      {#if exporting}
        {IS_WEB_READONLY ? 'Preparing KML...' : 'Exporting KML...'}
      {:else}
        {IS_WEB_READONLY ? 'Download KML (.kml)' : 'Export KML...'}
      {/if}
    </button>

    {#if !IS_WEB_READONLY}
      <button
        type="button"
        class="wb-btn wb-btn-gold"
        data-kml-export-open-run
        disabled={exporting || loading || mutating || !contextId}
        onclick={() => triggerExport(true)}
      >
        <ExternalLink size={13} aria-hidden="true" />
        <span>Export &amp; Open in Google Earth</span>
      </button>
    {/if}
  </div>

  <details
    class="wb-kml-options"
    ontoggle={(e) => {
      if ((e.currentTarget as HTMLDetailsElement).open) void ensureDescriptionFieldsLoaded();
    }}
  >
    <summary>KML label options (optional)</summary>
    <div class="wb-kml-options-body">
      <label class="wb-gpkg-field">
        <span>Place Name</span>
        <input
          type="text"
          class="wb-input"
          data-kml-place-name-input
          bind:value={customPlaceName}
          placeholder={defaultPlaceName}
          disabled={exporting}
        />
      </label>
      <label class="wb-gpkg-field">
        <span>Placemark Description Field</span>
        <select
          class="wb-input"
          data-kml-desc-field-select
          bind:value={customDescriptionField}
          disabled={exporting || loadingFields}
        >
          <option value="">Default (saved preference / PlotRepresenting)</option>
          {#each availableFields as fieldName (fieldName)}
            <option value={fieldName}>{fieldName}</option>
          {/each}
        </select>
      </label>
    </div>
  </details>

  {#if outcome && outcome.status === 'exported'}
    <div class="wb-alert wb-alert-ok wb-kml-outcome" role="status" data-kml-export-outcome>
      <div>
        {IS_WEB_READONLY ? 'Downloaded' : 'Exported'}
        <strong>{outcome.placemarkCount}</strong>
        {outcome.placemarkCount === 1 ? 'placemark' : 'placemarks'}
        {#if !IS_WEB_READONLY && outcome.path}
          to <span class="mono">{outcome.path}</span>
        {/if}
      </div>
      {#if openStatusNote || outcome.note}
        <div class="wb-muted">{openStatusNote || outcome.note}</div>
      {/if}
      {#if !IS_WEB_READONLY && outcome.path}
        <button type="button" class="wb-link-btn wb-kml-reopen" onclick={() => void reopenSavedKml()}>
          Open in Google Earth
        </button>
      {/if}
    </div>
  {:else if outcome && outcome.status === 'error' && outcome.errorMessage}
    <div class="wb-alert wb-kml-error" role="alert" data-kml-export-error>
      {outcome.errorMessage}
    </div>
  {/if}
</div>

<style>
  .wb-kml-card {
    display: flex;
    flex-direction: column;
    gap: 0.5rem;
    font-size: 0.78rem;
  }
  .wb-kml-title {
    display: inline-flex;
    align-items: center;
    gap: 0.35rem;
  }
  .wb-kml-scope-pill {
    display: inline-flex;
    align-items: center;
    padding: 0.14rem 0.45rem;
    border-radius: 999px;
    background: var(--vpro-navy-tint);
    border: 1px solid var(--vpro-info-border);
    color: var(--vpro-navy);
    font-size: 0.68rem;
    font-weight: 700;
    max-width: 100%;
    overflow-wrap: anywhere;
  }
  .wb-btn-gold {
    display: inline-flex;
    align-items: center;
    gap: 0.3rem;
  }
  .wb-kml-options {
    border: 1px solid var(--vpro-border);
    border-radius: var(--vpro-radius-sm, 4px);
    background: var(--vpro-surface);
    padding: 0.35rem 0.5rem;
    font-size: 0.74rem;
  }
  .wb-kml-options summary {
    cursor: pointer;
    font-weight: 600;
    color: var(--vpro-navy);
    user-select: none;
  }
  .wb-kml-options-body {
    display: flex;
    flex-direction: column;
    gap: 0.45rem;
    padding-top: 0.45rem;
  }
  .wb-kml-outcome {
    display: flex;
    flex-direction: column;
    gap: 0.25rem;
    overflow-wrap: anywhere;
  }
  .wb-kml-reopen {
    align-self: flex-start;
    font-size: 0.73rem;
  }
  .wb-kml-error {
    background: var(--vpro-error-bg);
    border-color: var(--vpro-error-border);
    color: var(--vpro-error-ink);
  }
</style>
