<script lang="ts">
  import { Camera, Copy, FileSpreadsheet } from '@lucide/svelte';
  import type { FS882Header } from '../../bindings/github.com/boostao/vpro/app';
  import type { PictureMetadataSession } from '../pictures/pictureMetadataSession';
  import { webMeta } from '../shared/state';
  import { IS_WEB_READONLY } from '../web/runtimeMode';
  import FS882CardSiteLocationSection from './FS882CardSiteLocationSection.svelte';
  import FS882CardSiteNotesSection from './FS882CardSiteNotesSection.svelte';
  import FS882CardSiteTopographySection from './FS882CardSiteTopographySection.svelte';
  import { computeSubstrateTotal } from './classicFS882Helpers';
  import type { FS882Controller } from './fs882FormController.svelte';

  type NullableTextKey = {
    [K in keyof FS882Header]: FS882Header[K] extends string | null ? K : never;
  }[keyof FS882Header];
  type NumberKey = {
    [K in keyof FS882Header]: FS882Header[K] extends number | null ? K : never;
  }[keyof FS882Header];

  let {
    ctrl,
    onOpenPictureManager,
    pictureDisabled = false,
    pictureMetadataDisabled = false,
    pictureMetadataSession,
  }: {
    ctrl: FS882Controller;
    onOpenPictureManager?: (plotNumber: string) => void;
    pictureDisabled?: boolean;
    pictureMetadataDisabled?: boolean;
    pictureMetadataSession?: PictureMetadataSession;
  } = $props();

  let picturesExpanded = $state(false);
  let rawNumbers = $state<Partial<Record<NumberKey, string>>>({});
  let lastRevisionKey = '';

  $effect(() => {
    const key = `${ctrl.original?.plotNumber ?? '__new__'}:${ctrl.headerRevision}`;
    if (key !== lastRevisionKey) {
      lastRevisionKey = key;
      rawNumbers = {};
    }
  });

  const existing = $derived(ctrl.original !== null);
  const disabled = $derived(ctrl.headerInputsDisabled);
  const substrateTotal = $derived(computeSubstrateTotal(ctrl.draft));
  const bgcMask = $derived.by(() => {
    const z = ctrl.draft.zone?.trim() ?? '';
    const sz = ctrl.draft.subZone?.trim() ?? '';
    const ss = ctrl.draft.siteSeries?.trim() ?? '';
    const prefix = [z, sz].filter(Boolean).join(' ');
    if (prefix && ss) return `${prefix} / ${ss}`;
    if (prefix) return prefix;
    return ctrl.draft.becSiteUnit?.trim() || ctrl.draft.userSiteUnit?.trim() || 'Unclassified';
  });

  function fieldDisabled(key: keyof FS882Header): boolean {
    if (disabled) return true;
    if (Object.keys(ctrl.capabilities).length > 0 && ctrl.capabilities[key] !== true) return true;
    return false;
  }

  function isFieldDraft(key: keyof FS882Header): boolean {
    if (!ctrl.original) return ctrl.draft[key] != null && ctrl.draft[key] !== '' && ctrl.draft[key] !== false;
    return ctrl.draft[key] !== ctrl.original[key];
  }

  function setText(key: Exclude<NullableTextKey, 'plotNumber'>, raw: string, maxLen = 0, label = String(key)) {
    const value = raw === '' ? null : raw;
    ctrl.draft[key] = value;
    if (value !== null && value.includes('\u0000')) {
      ctrl.validateHeader(key, `${label} cannot contain NUL characters.`);
    } else if (value !== null && maxLen > 0 && value.length > maxLen) {
      ctrl.validateHeader(key, `${label} must be at most ${maxLen} characters.`);
    } else {
      ctrl.validateHeader(key, null);
    }
    ctrl.markDirty();
  }

  function numDisplay(key: NumberKey): string {
    if (rawNumbers[key] !== undefined) return rawNumbers[key] ?? '';
    const v = ctrl.draft[key];
    return v == null ? '' : String(v);
  }

  function setNumber(
    key: NumberKey,
    raw: string,
    label: string,
    opts: { integer?: boolean; min?: number; max?: number } = {}
  ) {
    rawNumbers = { ...rawNumbers, [key]: raw };
    const trimmed = raw.trim();
    if (trimmed === '') {
      ctrl.draft[key] = null;
      ctrl.validateHeader(key, null);
      ctrl.markDirty();
      return;
    }
    const parsed = Number(trimmed);
    if (!Number.isFinite(parsed) || (opts.integer && !Number.isInteger(parsed))) {
      ctrl.validateHeader(key, `${label} must be a valid ${opts.integer ? 'whole ' : ''}number.`);
      ctrl.markDirty();
      return;
    }
    if (opts.min !== undefined && parsed < opts.min) {
      ctrl.validateHeader(key, `${label} must be at least ${opts.min}.`);
      ctrl.markDirty();
      return;
    }
    if (opts.max !== undefined && parsed > opts.max) {
      ctrl.validateHeader(key, `${label} must be at most ${opts.max}.`);
      ctrl.markDirty();
      return;
    }
    ctrl.draft[key] = parsed === 0 ? 0 : parsed;
    ctrl.validateHeader(key, null);
    ctrl.markDirty();
  }

  function setPlotNumber(raw: string) {
    ctrl.draft.plotNumber = raw;
    if (!raw.trim()) {
      ctrl.validateHeader('plotNumber', 'Plot Number is required.');
    } else if (raw !== raw.trim()) {
      ctrl.validateHeader('plotNumber', 'Plot Number cannot start or end with spaces.');
    } else if (raw.length > 7) {
      ctrl.validateHeader('plotNumber', 'Plot Number must be 7 characters or fewer.');
    } else {
      ctrl.validateHeader('plotNumber', null);
    }
    ctrl.markDirty();
  }

  function copyBecToWorkingUnit() {
    if (fieldDisabled('userSiteUnit')) return;
    const bec = ctrl.draft.becSiteUnit?.trim();
    if (!bec) return;
    ctrl.draft.userSiteUnit = bec;
    ctrl.validateHeader('userSiteUnit', null);
    ctrl.markDirty();
  }
