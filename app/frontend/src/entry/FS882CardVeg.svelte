<script lang="ts">
  import { CheckSquare, ChevronDown, Plus, Trash2 } from '@lucide/svelte';
  import { tick } from 'svelte';
  import {
    PlotEntryService,
    type FS882Header,
    type SpeciesItem,
    type VegRecord,
  } from '../../bindings/github.com/boostao/vpro/app';
  import { IS_WEB_READONLY } from '../web/runtimeMode';
  import { classifyVegRowsForClassicCard } from './classicFS882Helpers';
  import { FS882_ACCESS_TEXT_LIMITS, validateHeaderTextConstraint } from './fs882FieldConstraints';
  import type { FS882Controller } from './fs882FormController.svelte';
  import type { HeightField } from './heightEditor';
  import {
    buildSpeciesLookupMap,
    filterSpeciesEntries,
    resolveSpeciesDisplay,
    speciesKey,
    type SpeciesLookupEntry,
  } from './speciesLookupHelpers';

  type StrataNumberKey = 'strataCoverTree' | 'strataCoverShrub' | 'strataCoverHerb' | 'strataCoverMoss';

  interface ActiveSpeciesPopup {
    form: string;
    rowId: number;
    anchorEl: HTMLInputElement;
    filtering: boolean;
  }

  let {
    ctrl,
    extendedShrubsNotice,
  }: {
    ctrl: FS882Controller;
    extendedShrubsNotice: string;
  } = $props();

  let rawStrata = $state<Partial<Record<StrataNumberKey, string>>>({});
  let lastRevisionKey = '';

  // Shared hoisted species autocomplete state (single popup instance for ALL Card 3 rows)
  let activePopup = $state<ActiveSpeciesPopup | null>(null);
  let popupActiveIndex = $state(-1);
  let popupStyle = $state('');
  let popupListEl = $state<HTMLUListElement | undefined>(undefined);
  let remoteSearchResults = $state.raw<SpeciesItem[]>([]);
  let remoteResolvedSpecies = $state.raw<Record<string, SpeciesItem | null>>({});
  const pendingSpeciesLookups = new Set<string>();
  let searchSeq = 0;
  let searchTimer: ReturnType<typeof setTimeout> | null = null;

  $effect(() => {
    const key = `${ctrl.original?.plotNumber ?? '__new__'}:${ctrl.headerRevision}`;
    if (key !== lastRevisionKey) {
      lastRevisionKey = key;
      rawStrata = {};
      closePopup();
    }
  });

  const disabled = $derived(ctrl.headerInputsDisabled);
  const heightDisabled = $derived(IS_WEB_READONLY || ctrl.children.heightEditingDisabled);
  const speciesDisabled = $derived(IS_WEB_READONLY || ctrl.children.speciesEditingDisabled);
  const collectedDisabled = $derived(IS_WEB_READONLY || ctrl.children.collectedEditingDisabled);
  const createDisabled = $derived(
    IS_WEB_READONLY ||
      ctrl.childParentDisabled ||
      ctrl.childUnsaved ||
      !ctrl.children.speciesReferenceReady ||
      ctrl.children.speciesReferenceBusy
  );
  const showHeights = $derived(ctrl.vegetationMode === 'height' && !ctrl.extendedShrubs);
  const abFormName = $derived(ctrl.extendedShrubs ? 'SubVegAXL' : 'SubVegAXL_BC');
  const classified = $derived(classifyVegRowsForClassicCard(ctrl.children.vegList));

  const speciesIndex = $derived(buildSpeciesLookupMap(ctrl.children.speciesLists, remoteResolvedSpecies));
  const speciesCatalogLoaded = $derived(ctrl.children.speciesReferenceReady || speciesIndex.size > 0);

  // Lazily resolve any species code present on the plot that isn't in the layer-filtered speciesLists
  $effect(() => {
    if (typeof PlotEntryService?.GetSpecies !== 'function') return;
    const rows = ctrl.children.vegList;
    const idx = speciesIndex;
    const missing: string[] = [];
    for (const r of rows) {
      const code = speciesKey(ctrl.children.speciesDrafts[String(r.id)]?.raw ?? r.species);
      if (!code || idx.has(code) || Object.hasOwn(remoteResolvedSpecies, code) || pendingSpeciesLookups.has(code)) {
        continue;
      }
      missing.push(code);
    }
    if (missing.length === 0) return;
    let cancelled = false;
    for (const code of missing.slice(0, 24)) {
      pendingSpeciesLookups.add(code);
      void PlotEntryService.GetSpecies(code)
        .then((res) => {
          pendingSpeciesLookups.delete(code);
          if (cancelled) return;
          remoteResolvedSpecies = { ...remoteResolvedSpecies, [code]: res ?? null };
        })
        .catch(() => {
          pendingSpeciesLookups.delete(code);
        });
    }
    return () => {
      cancelled = true;
    };
  });

  const activeQuery = $derived.by(() => {
    if (!activePopup) return '';
    if (!activePopup.filtering) return '';
    const row = ctrl.children.vegList.find((r) => r.id === activePopup!.rowId);
    const staged = ctrl.children.speciesDrafts[String(activePopup.rowId)];
    return staged ? staged.raw : (row?.species ?? '');
  });

  const popupOptions = $derived.by(() => {
    if (!activePopup) return [] as SpeciesLookupEntry[];
    const formList = ctrl.children.speciesLists[activePopup.form];
    return filterSpeciesEntries(formList, remoteSearchResults, activeQuery, 45);
  });

  function computePopupPosition(anchor: HTMLElement) {
    if (typeof window === 'undefined') return;
    const rect = anchor.getBoundingClientRect();
    const vw = window.innerWidth || 1280;
    const vh = window.innerHeight || 720;
    const width = Math.min(Math.max(rect.width + 180, 320), vw - 16);
    const left = Math.max(8, Math.min(rect.left, vw - width - 8));
    const spaceBelow = vh - rect.bottom - 10;
    const spaceAbove = rect.top - 10;
    const openUp = spaceBelow < 180 && spaceAbove > spaceBelow;
    const maxHeight = Math.max(130, Math.min(280, openUp ? spaceAbove : spaceBelow));
    if (openUp) {
      popupStyle = `position:fixed;left:${Math.round(left)}px;bottom:${Math.round(vh - rect.top + 2)}px;width:${Math.round(width)}px;max-height:${Math.round(maxHeight)}px;`;
    } else {
      popupStyle = `position:fixed;left:${Math.round(left)}px;top:${Math.round(rect.bottom + 2)}px;width:${Math.round(width)}px;max-height:${Math.round(maxHeight)}px;`;
    }
  }

  function scheduleRemoteSearch(q: string) {
    if (searchTimer) {
      clearTimeout(searchTimer);
      searchTimer = null;
    }
    const trimmed = q.trim();
    if (trimmed.length < 2 || typeof PlotEntryService?.SearchSpecies !== 'function') {
      remoteSearchResults = [];
      return;
    }
    const seq = ++searchSeq;
    searchTimer = setTimeout(() => {
      searchTimer = null;
      void PlotEntryService.SearchSpecies(trimmed, 25)
        .then((res) => {
          if (seq !== searchSeq) return;
          remoteSearchResults = res ?? [];
        })
        .catch(() => {
          // Keep local speciesLists results
        });
    }, 140);
  }

  function openPopup(form: string, rowId: number, anchorEl: HTMLInputElement, filtering: boolean) {
    if (speciesDisabled) return;
    activePopup = { form, rowId, anchorEl, filtering };
    popupActiveIndex = -1;
    computePopupPosition(anchorEl);
    if (filtering) scheduleRemoteSearch(anchorEl.value);
    else remoteSearchResults = [];
  }

  function closePopup() {
    activePopup = null;
    popupActiveIndex = -1;
    remoteSearchResults = [];
    if (searchTimer) {
      clearTimeout(searchTimer);
      searchTimer = null;
    }
  }

  function pickSpeciesOption(entry: SpeciesLookupEntry) {
    if (!activePopup) return;
    const { form, rowId, anchorEl } = activePopup;
    const key = speciesKey(entry.code);
    if (key && !speciesIndex.has(key) && (entry.scientificName || entry.englishName)) {
      remoteResolvedSpecies = {
        ...remoteResolvedSpecies,
        [key]: {
          code: entry.code,
          scientificName: entry.scientificName,
          englishName: entry.englishName,
          lifeform: entry.lifeform,
        },
      };
    }
    ctrl.children.stageSpeciesCell(form, rowId, entry.code);
    closePopup();
    anchorEl.focus();
  }

  function scrollPopupActiveIntoView() {
    void tick().then(() => {
      if (!popupListEl || popupActiveIndex < 0) return;
      const el = popupListEl.querySelector<HTMLElement>(`[data-species-opt-idx="${popupActiveIndex}"]`);
      el?.scrollIntoView({ block: 'nearest' });
    });
  }

  function handleSpeciesKeydown(event: KeyboardEvent, form: string, rowId: number) {
    if (speciesDisabled) return;
    const input = event.currentTarget as HTMLInputElement;
    const isThisOpen = activePopup?.rowId === rowId && activePopup?.form === form;
    if (event.key === 'ArrowDown') {
      event.preventDefault();
      if (!isThisOpen) {
        openPopup(form, rowId, input, false);
        popupActiveIndex = popupOptions.length > 0 ? 0 : -1;
      } else if (popupOptions.length > 0) {
        popupActiveIndex = popupActiveIndex < popupOptions.length - 1 ? popupActiveIndex + 1 : 0;
      }
      scrollPopupActiveIntoView();
      return;
    }
    if (event.key === 'ArrowUp') {
      event.preventDefault();
      if (!isThisOpen) {
        openPopup(form, rowId, input, false);
        popupActiveIndex = popupOptions.length > 0 ? popupOptions.length - 1 : -1;
      } else if (popupOptions.length > 0) {
        popupActiveIndex = popupActiveIndex > 0 ? popupActiveIndex - 1 : popupOptions.length - 1;
      }
      scrollPopupActiveIntoView();
      return;
    }
    if (event.key === 'Enter' && isThisOpen && popupActiveIndex >= 0 && popupActiveIndex < popupOptions.length) {
      event.preventDefault();
      event.stopPropagation();
      pickSpeciesOption(popupOptions[popupActiveIndex]);
      return;
    }
    if (event.key === 'Escape' && isThisOpen) {
      event.preventDefault();
      event.stopPropagation();
      closePopup();
      return;
    }
    if (event.key === 'Tab' && isThisOpen) {
      closePopup();
    }
  }

  $effect(() => {
    if (!activePopup || typeof window === 'undefined') return;
    const current = activePopup;
    const onViewport = (evt: Event) => {
      if (evt.type === 'scroll' && popupListEl && evt.target instanceof Node && popupListEl.contains(evt.target)) {
        return;
      }
      computePopupPosition(current.anchorEl);
    };
    const onDocMousedown = (evt: MouseEvent) => {
      const target = evt.target as Node | null;
      if (!target) return;
      if (current.anchorEl.contains(target) || popupListEl?.contains(target)) return;
      if ((target as Element).closest?.('[data-species-combo-toggle]')) return;
      closePopup();
    };
    window.addEventListener('resize', onViewport);
    window.addEventListener('scroll', onViewport, true);
    document.addEventListener('mousedown', onDocMousedown);
    return () => {
      window.removeEventListener('resize', onViewport);
      window.removeEventListener('scroll', onViewport, true);
      document.removeEventListener('mousedown', onDocMousedown);
    };
  });

  function fieldDisabled(key: keyof FS882Header): boolean {
    if (disabled) return true;
    if (Object.keys(ctrl.capabilities).length > 0 && ctrl.capabilities[key] !== true) return true;
    return false;
  }

  function isHeaderDraft(key: keyof FS882Header): boolean {
    if (!ctrl.original) return ctrl.draft[key] != null && ctrl.draft[key] !== '' && ctrl.draft[key] !== false;
    return ctrl.draft[key] !== ctrl.original[key];
  }

  function strataDisplay(key: StrataNumberKey): string {
    if (rawStrata[key] !== undefined) return rawStrata[key] ?? '';
    const v = ctrl.draft[key];
    return v == null ? '' : String(v);
  }

  function setStrataNumber(key: StrataNumberKey, raw: string, label: string) {
    rawStrata = { ...rawStrata, [key]: raw };
    const trimmed = raw.trim();
    if (trimmed === '') {
      ctrl.draft[key] = null;
      ctrl.validateHeader(key, null);
      ctrl.markDirty();
      return;
    }
    const parsed = Number(trimmed);
    if (!Number.isFinite(parsed) || parsed < 0 || Math.fround(parsed) >= 100) {
      ctrl.validateHeader(key, `${label} must be a percent cover from 0 to under 100% (e.g. 99.9%).`);
      ctrl.markDirty();
      return;
    }
    ctrl.draft[key] = parsed === 0 ? 0 : parsed;
    ctrl.validateHeader(key, null);
    ctrl.markDirty();
  }

  function vegNumVal(row: VegRecord, field: HeightField): string {
    const staged = ctrl.children.heightDrafts[String(row.id)]?.[field];
    if (staged !== undefined) return staged.raw;
    const val = row[field];
    return val == null ? '' : String(val);
  }

  function vegNumErr(row: VegRecord, field: HeightField): string | null {
    return ctrl.children.heightDrafts[String(row.id)]?.[field]?.error ?? null;
  }

  function vegSpeciesVal(row: VegRecord): string {
    const staged = ctrl.children.speciesDrafts[String(row.id)];
    if (staged !== undefined) return staged.raw;
    return row.species ?? '';
  }

  function vegSpeciesErr(row: VegRecord): string | null {
    return ctrl.children.speciesDrafts[String(row.id)]?.error ?? null;
  }

  function vegCollectedVal(row: VegRecord): string {
    const staged = ctrl.children.collectedDrafts[String(row.id)];
    const val = staged !== undefined ? staged.value : row.collected;
    return val ?? '—';
  }

  function isVegRowDraft(row: VegRecord): boolean {
    const key = String(row.id);
    return Boolean(
      ctrl.children.heightDrafts[key] || ctrl.children.speciesDrafts[key] || ctrl.children.collectedDrafts[key]
    );
  }

  function formatCalcCover(val: number | null): string {
    return val === null ? '—' : `${Math.round(val * 100) / 100}%`;
  }
