<script lang="ts">
  import { onDestroy, onMount } from 'svelte';
  import ModalDialogTrap from '../shared/ModalDialogTrap.svelte';
  import { formatError } from '../shared/readRequests';
  import {
    defaultSIVIParentCreatePort,
    SIVI_PLOT_TYPES,
    validateCreateSIVIPlotDraft,
    type SIVIParentCreatePort,
    type SIVIPlotType,
    type CreateSIVIPlotResult,
    type SIVICreatedPlotEntry,
  } from './siviParentCreate';

  let {
    contextId,
    activeProject,
    activeSu = 'None',
    open = true,
    operationHeld = false,
    port = defaultSIVIParentCreatePort,
    onBusyChange,
    oncreated,
    onundone,
    onclose,
  }: {
    contextId: string;
    activeProject: string;
    activeSu?: string;
    open?: boolean;
    operationHeld?: boolean;
    port?: SIVIParentCreatePort;
    onBusyChange?: (busy: boolean) => void;
    oncreated?: (result: CreateSIVIPlotResult) => void | Promise<void>;
    onundone?: (plotNumber: string) => void | Promise<void>;
    onclose?: () => void;
  } = $props();

  let plotNumber = $state('');
  let plotType = $state<SIVIPlotType>('Ground');
  let projectId = $state('');
  let fieldNumber = $state('');
  let date = $state('');
  let siteSurveyor = $state('');
  let svPolygonNumber = $state('');
  let zone = $state('');
  let subZone = $state('');
  let siteSeries = $state('');
  let userSiteUnit = $state('');
  let addToActiveSu = $state(false);

  let createdPlots = $state<SIVICreatedPlotEntry[]>([]);
  let confirmUndoId = $state<string | null>(null);
  let busy = $state(false);
  let historyBusy = $state(false);
  let error = $state<string | null>(null);
  let status = $state<string | null>(null);
  let generation = 0;
  let historyGen = 0;

  function reportBusy() {
    onBusyChange?.(busy || historyBusy);
  }

  function setBusy(next: boolean) {
    busy = next;
    reportBusy();
  }

  function buildDraftFields(includeSuFlag = addToActiveSu) {
    return {
      plotNumber,
      plotType,
      projectId: projectId || undefined,
      fieldNumber: fieldNumber || undefined,
      date: date || undefined,
      siteSurveyor: siteSurveyor || undefined,
      svPolygonNumber: svPolygonNumber || undefined,
      zone: zone || undefined,
      subZone: subZone || undefined,
      siteSeries: siteSeries || undefined,
      userSiteUnit: userSiteUnit || undefined,
      addToActiveSu: includeSuFlag,
    };
  }

  const draftErrors = $derived(validateCreateSIVIPlotDraft(buildDraftFields()));

  const hasValidationErrors = $derived(Object.keys(draftErrors).length > 0);

  onMount(() => {
    void refreshHistory();
  });

  onDestroy(() => {
    generation++;
    historyGen++;
    onBusyChange?.(false);
  });

  async function refreshHistory() {
    const hGen = ++historyGen;
    historyBusy = true;
    reportBusy();
    try {
      const list = await port.listCreatedPlots(contextId);
      if (hGen !== historyGen) return;
      createdPlots = list ?? [];
    } catch (cause) {
      if (hGen === historyGen) error = `Failed reading SIVI plot creation history: ${formatError(cause)}`;
    } finally {
      if (hGen === historyGen) {
        historyBusy = false;
        reportBusy();
      }
    }
  }

  async function runPlotMutation<T>(
    errorPrefix: string,
    execute: () => Promise<T>,
    onApplied: (res: T) => void | Promise<void>
  ) {
    const gen = ++generation;
    historyGen++;
    historyBusy = false;
    setBusy(true);
    error = null;
    status = null;
    try {
      const res = await execute();
      if (gen !== generation) return;
      const list = await port.listCreatedPlots(contextId);
      if (gen !== generation) return;
      createdPlots = list ?? [];
      setBusy(false);
      await onApplied(res);
    } catch (cause) {
      if (gen === generation) error = `${errorPrefix}: ${formatError(cause)}`;
    } finally {
      if (gen === generation && busy) setBusy(false);
    }
  }

  async function submitCreate() {
    if (busy || operationHeld) {
      error = 'Wait for the current operation or decision before creating a SIVI plot.';
      return;
    }
    const req = $state.snapshot({
      requestId: crypto.randomUUID(),
      ...buildDraftFields(activeSu !== 'None' ? addToActiveSu : false),
    });
    const errs = validateCreateSIVIPlotDraft(req);
    if (Object.keys(errs).length > 0) {
      error = Object.values(errs)[0];
      return;
    }
    await runPlotMutation(
      'Create SIVI plot failed',
      () => port.createPlot(contextId, req),
      async (res) => {
        status = `Created FS1333 SIVI ${res.plotType} plot "${res.plotNumber}" (${res.auditRowCount} audit row(s)).`;
        plotNumber = '';
        fieldNumber = '';
        if (oncreated) await oncreated(res);
      }
    );
  }

  async function executeUndo(entry: SIVICreatedPlotEntry) {
    if (busy || operationHeld) {
      error = 'Wait for the current operation or decision before undoing SIVI plot creation.';
      return;
    }
    const req = $state.snapshot({
      requestId: crypto.randomUUID(),
      creationRequestId: entry.requestId,
      plotNumber: entry.plotNumber,
    });
    await runPlotMutation(
      'Undo SIVI plot creation failed',
      () => port.undoCreatePlot(contextId, req),
      async (res) => {
        confirmUndoId = null;
        status = `Undid SIVI plot creation "${res.plotNumber}" cleanly.`;
        if (onundone) await onundone(res.plotNumber);
      }
    );
  }