</script>

{#if ctrl.projectIdDatalist.length > 0}
  <datalist id="classic-projectId-options">
    {#each ctrl.projectIdDatalist as pid (pid)}
      <option value={pid}></option>
    {/each}
  </datalist>
{/if}

<article class="classic-card" data-classic-card="site" aria-label="FS882 Card 1 — Site and Environment">
  <header class="classic-card-masthead">
    <div>
      <div class="classic-card-kicker">B.C. Ministry of Forests · LMH25 Field Card</div>
      <div class="classic-card-title">CARD 1 — SITE &amp; ENVIRONMENT (FS882)</div>
    </div>
    <div class="classic-card-badges">
      <span class="classic-card-stamp" data-site-bgc-mask>{bgcMask}</span>
      {#if ctrl.dirty}
        <span class="classic-card-stamp classic-card-stamp-draft">UNSAVED</span>
      {/if}
      <span class="classic-card-stamp">PLOT: {ctrl.draft.plotNumber || '(New)'}</span>
    </div>
  </header>

  <!-- Section 1: Plot Identity & Survey -->
  <section class="classic-block">
    <div class="classic-block-header">
      <span>1. Plot Identity &amp; Survey</span>
      <div class="flex items-center gap-1">
        {#if !IS_WEB_READONLY && ctrl.canOpenProjectMetadata()}
          <button
            type="button"
            class="classic-mini-btn"
            data-classic-open-metadata
            onclick={() => ctrl.openProjectMetadata()}
          >
            <FileSpreadsheet size={11} aria-hidden="true" /> Project Metadata
          </button>
        {/if}
        {#if onOpenPictureManager && ctrl.draft.plotNumber.trim()}
          <button
            type="button"
            class="classic-mini-btn"
            data-classic-open-pictures
            onclick={() => onOpenPictureManager(ctrl.draft.plotNumber.trim())}
          >
            <Camera size={11} aria-hidden="true" /> Pictures
          </button>
        {/if}
      </div>
    </div>
    <div class="classic-grid">
      <div
        class="classic-cell"
        class:is-draft={isFieldDraft('plotNumber')}
        class:is-error={Boolean(ctrl.headerValidation.plotNumber)}
        style="grid-column: span 3;"
      >
        <label class="classic-label" for="classic-plotNumber">Plot No.</label>
        <input
          id="classic-plotNumber"
          data-column="PlotNumber"
          type="text"
          class="classic-input classic-mono font-bold"
          value={ctrl.draft.plotNumber}
          readonly={existing}
          disabled={fieldDisabled('plotNumber')}
          aria-invalid={ctrl.headerValidation.plotNumber ? 'true' : undefined}
          oninput={(e) => setPlotNumber(e.currentTarget.value)}
        />
        {#if ctrl.headerValidation.plotNumber}<p class="classic-field-error" role="alert">
            {ctrl.headerValidation.plotNumber}
          </p>{/if}
      </div>
      <div class="classic-cell" class:is-draft={isFieldDraft('projectId')} style="grid-column: span 3;">
        <label class="classic-label" for="classic-projectId">Project ID</label>
        <input
          id="classic-projectId"
          data-column="ProjectID"
          type="text"
          list={ctrl.projectIdDatalist.length > 0 ? 'classic-projectId-options' : undefined}
          class="classic-input classic-mono"
          value={ctrl.draft.projectId ?? ''}
          disabled={fieldDisabled('projectId')}
          oninput={(e) => setText('projectId', e.currentTarget.value, 50, 'Project ID')}
        />
      </div>
      <div class="classic-cell" class:is-draft={isFieldDraft('fieldNo')} style="grid-column: span 2;">
        <label class="classic-label" for="classic-fieldNo">Field No.</label>
        <input
          id="classic-fieldNo"
          data-column="FieldNumber"
          type="text"
          class="classic-input classic-mono"
          value={ctrl.draft.fieldNo ?? ''}
          disabled={fieldDisabled('fieldNo')}
          oninput={(e) => setText('fieldNo', e.currentTarget.value, 20, 'Field Number')}
        />
      </div>
      <div class="classic-cell" class:is-draft={isFieldDraft('date')} style="grid-column: span 2;">
        <label class="classic-label" for="classic-date">Date</label>
        <input
          id="classic-date"
          data-column="Date"
          type="text"
          placeholder="YYYY-MM-DD"
          class="classic-input classic-mono"
          value={ctrl.draft.date ?? ''}
          disabled={fieldDisabled('date')}
          oninput={(e) => setText('date', e.currentTarget.value, 25, 'Date')}
        />
      </div>
      <div class="classic-cell" class:is-draft={isFieldDraft('surveyor')} style="grid-column: span 2;">
        <label class="classic-label" for="classic-surveyor">Site Surveyor</label>
        <input
          id="classic-surveyor"
          data-column="SiteSurveyor"
          type="text"
          class="classic-input"
          value={ctrl.draft.surveyor ?? ''}
          disabled={fieldDisabled('surveyor')}
          oninput={(e) => setText('surveyor', e.currentTarget.value, 30, 'Site Surveyor')}
        />
      </div>
      <div class="classic-cell" class:is-draft={isFieldDraft('enteredBy')} style="grid-column: span 4;">
        <label class="classic-label" for="classic-enteredBy">Entered By</label>
        <input
          id="classic-enteredBy"
          data-column="EnteredBy"
          type="text"
          class="classic-input"
          value={ctrl.draft.enteredBy ?? ''}
          disabled={fieldDisabled('enteredBy')}
          oninput={(e) => setText('enteredBy', e.currentTarget.value, 30, 'Entered By')}
        />
      </div>
      <div class="classic-cell" class:is-draft={isFieldDraft('photo')} style="grid-column: span 4;">
        <label class="classic-label" for="classic-photo">Photo Roll / Frame</label>
        <input
          id="classic-photo"
          data-column="Photo"
          type="text"
          class="classic-input classic-mono"
          value={ctrl.draft.photo ?? ''}
          disabled={fieldDisabled('photo')}
          oninput={(e) => setText('photo', e.currentTarget.value, 50, 'Photo')}
        />
      </div>
      <div class="classic-cell" class:is-draft={isFieldDraft('updatedFromCards')} style="grid-column: span 4;">
        <span class="classic-label">Admin Check</span>
        <label class="classic-check-label mt-0.5">
          <input
            type="checkbox"
            data-column="UpdatedFromCards"
            checked={Boolean(ctrl.draft.updatedFromCards)}
            disabled={fieldDisabled('updatedFromCards')}
            onchange={(e) => {
              ctrl.draft.updatedFromCards = e.currentTarget.checked;
              ctrl.markDirty();
            }}
          />
          Updated from field cards
        </label>
      </div>
    </div>
  </section>

  <FS882CardSiteLocationSection {ctrl} {fieldDisabled} {isFieldDraft} {setText} {numDisplay} {setNumber} />

  <!-- Section 3: BEC & Edatopic Classification -->
  <section class="classic-block">
    <div class="classic-block-header">
      <span>3. BGC &amp; Edatopic Classification</span>
      <span class="classic-mono">{bgcMask}</span>
    </div>
    <div class="classic-grid">
      <div class="classic-cell" class:is-draft={isFieldDraft('zone')} style="grid-column: span 2;">
        <label class="classic-label" for="classic-zone">BGC Zone</label>
        <input
          id="classic-zone"
          data-column="Zone"
          type="text"
          class="classic-input classic-mono"
          value={ctrl.draft.zone ?? ''}
          disabled={fieldDisabled('zone')}
          oninput={(e) => setText('zone', e.currentTarget.value, 10, 'BGC Zone')}
        />
      </div>
      <div class="classic-cell" class:is-draft={isFieldDraft('subZone')} style="grid-column: span 2;">
        <label class="classic-label" for="classic-subZone">Subzone / Var.</label>
        <input
          id="classic-subZone"
          data-column="SubZone"
          type="text"
          class="classic-input classic-mono"
          value={ctrl.draft.subZone ?? ''}
          disabled={fieldDisabled('subZone')}
          oninput={(e) => setText('subZone', e.currentTarget.value, 15, 'Subzone')}
        />
      </div>
      <div class="classic-cell" class:is-draft={isFieldDraft('siteSeries')} style="grid-column: span 2;">
        <label class="classic-label" for="classic-siteSeries">Site Series</label>
        <input
          id="classic-siteSeries"
          data-column="SiteSeries"
          type="text"
          class="classic-input classic-mono"
          value={ctrl.draft.siteSeries ?? ''}
          disabled={fieldDisabled('siteSeries')}
          oninput={(e) => setText('siteSeries', e.currentTarget.value, 15, 'Site Series')}
        />
      </div>
      <div class="classic-cell" class:is-draft={isFieldDraft('transition')} style="grid-column: span 2;">
        <label class="classic-label" for="classic-transition">Transitional</label>
        <input
          id="classic-transition"
          data-column="TransDistrib"
          type="text"
          class="classic-input classic-mono"
          value={ctrl.draft.transition ?? ''}
          disabled={fieldDisabled('transition')}
          oninput={(e) => setText('transition', e.currentTarget.value, 10, 'Transitional')}
        />
      </div>
      <div
        class="classic-cell"
        class:is-draft={isFieldDraft('moistureRegime')}
        style="grid-column: span 2;"
        data-help-id="site.moisture_regime"
      >
        <label class="classic-label" for="classic-moistureRegime">Moisture (rSMR)</label>
        {#if ctrl.children.lists.moistureRegime.length > 0}
          <select
            id="classic-moistureRegime"
            data-column="MoistureRegime"
            class="classic-select classic-mono"
            value={ctrl.draft.moistureRegime ?? ''}
            disabled={fieldDisabled('moistureRegime')}
            onchange={(e) => setText('moistureRegime', e.currentTarget.value, 5, 'Moisture Regime')}
          >
            <option value=""></option>
            {#each ctrl.children.lists.moistureRegime as opt (opt.item)}
              <option value={opt.item}>{opt.item}{opt.itemDescription ? ` — ${opt.itemDescription}` : ''}</option>
            {/each}
          </select>
        {:else}
          <input
            id="classic-moistureRegime"
            data-column="MoistureRegime"
            type="text"
            class="classic-input classic-mono"
            value={ctrl.draft.moistureRegime ?? ''}
            disabled={fieldDisabled('moistureRegime')}
            oninput={(e) => setText('moistureRegime', e.currentTarget.value, 5, 'Moisture Regime')}
          />
        {/if}
      </div>
      <div class="classic-cell" class:is-draft={isFieldDraft('nutrientRegime')} style="grid-column: span 2;">
        <label class="classic-label" for="classic-nutrientRegime">Nutrient (rSNR)</label>
        {#if ctrl.children.lists.nutrientRegime.length > 0}
          <select
            id="classic-nutrientRegime"
            data-column="NutrientRegime"
            class="classic-select classic-mono"
            value={ctrl.draft.nutrientRegime ?? ''}
            disabled={fieldDisabled('nutrientRegime')}
            onchange={(e) => setText('nutrientRegime', e.currentTarget.value, 5, 'Nutrient Regime')}
          >
            <option value=""></option>
            {#each ctrl.children.lists.nutrientRegime as opt (opt.item)}
              <option value={opt.item}>{opt.item}{opt.itemDescription ? ` — ${opt.itemDescription}` : ''}</option>
            {/each}
          </select>
        {:else}
          <input
            id="classic-nutrientRegime"
            data-column="NutrientRegime"
            type="text"
            class="classic-input classic-mono"
            value={ctrl.draft.nutrientRegime ?? ''}
            disabled={fieldDisabled('nutrientRegime')}
            oninput={(e) => setText('nutrientRegime', e.currentTarget.value, 5, 'Nutrient Regime')}
          />
        {/if}
      </div>
      <div class="classic-cell" class:is-draft={isFieldDraft('becSiteUnit')} style="grid-column: span 4;">
        <label class="classic-label" for="classic-becSiteUnit">BEC Master Site Unit</label>
        <input
          id="classic-becSiteUnit"
          data-column="BECSiteUnit"
          type="text"
          class="classic-input classic-mono"
          value={ctrl.draft.becSiteUnit ?? ''}
          disabled={fieldDisabled('becSiteUnit') || !ctrl.masterAllowed}
          oninput={(e) => setText('becSiteUnit', e.currentTarget.value, 100, 'BEC Master Site Unit')}
        />
      </div>
      <div class="classic-cell" class:is-draft={isFieldDraft('userSiteUnit')} style="grid-column: span 4;">
        <label class="classic-label" for="classic-userSiteUnit">
          <span>Working Site Unit</span>
          {#if !fieldDisabled('userSiteUnit') && ctrl.draft.becSiteUnit}
            <button
              type="button"
              class="classic-mini-btn"
              title="Copy BEC Master Site Unit to Working Site Unit"
              onclick={copyBecToWorkingUnit}
            >
              <Copy size={10} aria-hidden="true" /> From Master
            </button>
          {/if}
        </label>
        <input
          id="classic-userSiteUnit"
          data-column="UserSiteUnit"
          type="text"
          class="classic-input classic-mono"
          value={ctrl.draft.userSiteUnit ?? ''}
          disabled={fieldDisabled('userSiteUnit')}
          oninput={(e) => setText('userSiteUnit', e.currentTarget.value, 100, 'Working Site Unit')}
        />
      </div>
      <div class="classic-cell" class:is-draft={isFieldDraft('realmClass')} style="grid-column: span 2;">
        <label class="classic-label" for="classic-realmClass">Realm / Class</label>
        <input
          id="classic-realmClass"
          data-column="RealmClass"
          type="text"
          class="classic-input classic-mono"
          value={ctrl.draft.realmClass ?? ''}
          disabled={fieldDisabled('realmClass')}
          oninput={(e) => setText('realmClass', e.currentTarget.value, 15, 'Realm / Class')}
        />
      </div>
      <div class="classic-cell" class:is-draft={isFieldDraft('mapUnit')} style="grid-column: span 2;">
        <label class="classic-label" for="classic-mapUnit">Map Unit</label>
        <input
          id="classic-mapUnit"
          data-column="MapUnit"
          type="text"
          class="classic-input classic-mono"
          value={ctrl.draft.mapUnit ?? ''}
          disabled={fieldDisabled('mapUnit')}
          oninput={(e) => setText('mapUnit', e.currentTarget.value, 50, 'Map Unit')}
        />
      </div>
      <div
        class="classic-cell"
        class:is-draft={isFieldDraft('plotRepresenting')}
        style="grid-column: span 12;"
        data-full-row
      >
        <label class="classic-label" for="classic-plotRepresenting">Plot Representing</label>
        <input
          id="classic-plotRepresenting"
          data-column="PlotRepresenting"
          type="text"
          class="classic-input"
          value={ctrl.draft.plotRepresenting ?? ''}
          disabled={fieldDisabled('plotRepresenting')}
          oninput={(e) => setText('plotRepresenting', e.currentTarget.value, 255, 'Plot Representing')}
        />
      </div>
    </div>
  </section>

  <FS882CardSiteTopographySection {ctrl} {fieldDisabled} {isFieldDraft} {setText} {numDisplay} {setNumber}>
    {#snippet extendedArcticFields()}
      {#if ctrl.extendedShrubs}
        <div
          class="classic-cell"
          class:is-error={Boolean(ctrl.headerValidation.snowCoverRegime)}
          style="grid-column: span 6;"
          data-extended-arctic-fields
        >
          <label class="classic-label" for="header-snowCoverregime">Snow Cover Regime (Extended)</label>
          <input
            id="header-snowCoverregime"
            data-column="SnowCoverregime"
            type="text"
            class="classic-input classic-mono"
            value={ctrl.snowCoverRegimeInput}
            disabled={ctrl.arcticInputsDisabled || ctrl.capabilities.snowCoverRegime !== true}
            aria-invalid={ctrl.headerValidation.snowCoverRegime ? 'true' : undefined}
            oninput={(e) => ctrl.stageSnowCoverRegime(e.currentTarget.value)}
          />
          {#if ctrl.headerValidation.snowCoverRegime}<p class="classic-field-error" role="alert">
              {ctrl.headerValidation.snowCoverRegime}
            </p>{/if}
        </div>
        <div
          class="classic-cell"
          class:is-error={Boolean(ctrl.headerValidation.activeLayerDepth)}
          style="grid-column: span 6;"
        >
          <label class="classic-label" for="header-activeLayerDepth">Active Layer Depth (cm)</label>
          <input
            id="header-activeLayerDepth"
            data-column="ActiveLayerDepth"
            type="text"
            inputmode="decimal"
            class="classic-input classic-mono classic-num"
            value={ctrl.activeLayerDepthInput}
            disabled={ctrl.arcticInputsDisabled || ctrl.capabilities.activeLayerDepth !== true}
            aria-invalid={ctrl.headerValidation.activeLayerDepth ? 'true' : undefined}
            oninput={(e) => ctrl.stageActiveLayerDepth(e.currentTarget.value)}
          />
          {#if ctrl.headerValidation.activeLayerDepth}<p class="classic-field-error" role="alert">
              {ctrl.headerValidation.activeLayerDepth}
            </p>{/if}
        </div>
      {/if}
    {/snippet}
  </FS882CardSiteTopographySection>

  <FS882CardSiteNotesSection
    {ctrl}
    {substrateTotal}
    {fieldDisabled}
    {isFieldDraft}
    {setText}
    {numDisplay}
    {setNumber}
  />

  {#if !(IS_WEB_READONLY && $webMeta?.picturesAvailable === false) && ctrl.pState?.activeProject && ctrl.original}
    <details
      class="classic-block"
      open={picturesExpanded}
      ontoggle={(e) => {
        picturesExpanded = e.currentTarget.open;
      }}
    >
      <summary class="classic-block-header cursor-pointer">
        <span>7. Linked Plot Pictures</span>
        <span class="text-[10px] font-normal">Expand to review linked photos</span>
      </summary>
      {#if picturesExpanded}
        <div class="p-2">
          {#await import('../pictures/PicturePanel.svelte') then { default: PicturePanel }}
            <PicturePanel
              contextId={ctrl.siviContextId}
              project={ctrl.pState.activeProject}
              plotNumber={ctrl.original.plotNumber}
              disabled={pictureDisabled || ctrl.authEditLocked}
              metadataDisabled={pictureMetadataDisabled || ctrl.authEditLocked}
              onBusyChange={(pending) => {
                ctrl.pictureBusy = pending;
              }}
              metadataSession={pictureMetadataSession}
            />
          {/await}
        </div>
      {/if}
    </details>
  {/if}
</article>