</script>

{#snippet speciesCell(form: string, row: VegRecord, ariaPrefix: string)}
  {@const codeVal = vegSpeciesVal(row)}
  {@const speciesErr = vegSpeciesErr(row)}
  {@const resolved = resolveSpeciesDisplay(speciesIndex, codeVal)}
  {@const isThisOpen = activePopup?.form === form && activePopup?.rowId === row.id}
  <div class="classic-species-cell" class:is-error={Boolean(speciesErr)} data-species-cell={row.id}>
    <div class="classic-species-main">
      <div class="classic-species-input-wrap">
        <input
          type="text"
          role="combobox"
          autocomplete="off"
          spellcheck="false"
          aria-autocomplete="list"
          aria-expanded={isThisOpen}
          aria-controls={isThisOpen ? 'classic-veg-species-listbox' : undefined}
          aria-activedescendant={isThisOpen && popupActiveIndex >= 0
            ? `classic-veg-species-opt-${popupActiveIndex}`
            : undefined}
          class="classic-input classic-mono font-semibold uppercase classic-species-code-input"
          aria-label={`${ariaPrefix} species ${row.id}`}
          value={codeVal}
          disabled={speciesDisabled}
          aria-invalid={speciesErr ? 'true' : undefined}
          title={speciesErr ?? (resolved.botanicalName || 'Type species code or scientific name (max 8 chars)')}
          oninput={(e) => {
            const inputEl = e.currentTarget;
            ctrl.children.stageSpeciesCell(form, row.id, inputEl.value);
            openPopup(form, row.id, inputEl, true);
          }}
          onkeydown={(e) => handleSpeciesKeydown(e, form, row.id)}
        />
        {#if !speciesDisabled}
          <button
            type="button"
            tabindex="-1"
            data-species-combo-toggle
            class="classic-species-toggle"
            aria-label={`Browse USysAllSpecs for ${ariaPrefix} row ${row.id}`}
            onmousedown={(e) => {
              e.preventDefault();
              const inputEl = e.currentTarget.previousElementSibling as HTMLInputElement | null;
              if (!inputEl) return;
              if (isThisOpen) {
                closePopup();
              } else {
                openPopup(form, row.id, inputEl, false);
                inputEl.focus();
              }
            }}
          >
            <ChevronDown size={11} aria-hidden="true" />
          </button>
        {/if}
      </div>
      {#if codeVal.trim()}
        {#if resolved.recognized && resolved.botanicalName}
          <span
            class="classic-species-name"
            data-species-botanical-name={row.id}
            title={resolved.englishName
              ? `${resolved.botanicalName} (${resolved.englishName})`
              : resolved.botanicalName}
          >
            {resolved.botanicalName}
          </span>
        {:else if speciesCatalogLoaded}
          <span
            class="classic-species-unrecognized"
            data-species-unrecognized={row.id}
            title="Species code not found in USysAllSpecs — non-standard codes are still permitted"
          >
            Unrecognized code
          </span>
        {/if}
      {/if}
    </div>
    {#if speciesErr}
      <p class="classic-field-error" role="alert" data-species-error={row.id}>
        {speciesErr}
      </p>
    {/if}
  </div>
{/snippet}

<article class="classic-card" data-classic-card="veg" aria-label="FS882 Card 3 — Vegetation">
  <header class="classic-card-masthead">
    <div>
      <div class="classic-card-kicker">B.C. Ministry of Forests · LMH25 Field Card</div>
      <div class="classic-card-title">CARD 3 — VEGETATION (FS882)</div>
    </div>
    <div class="classic-card-badges">
      <label
        class="inline-flex items-center gap-1.5 px-2 py-0.5 rounded border border-vpro-border bg-white text-[11px] font-semibold cursor-pointer"
        data-help-id="veg.covers"
      >
        <input
          type="checkbox"
          data-extended-shrubs
          checked={ctrl.extendedShrubs}
          disabled={ctrl.busy || ctrl.headerWorkflowBusy}
          onchange={(e) => ctrl.setExtendedShrubs(e.currentTarget.checked)}
        />
        Show extended shrub layers (5a–5c)
      </label>
      <button
        type="button"
        class="classic-mini-btn"
        data-classic-height-toggle
        disabled={ctrl.extendedShrubs || ctrl.busy || ctrl.headerWorkflowBusy}
        onclick={() => {
          ctrl.vegetationMode = ctrl.vegetationMode === 'height' ? 'cover' : 'height';
        }}
      >
        {showHeights ? 'Hide Heights' : 'Show Heights'}
      </button>
      {#if !IS_WEB_READONLY}
        <button
          type="button"
          class="classic-mini-btn"
          data-classic-species-check
          disabled={ctrl.childParentDisabled || ctrl.childUnsaved || Object.keys(ctrl.headerValidation).length > 0}
          onclick={() => ctrl.openSpeciesCodeCheck()}
        >
          <CheckSquare size={11} aria-hidden="true" /> Check Species Codes
        </button>
      {/if}
      <span class="classic-card-stamp">PLOT: {ctrl.draft.plotNumber || '(New)'}</span>
    </div>
  </header>

  {#if ctrl.extendedShrubs}
    <p
      class="mb-2 px-2 py-1 text-[11px] rounded bg-amber-50 border border-amber-200 text-amber-900"
      data-extended-shrub-notice
    >
      {extendedShrubsNotice}
    </p>
  {/if}

  <!-- Section 1: Vegetation Survey & Strata Covers -->
  <section class="classic-block">
    <div class="classic-block-header">
      <span>1. Vegetation Survey &amp; Strata Covers (%)</span>
      <span class="classic-mono">
        Calc (99% cap): A {formatCalcCover(ctrl.children.totalTreeCover)} · B {formatCalcCover(
          ctrl.children.totalShrubCover
        )} · C {formatCalcCover(ctrl.children.totalHerbCover)} · D {formatCalcCover(ctrl.children.totalMossCover)}
      </span>
    </div>
    <div class="classic-grid">
      <div
        class="classic-cell"
        class:is-draft={isHeaderDraft('vegSurveyor')}
        class:is-error={Boolean(ctrl.headerValidation.vegSurveyor)}
        style="grid-column: span 3;"
      >
        <label class="classic-label" for="classic-vegSurveyor">Veg Surveyor</label>
        <input
          id="classic-vegSurveyor"
          data-column="VegSurveyor"
          type="text"
          class="classic-input"
          value={ctrl.draft.vegSurveyor ?? ''}
          disabled={fieldDisabled('vegSurveyor')}
          aria-invalid={ctrl.headerValidation.vegSurveyor ? 'true' : undefined}
          oninput={(e) => {
            const val = e.currentTarget.value === '' ? null : e.currentTarget.value;
            ctrl.draft.vegSurveyor = val;
            ctrl.validateHeader(
              'vegSurveyor',
              validateHeaderTextConstraint(
                val,
                ctrl.original?.vegSurveyor ?? null,
                FS882_ACCESS_TEXT_LIMITS.vegSurveyor,
                'Veg Surveyor'
              )
            );
            ctrl.markDirty();
          }}
        />
        {#if ctrl.headerValidation.vegSurveyor}<p class="classic-field-error" role="alert">
            {ctrl.headerValidation.vegSurveyor}
          </p>{/if}
      </div>
      <div class="classic-cell" class:is-draft={isHeaderDraft('speciesListComplete')} style="grid-column: span 3;">
        <span class="classic-label">Completeness</span>
        <label class="classic-check-label mt-0.5">
          <input
            type="checkbox"
            data-column="SpeciesListComplete"
            checked={Boolean(ctrl.draft.speciesListComplete)}
            disabled={fieldDisabled('speciesListComplete')}
            onchange={(e) => {
              ctrl.draft.speciesListComplete = e.currentTarget.checked;
              ctrl.markDirty();
            }}
          />
          Species list complete
        </label>
      </div>
      {#each [['strataCoverTree', 'StrataCoverTree', 'Strata A (Tree %)'], ['strataCoverShrub', 'StrataCoverShrub', 'Strata B (Shrub %)'], ['strataCoverHerb', 'StrataCoverHerb', 'Strata C (Herb %)'], ['strataCoverMoss', 'StrataCoverMoss', 'Strata D (Moss %)']] as const as [key, col, label] (key)}
        <div
          class="classic-cell"
          class:is-draft={isHeaderDraft(key)}
          class:is-error={Boolean(ctrl.headerValidation[key])}
          style="grid-column: span 3;"
        >
          <label class="classic-label" for={`classic-${key}`}>{label}</label>
          <input
            id={`classic-${key}`}
            data-column={col}
            type="text"
            inputmode="decimal"
            class="classic-input classic-mono classic-num"
            value={strataDisplay(key)}
            disabled={fieldDisabled(key)}
            aria-invalid={ctrl.headerValidation[key] ? 'true' : undefined}
            oninput={(e) => setStrataNumber(key, e.currentTarget.value, label)}
          />
          {#if ctrl.headerValidation[key]}<p class="classic-field-error" role="alert">
              {ctrl.headerValidation[key]}
            </p>{/if}
        </div>
      {/each}
    </div>
  </section>

  {#if ctrl.children.vegetationReadUnavailable}
    <p
      role="alert"
      class="p-2 mb-2 bg-amber-50 border border-amber-200 text-amber-900 text-xs"
      data-classic-veg-unavailable
    >
      Ordinary ID-keyed vegetation is unavailable: {ctrl.children.vegetationReadUnavailable}
    </p>
  {:else}
    <!-- Section 2: Trees & Shrubs (Layers A & B) -->
    <section class="classic-block" data-classic-veg-ab>
      <div class="classic-block-header">
        <span>2. Tree &amp; Shrub Species — Layers A &amp; B ({classified.treeShrub.length})</span>
        {#if !IS_WEB_READONLY}
          <div class="flex items-center gap-1">
            <button
              type="button"
              class="classic-mini-btn classic-mini-btn-primary"
              data-classic-add-veg-ab
              disabled={createDisabled}
              onclick={() => ctrl.children.startVegetationCreation(abFormName)}
            >
              <Plus size={11} aria-hidden="true" /> Add Tree/Shrub Row
            </button>
            <button
              type="button"
              class="classic-mini-btn"
              data-classic-quick-species
              disabled={ctrl.childParentDisabled || ctrl.childUnsaved}
              onclick={() => {
                ctrl.children.showSpeciesModal = true;
              }}
            >
              Quick Lookup
            </button>
          </div>
        {/if}
      </div>
      <div class="classic-table-wrap">
        <table class="classic-table">
          <thead>
            <tr>
              <th style="min-width: 210px;">Species (USysAllSpecs)</th>
              <th>Coll</th>
              <th>A1</th>
              {#if showHeights}<th>H1</th>{/if}
              <th>A2</th>
              {#if showHeights}<th>H2</th>{/if}
              <th>A3</th>
              {#if showHeights}<th>H3</th>{/if}
              <th>TotA</th>
              <th>B1</th>
              {#if showHeights}<th>H4</th>{/if}
              <th>B2</th>
              {#if showHeights}<th>H5</th>{/if}
              {#if ctrl.extendedShrubs}
                <th>5a</th>
                <th>5b</th>
                <th>5c</th>
              {/if}
              <th>TotB</th>
              {#if !IS_WEB_READONLY}<th style="width: 32px;">Del</th>{/if}
            </tr>
          </thead>
          <tbody>
            {#each classified.treeShrub as row (row.id)}
              <tr class:is-draft={isVegRowDraft(row)} data-classic-veg-row={row.id}>
                <td style="min-width: 210px;">
                  {@render speciesCell(abFormName, row, 'Tree/Shrub')}
                </td>
                <td style="width: 36px; text-align: center;">
                  <button
                    type="button"
                    class="classic-mini-btn classic-mono"
                    aria-label={`Toggle collected for row ${row.id}`}
                    disabled={collectedDisabled}
                    onclick={() => ctrl.children.stageCollectedCell(row.id, abFormName)}
                  >
                    {vegCollectedVal(row)}
                  </button>
                </td>
                {#each [['cover1', 'Cover1'], ...(showHeights ? ([['height1', 'Height1']] as const) : []), ['cover2', 'Cover2'], ...(showHeights ? ([['height2', 'Height2']] as const) : []), ['cover3', 'Cover3'], ...(showHeights ? ([['height3', 'Height3']] as const) : []), ['totalA', 'TotalA'], ['cover4', 'Cover4'], ...(showHeights ? ([['height4', 'Height4']] as const) : []), ['cover5', 'Cover5'], ...(showHeights ? ([['height5', 'Height5']] as const) : []), ...(ctrl.extendedShrubs ? ([['cover5a', 'Cover5a'], ['cover5b', 'Cover5b'], ['cover5c', 'Cover5c']] as const) : []), ['totalB', 'TotalB']] as const as [field, col] (field)}
                  <td style="width: 48px;">
                    <input
                      type="text"
                      inputmode="decimal"
                      class="classic-input classic-mono classic-num"
                      aria-label={`${col} row ${row.id}`}
                      value={vegNumVal(row, field)}
                      disabled={heightDisabled}
                      aria-invalid={vegNumErr(row, field) ? 'true' : undefined}
                      title={vegNumErr(row, field) ?? col}
                      oninput={(e) => ctrl.children.stageHeightCell(row.id, col, e.currentTarget.value, abFormName)}
                    />
                  </td>
                {/each}
                {#if !IS_WEB_READONLY}
                  <td>
                    <button
                      type="button"
                      class="classic-mini-btn classic-mini-btn-danger"
                      title="Review and delete vegetation row"
                      aria-label={`Delete vegetation row ${row.id}`}
                      disabled={ctrl.childParentDisabled || ctrl.childUnsaved}
                      onclick={() => void ctrl.children.reviewVegetationDeletion(abFormName, row.id)}
                    >
                      <Trash2 size={11} aria-hidden="true" />
                    </button>
                  </td>
                {/if}
              </tr>
            {:else}
              <tr>
                <td colspan={20} class="text-center italic py-2 text-vpro-ink-muted">
                  No tree or shrub species recorded.
                </td>
              </tr>
            {/each}
          </tbody>
        </table>
      </div>
    </section>

    <!-- Section 3 & 4: Herb (C) and Moss/Lichen (D) side-by-side when wide -->
    <div class="grid grid-cols-1 lg:grid-cols-2 gap-2 mb-2">
      <!-- Herb Layer C -->
      <section class="classic-block mb-0" data-classic-veg-c>
        <div class="classic-block-header">
          <span>3. Herb Layer — C ({classified.herb.length})</span>
          {#if !IS_WEB_READONLY}
            <button
              type="button"
              class="classic-mini-btn classic-mini-btn-primary"
              data-classic-add-veg-c
              disabled={createDisabled}
              onclick={() => ctrl.children.startVegetationCreation('SubVegCXL')}
            >
              <Plus size={11} aria-hidden="true" /> Add Herb
            </button>
          {/if}
        </div>
        <div class="classic-table-wrap">
          <table class="classic-table">
            <thead>
              <tr>
                <th style="min-width: 195px;">Species (USysAllSpecs)</th>
                <th>Coll</th>
                <th>Cover C</th>
                <th>Height C</th>
                {#if !IS_WEB_READONLY}<th style="width: 32px;">Del</th>{/if}
              </tr>
            </thead>
            <tbody>
              {#each classified.herb as row (row.id)}
                <tr class:is-draft={isVegRowDraft(row)} data-classic-veg-c-row={row.id}>
                  <td style="min-width: 195px;">
                    {@render speciesCell('SubVegCXL', row, 'Herb')}
                  </td>
                  <td style="width: 36px; text-align: center;">
                    <button
                      type="button"
                      class="classic-mini-btn classic-mono"
                      aria-label={`Toggle collected for herb row ${row.id}`}
                      disabled={collectedDisabled}
                      onclick={() => ctrl.children.stageCollectedCell(row.id, 'SubVegCXL')}
                    >
                      {vegCollectedVal(row)}
                    </button>
                  </td>
                  <td style="width: 56px;">
                    <input
                      type="text"
                      inputmode="decimal"
                      class="classic-input classic-mono classic-num"
                      aria-label={`Cover6 row ${row.id}`}
                      value={vegNumVal(row, 'cover6')}
                      disabled={heightDisabled}
                      aria-invalid={vegNumErr(row, 'cover6') ? 'true' : undefined}
                      title={vegNumErr(row, 'cover6') ?? 'Cover6'}
                      oninput={(e) =>
                        ctrl.children.stageHeightCell(row.id, 'Cover6', e.currentTarget.value, 'SubVegCXL')}
                    />
                  </td>
                  <td style="width: 56px;">
                    <input
                      type="text"
                      inputmode="decimal"
                      class="classic-input classic-mono classic-num"
                      aria-label={`Height6 row ${row.id}`}
                      value={vegNumVal(row, 'height6')}
                      disabled={heightDisabled}
                      aria-invalid={vegNumErr(row, 'height6') ? 'true' : undefined}
                      title={vegNumErr(row, 'height6') ?? 'Height6'}
                      oninput={(e) =>
                        ctrl.children.stageHeightCell(row.id, 'Height6', e.currentTarget.value, 'SubVegCXL')}
                    />
                  </td>
                  {#if !IS_WEB_READONLY}
                    <td>
                      <button
                        type="button"
                        class="classic-mini-btn classic-mini-btn-danger"
                        title="Review and delete herb row"
                        aria-label={`Delete herb row ${row.id}`}
                        disabled={ctrl.childParentDisabled || ctrl.childUnsaved}
                        onclick={() => void ctrl.children.reviewVegetationDeletion('SubVegCXL', row.id)}
                      >
                        <Trash2 size={11} aria-hidden="true" />
                      </button>
                    </td>
                  {/if}
                </tr>
              {:else}
                <tr>
                  <td colspan={IS_WEB_READONLY ? 4 : 5} class="text-center italic py-2 text-vpro-ink-muted">
                    No herb species recorded.
                  </td>
                </tr>
              {/each}
            </tbody>
          </table>
        </div>
      </section>

      <!-- Moss / Lichen Layer D -->
      <section class="classic-block mb-0" data-classic-veg-d>
        <div class="classic-block-header">
          <span>4. Moss, Lichen &amp; Seedlings — D ({classified.moss.length})</span>
          {#if !IS_WEB_READONLY}
            <button
              type="button"
              class="classic-mini-btn classic-mini-btn-primary"
              data-classic-add-veg-d
              disabled={createDisabled}
              onclick={() => ctrl.children.startVegetationCreation('SubVegDXL')}
            >
              <Plus size={11} aria-hidden="true" /> Add Moss/Lichen
            </button>
          {/if}
        </div>
        <div class="classic-table-wrap">
          <table class="classic-table">
            <thead>
              <tr>
                <th style="min-width: 195px;">Species (USysAllSpecs)</th>
                <th>Coll</th>
                <th>D (7)</th>
                <th>D (8)</th>
                <th>D (9)</th>
                {#if !IS_WEB_READONLY}<th style="width: 32px;">Del</th>{/if}
              </tr>
            </thead>
            <tbody>
              {#each classified.moss as row (row.id)}
                <tr class:is-draft={isVegRowDraft(row)} data-classic-veg-d-row={row.id}>
                  <td style="min-width: 195px;">
                    {@render speciesCell('SubVegDXL', row, 'Moss')}
                  </td>
                  <td style="width: 36px; text-align: center;">
                    <button
                      type="button"
                      class="classic-mini-btn classic-mono"
                      aria-label={`Toggle collected for moss row ${row.id}`}
                      disabled={collectedDisabled}
                      onclick={() => ctrl.children.stageCollectedCell(row.id, 'SubVegDXL')}
                    >
                      {vegCollectedVal(row)}
                    </button>
                  </td>
                  {#each [['cover7', 'Cover7'], ['cover8', 'Cover8'], ['cover9', 'Cover9']] as const as [field, col] (field)}
                    <td style="width: 50px;">
                      <input
                        type="text"
                        inputmode="decimal"
                        class="classic-input classic-mono classic-num"
                        aria-label={`${col} row ${row.id}`}
                        value={vegNumVal(row, field)}
                        disabled={heightDisabled}
                        aria-invalid={vegNumErr(row, field) ? 'true' : undefined}
                        title={vegNumErr(row, field) ?? col}
                        oninput={(e) => ctrl.children.stageHeightCell(row.id, col, e.currentTarget.value, 'SubVegDXL')}
                      />
                    </td>
                  {/each}
                  {#if !IS_WEB_READONLY}
                    <td>
                      <button
                        type="button"
                        class="classic-mini-btn classic-mini-btn-danger"
                        title="Review and delete moss row"
                        aria-label={`Delete moss row ${row.id}`}
                        disabled={ctrl.childParentDisabled || ctrl.childUnsaved}
                        onclick={() => void ctrl.children.reviewVegetationDeletion('SubVegDXL', row.id)}
                      >
                        <Trash2 size={11} aria-hidden="true" />
                      </button>
                    </td>
                  {/if}
                </tr>
              {:else}
                <tr>
                  <td colspan={IS_WEB_READONLY ? 5 : 6} class="text-center italic py-2 text-vpro-ink-muted">
                    No moss or lichen species recorded.
                  </td>
                </tr>
              {/each}
            </tbody>
          </table>
        </div>
      </section>
    </div>
  {/if}

  <!-- Section 5: Vegetation Notes -->
  <section class="classic-block">
    <div class="classic-block-header">
      <span>5. Vegetation Notes</span>
    </div>
    <div class="classic-grid">
      <div class="classic-cell" class:is-draft={isHeaderDraft('vegNotes')} style="grid-column: span 12;" data-full-row>
        <label class="classic-label" for="classic-vegNotes">Vegetation &amp; Floristic Notes</label>
        <textarea
          id="classic-vegNotes"
          data-column="VegNotes"
          rows={2}
          class="classic-textarea"
          value={ctrl.draft.vegNotes ?? ''}
          disabled={fieldDisabled('vegNotes')}
          oninput={(e) => {
            ctrl.draft.vegNotes = e.currentTarget.value === '' ? null : e.currentTarget.value;
            ctrl.markDirty();
          }}></textarea>
      </div>
    </div>
  </section>

  <!-- Single hoisted USysAllSpecs popup shared across ALL Card 3 species cells -->
  {#if activePopup}
    <ul
      bind:this={popupListEl}
      id="classic-veg-species-listbox"
      role="listbox"
      class="species-popup-menu"
      style={popupStyle}
      data-veg-species-popup
    >
      {#if popupOptions.length === 0}
        <li class="species-popup-empty" role="presentation">
          No matching species in USysAllSpecs — keep typing to enter a custom or non-standard code.
        </li>
      {:else}
        {#each popupOptions as opt, idx (`${opt.code}:${idx}`)}
          <li
            id={`classic-veg-species-opt-${idx}`}
            role="option"
            aria-selected={idx === popupActiveIndex}
            class="species-popup-item"
            class:is-active={idx === popupActiveIndex}
            data-species-opt-idx={idx}
            onmouseenter={() => {
              popupActiveIndex = idx;
            }}
            onmousedown={(e) => {
              e.preventDefault();
              pickSpeciesOption(opt);
            }}
          >
            <span class="species-popup-code">{opt.code}</span>
            <span class="species-popup-sci">{opt.scientificName || opt.englishName || '—'}</span>
            {#if opt.englishName && opt.scientificName}
              <span class="species-popup-eng">({opt.englishName})</span>
            {/if}
          </li>
        {/each}
      {/if}
    </ul>
  {/if}
</article>

<style>
  .classic-species-cell {
    display: flex;
    flex-direction: column;
    align-items: stretch;
    gap: 0.1rem;
    min-width: 0;
  }

  .classic-species-main {
    display: flex;
    align-items: center;
    gap: 0.4rem;
    min-width: 0;
  }

  .classic-species-input-wrap {
    position: relative;
    display: inline-flex;
    align-items: stretch;
    width: 5.75rem;
    flex-shrink: 0;
  }

  .classic-species-code-input {
    padding-right: 1.1rem !important;
  }

  .classic-species-toggle {
    position: absolute;
    top: 1px;
    right: 1px;
    bottom: 1px;
    width: 0.95rem;
    display: inline-flex;
    align-items: center;
    justify-content: center;
    border: 0;
    border-left: 1px solid var(--vpro-border);
    background: transparent;
    color: var(--vpro-ink-secondary);
    cursor: pointer;
    padding: 0;
  }

  .classic-species-toggle:hover {
    background: var(--vpro-navy-tint);
    color: var(--vpro-navy);
  }

  .classic-species-name {
    font-style: italic;
    font-size: 0.69rem;
    color: var(--vpro-ink-secondary);
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    min-width: 0;
    flex: 1 1 auto;
  }

  .classic-species-unrecognized {
    font-style: italic;
    font-size: 0.65rem;
    color: var(--vpro-warning-ink, #7c4a03);
    white-space: nowrap;
    flex-shrink: 0;
  }

  .species-popup-menu {
    z-index: 95;
    margin: 0;
    padding: 0.2rem 0;
    list-style: none;
    overflow-y: auto;
    background: var(--vpro-surface, #ffffff);
    border: 1px solid var(--vpro-navy);
    border-radius: 4px;
    box-shadow: var(--vpro-shadow-lg, 0 8px 20px rgba(0, 0, 0, 0.16));
    font-size: 0.74rem;
    line-height: 1.3;
  }

  .species-popup-item {
    display: flex;
    align-items: baseline;
    gap: 0.4rem;
    padding: 0.26rem 0.5rem;
    cursor: pointer;
    color: var(--vpro-ink);
  }

  .species-popup-item.is-active,
  .species-popup-item:hover {
    background: var(--vpro-navy-tint);
    color: var(--vpro-navy);
  }

  .species-popup-code {
    font-family: var(--vpro-font-mono, monospace);
    font-weight: 700;
    color: var(--vpro-navy);
    min-width: 4.5rem;
    flex-shrink: 0;
  }

  .species-popup-sci {
    font-style: italic;
    color: var(--vpro-ink);
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }

  .species-popup-eng {
    font-size: 0.68rem;
    color: var(--vpro-ink-muted);
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }

  .species-popup-empty {
    padding: 0.4rem 0.55rem;
    color: var(--vpro-ink-muted);
    font-style: italic;
    font-size: 0.72rem;
  }
</style>