</script>

{#if open}
  <div
    class="rounded border border-vpro-border bg-white shadow-lg"
    role="dialog"
    aria-modal="true"
    aria-label="Create FS1333 SIVI Parent Plot"
  >
    <ModalDialogTrap
      onEscape={() => onclose?.()}
      escapeDisabled={busy || !onclose}
      initialFocusSelector="#sivi-create-plot"
    />
    <header
      class="flex items-center justify-between border-b-[3px] border-b-vpro-gold bg-vpro-navy px-5 py-3 text-white"
    >
      <div>
        <p class="text-xs font-semibold uppercase tracking-wider text-vpro-gold">
          FS1333 Site Inspection &amp; Vegetation Inventory
        </p>
        <h3 class="m-0 text-base font-semibold text-white">Create SIVI Parent Plot ({activeProject})</h3>
      </div>
      {#if onclose}
        <button
          type="button"
          disabled={busy}
          class="rounded border border-white/40 px-3 py-1 text-xs font-medium text-white hover:bg-white/10"
          onclick={onclose}
        >
          Close
        </button>
      {/if}
    </header>

    <div class="space-y-4 p-5">
      {#if error}
        <p role="alert" class="rounded border-l-4 border-red-700 bg-red-50 p-3 text-xs text-red-900">{error}</p>
      {/if}
      {#if status}
        <p role="status" class="rounded border-l-4 border-vpro-navy bg-vpro-surface-subtle p-3 text-xs text-vpro-ink">
          {status}
        </p>
      {/if}

      <div class="grid grid-cols-1 gap-3 sm:grid-cols-3">
        <div class="space-y-1">
          <label class="block text-xs font-semibold text-vpro-ink-secondary" for="sivi-create-plot">
            PlotNumber (required, max 7 characters)
          </label>
          <input
            id="sivi-create-plot"
            type="text"
            class="w-full rounded border border-vpro-border p-2 text-sm font-mono"
            bind:value={plotNumber}
            disabled={busy}
            aria-invalid={!!draftErrors.plotNumber && plotNumber !== ''}
          />
          {#if draftErrors.plotNumber && plotNumber !== ''}
            <p role="alert" class="text-xs text-red-700">{draftErrors.plotNumber}</p>
          {/if}
        </div>

        <div class="space-y-1">
          <label class="block text-xs font-semibold text-vpro-ink-secondary" for="sivi-create-type">
            SIVI PlotType
          </label>
          <select
            id="sivi-create-type"
            class="w-full rounded border border-vpro-border p-2 text-sm"
            bind:value={plotType}
            disabled={busy}
          >
            {#each SIVI_PLOT_TYPES as pt}
              <option value={pt}>{pt}</option>
            {/each}
          </select>
        </div>

        <div class="space-y-1">
          <label class="block text-xs font-semibold text-vpro-ink-secondary" for="sivi-create-polygon">
            SV_PolygonNumber (max 25)
          </label>
          <input
            id="sivi-create-polygon"
            type="text"
            class="w-full rounded border border-vpro-border p-2 text-sm font-mono"
            bind:value={svPolygonNumber}
            disabled={busy}
          />
          {#if draftErrors.svPolygonNumber}
            <p role="alert" class="text-xs text-red-700">{draftErrors.svPolygonNumber}</p>
          {/if}
        </div>

        <div class="space-y-1">
          <label class="block text-xs font-semibold text-vpro-ink-secondary" for="sivi-create-fieldnum">
            FieldNumber (max 50)
          </label>
          <input
            id="sivi-create-fieldnum"
            type="text"
            class="w-full rounded border border-vpro-border p-2 text-sm"
            bind:value={fieldNumber}
            disabled={busy}
          />
        </div>

        <div class="space-y-1">
          <label class="block text-xs font-semibold text-vpro-ink-secondary" for="sivi-create-date">
            Survey Date (YYYY-MM-DD)
          </label>
          <input
            id="sivi-create-date"
            type="text"
            class="w-full rounded border border-vpro-border p-2 text-sm font-mono"
            bind:value={date}
            disabled={busy}
            placeholder="2026-07-15"
          />
          {#if draftErrors.date}
            <p role="alert" class="text-xs text-red-700">{draftErrors.date}</p>
          {/if}
        </div>

        <div class="space-y-1">
          <label class="block text-xs font-semibold text-vpro-ink-secondary" for="sivi-create-surveyor">
            SiteSurveyor (max 30)
          </label>
          <input
            id="sivi-create-surveyor"
            type="text"
            class="w-full rounded border border-vpro-border p-2 text-sm"
            bind:value={siteSurveyor}
            disabled={busy}
          />
        </div>

        <div class="space-y-1">
          <label class="block text-xs font-semibold text-vpro-ink-secondary" for="sivi-create-zone">
            BEC Zone (max 4)
          </label>
          <input
            id="sivi-create-zone"
            type="text"
            class="w-full rounded border border-vpro-border p-2 text-sm font-mono"
            bind:value={zone}
            disabled={busy}
          />
        </div>

        <div class="space-y-1">
          <label class="block text-xs font-semibold text-vpro-ink-secondary" for="sivi-create-subzone">
            SubZone (max 8)
          </label>
          <input
            id="sivi-create-subzone"
            type="text"
            class="w-full rounded border border-vpro-border p-2 text-sm font-mono"
            bind:value={subZone}
            disabled={busy}
          />
        </div>

        <div class="space-y-1">
          <label class="block text-xs font-semibold text-vpro-ink-secondary" for="sivi-create-series">
            SiteSeries (max 5)
          </label>
          <input
            id="sivi-create-series"
            type="text"
            class="w-full rounded border border-vpro-border p-2 text-sm font-mono"
            bind:value={siteSeries}
            disabled={busy}
          />
        </div>

        <div class="space-y-1">
          <label class="block text-xs font-semibold text-vpro-ink-secondary" for="sivi-create-pid">
            ProjectID (max 30, optional)
          </label>
          <input
            id="sivi-create-pid"
            type="text"
            class="w-full rounded border border-vpro-border p-2 text-sm font-mono"
            bind:value={projectId}
            disabled={busy}
            placeholder={activeProject}
          />
        </div>

        <div class="space-y-1 sm:col-span-2">
          <label class="block text-xs font-semibold text-vpro-ink-secondary" for="sivi-create-usu">
            UserSiteUnit (max 100, optional)
          </label>
          <input
            id="sivi-create-usu"
            type="text"
            class="w-full rounded border border-vpro-border p-2 text-sm font-mono"
            bind:value={userSiteUnit}
            disabled={busy}
          />
        </div>
      </div>

      {#if activeSu !== 'None'}
        <label class="flex items-center gap-2 text-xs text-vpro-ink">
          <input type="checkbox" bind:checked={addToActiveSu} disabled={busy} />
          Also append new plot into active Site Unit table ({activeSu})
        </label>
      {/if}

      <div class="flex items-center justify-end gap-3 border-t border-vpro-border pt-3">
        <button
          type="button"
          disabled={busy || hasValidationErrors}
          class="rounded border-2 border-vpro-gold bg-vpro-navy px-5 py-2 text-sm font-semibold text-white hover:bg-vpro-navy-dark disabled:opacity-50"
          onclick={submitCreate}
        >
          Create SIVI Plot
        </button>
      </div>

      {#if createdPlots.length > 0}
        <fieldset class="space-y-2 rounded border border-vpro-border border-t-[3px] border-t-vpro-gold p-3">
          <legend class="px-1 text-xs font-semibold text-vpro-navy">Recent SIVI Plot Creations</legend>
          <div class="max-h-44 overflow-y-auto">
            <table class="w-full text-left text-xs">
              <thead class="bg-vpro-canvas text-vpro-ink-secondary">
                <tr>
                  <th class="p-2">PlotNumber</th>
                  <th class="p-2">PlotType</th>
                  <th class="p-2">Polygon</th>
                  <th class="p-2">Created</th>
                  <th class="p-2">Action</th>
                </tr>
              </thead>
              <tbody>
                {#each createdPlots as item (item.requestId)}
                  <tr class="border-t border-vpro-rail">
                    <td class="p-2 font-mono font-semibold">{item.plotNumber}</td>
                    <td class="p-2">{item.plotType}</td>
                    <td class="p-2 font-mono">{item.svPolygonNumber || '-'}</td>
                    <td class="p-2">{item.createdAt}</td>
                    <td class="p-2">
                      {#if item.undone}
                        <span class="text-vpro-ink-muted">Undone ({item.undoneAt})</span>
                      {:else if !item.canUndo}
                        <span class="text-vpro-ink-muted">Has child rows (locked)</span>
                      {:else if confirmUndoId === item.requestId}
                        <div class="flex items-center gap-1">
                          <button
                            type="button"
                            disabled={busy}
                            class="rounded bg-red-700 px-2 py-1 text-xs font-semibold text-white hover:bg-red-800"
                            onclick={() => executeUndo(item)}
                          >
                            Confirm Undo
                          </button>
                          <button
                            type="button"
                            disabled={busy}
                            class="rounded border border-vpro-border px-2 py-1 text-xs"
                            onclick={() => {
                              confirmUndoId = null;
                            }}
                          >
                            Cancel
                          </button>
                        </div>
                      {:else}
                        <button
                          type="button"
                          disabled={busy}
                          class="rounded border border-vpro-navy px-2 py-1 text-xs font-medium text-vpro-navy hover:bg-vpro-surface-subtle"
                          onclick={() => {
                            confirmUndoId = item.requestId;
                          }}
                        >
                          Undo Plot Creation
                        </button>
                      {/if}
                    </td>
                  </tr>
                {/each}
              </tbody>
            </table>
          </div>
        </fieldset>
      {/if}
    </div>
  </div>
{/if}
