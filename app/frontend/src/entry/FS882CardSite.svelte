<script lang="ts">
  import { Camera, Copy, FileSpreadsheet } from '@lucide/svelte';
  import type { FS882Header } from '../../bindings/github.com/boostao/vpro/app';
  import type { PictureMetadataSession } from '../pictures/pictureMetadataSession';
  import { webMeta } from '../shared/state';
  import { IS_WEB_READONLY } from '../web/runtimeMode';
  import FS882CardSiteLocationSection from './FS882CardSiteLocationSection.svelte';
  import FS882CardSiteNotesSection from './FS882CardSiteNotesSection.svelte';
  import FS882CardSiteTopographySection from './FS882CardSiteTopographySection.svelte';
  import LibraryCombobox from './LibraryCombobox.svelte';
  import { computeSubstrateTotal } from './classicFS882Helpers';
  import {
    FS882_ACCESS_TEXT_LIMITS,
    formatCoordForDisplay,
    formatDateForDisplay,
    validateHeaderTextConstraint,
    validateUTMEastingConstraint,
    validateUTMNorthingConstraint,
    validateUTMZoneConstraint,
  } from './fs882FieldConstraints';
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
  let rawDate = $state<string | null>(null);
  let lastRevisionKey = '';

  $effect(() => {
    const key = `${ctrl.original?.plotNumber ?? '__new__'}:${ctrl.headerRevision}`;
    if (key !== lastRevisionKey) {
      lastRevisionKey = key;
      rawNumbers = {};
      rawDate = null;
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

  const dateDisplayValue = $derived(rawDate !== null ? rawDate : formatDateForDisplay(ctrl.draft.date));

  const becZoneOptions = $derived(ctrl.children.becZoneOptions);
  const becSubZoneOptions = $derived(ctrl.children.becSubZoneOptions);
  const becSiteSeriesOptions = $derived(ctrl.children.becSiteSeriesOptions);
  const transDistribOptions = $derived(ctrl.children.getListOptions('TransDistrib'));
  const moistureOptions = $derived(ctrl.children.getListOptions('MoistureRegime'));
  const nutrientOptions = $derived(ctrl.children.getListOptions('NutrientRegime'));
  const realmClassOptions = $derived(ctrl.children.getListOptions('RealmClass'));
  const snowCoverOptions = $derived(ctrl.children.getListOptions('SnowCoverRegime'));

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
    const origVal = ctrl.original ? ctrl.original[key] : null;
    const err =
      key === 'utmZone'
        ? validateUTMZoneConstraint(value, origVal)
        : validateHeaderTextConstraint(value, origVal, maxLen, label);
    ctrl.validateHeader(key, err);
    ctrl.markDirty();
  }

  function setDateText(raw: string) {
    rawDate = raw;
    setText('date', raw, FS882_ACCESS_TEXT_LIMITS.date, 'Date');
  }

  function numDisplay(key: NumberKey): string {
    if (rawNumbers[key] !== undefined) return rawNumbers[key] ?? '';
    const v = ctrl.draft[key];
    if (v == null) return '';
    if (key === 'latitude' || key === 'longitude') {
      return formatCoordForDisplay(v);
    }
    return String(v);
  }

  function setNumber(
    key: NumberKey,
    raw: string,
    label: string,
    opts: { integer?: boolean; min?: number; max?: number; utmKind?: 'easting' | 'northing' } = {}
  ) {
    rawNumbers = { ...rawNumbers, [key]: raw };
    const origVal = ctrl.original ? ctrl.original[key] : null;
    if (opts.utmKind === 'easting') {
      const res = validateUTMEastingConstraint(raw, origVal);
      if (res.error === null) ctrl.draft[key] = res.value;
      ctrl.validateHeader(key, res.error);
      ctrl.markDirty();
      return;
    }
    if (opts.utmKind === 'northing') {
      const res = validateUTMNorthingConstraint(raw, origVal);
      if (res.error === null) ctrl.draft[key] = res.value;
      ctrl.validateHeader(key, res.error);
      ctrl.markDirty();
      return;
    }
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
    if (origVal != null && parsed === origVal) {
      ctrl.draft[key] = parsed === 0 ? 0 : parsed;
      ctrl.validateHeader(key, null);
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
    } else if (raw.length > FS882_ACCESS_TEXT_LIMITS.plotNumber) {
      ctrl.validateHeader(
        'plotNumber',
        `Plot Number must be ${FS882_ACCESS_TEXT_LIMITS.plotNumber} characters or fewer.`
      );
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

  function refreshBecLookups() {
    void ctrl.children.ensureBecChoices(ctrl.draft.zone ?? null, ctrl.draft.subZone ?? null);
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

  <!-- Major Paper Chunk 1: Site Identification, Location & Classification -->
  <section class="classic-block" data-classic-site-chunk="1">
    <div class="classic-block-header">
      <span>1. Site Identification, Location &amp; Classification</span>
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
        style="grid-column: span 2;"
      >
        <label class="classic-label" for="classic-plotNumber">
          <span>Plot No.</span><span class="classic-hint">max 7</span>
        </label>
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
      <div
        class="classic-cell"
        class:is-draft={isFieldDraft('projectId')}
        class:is-error={Boolean(ctrl.headerValidation.projectId)}
        style="grid-column: span 2;"
      >
        <label class="classic-label" for="classic-projectId">Project ID</label>
        <input
          id="classic-projectId"
          data-column="ProjectID"
          type="text"
          list={ctrl.projectIdDatalist.length > 0 ? 'classic-projectId-options' : undefined}
          class="classic-input classic-mono"
          value={ctrl.draft.projectId ?? ''}
          disabled={fieldDisabled('projectId')}
          aria-invalid={ctrl.headerValidation.projectId ? 'true' : undefined}
          oninput={(e) => setText('projectId', e.currentTarget.value, FS882_ACCESS_TEXT_LIMITS.projectId, 'Project ID')}
        />
        {#if ctrl.headerValidation.projectId}<p class="classic-field-error" role="alert">
            {ctrl.headerValidation.projectId}
          </p>{/if}
      </div>
      <div
        class="classic-cell"
        class:is-draft={isFieldDraft('fieldNo')}
        class:is-error={Boolean(ctrl.headerValidation.fieldNo)}
        style="grid-column: span 2;"
      >
        <label class="classic-label" for="classic-fieldNo">Field No.</label>
        <input
          id="classic-fieldNo"
          data-column="FieldNumber"
          type="text"
          class="classic-input classic-mono"
          value={ctrl.draft.fieldNo ?? ''}
          disabled={fieldDisabled('fieldNo')}
          aria-invalid={ctrl.headerValidation.fieldNo ? 'true' : undefined}
          oninput={(e) => setText('fieldNo', e.currentTarget.value, FS882_ACCESS_TEXT_LIMITS.fieldNo, 'Field Number')}
        />
        {#if ctrl.headerValidation.fieldNo}<p class="classic-field-error" role="alert">
            {ctrl.headerValidation.fieldNo}
          </p>{/if}
      </div>
      <div
        class="classic-cell"
        class:is-draft={isFieldDraft('date')}
        class:is-error={Boolean(ctrl.headerValidation.date)}
        style="grid-column: span 2;"
      >
        <label class="classic-label" for="classic-date">Date</label>
        <input
          id="classic-date"
          data-column="Date"
          type="text"
          placeholder="YYYY-MM-DD"
          class="classic-input classic-mono"
          value={dateDisplayValue}
          disabled={fieldDisabled('date')}
          aria-invalid={ctrl.headerValidation.date ? 'true' : undefined}
          oninput={(e) => setDateText(e.currentTarget.value)}
        />
        {#if ctrl.headerValidation.date}<p class="classic-field-error" role="alert">
            {ctrl.headerValidation.date}
          </p>{/if}
      </div>
      <div
        class="classic-cell"
        class:is-draft={isFieldDraft('surveyor')}
        class:is-error={Boolean(ctrl.headerValidation.surveyor)}
        style="grid-column: span 2;"
      >
        <label class="classic-label" for="classic-surveyor">Site Surveyor</label>
        <input
          id="classic-surveyor"
          data-column="SiteSurveyor"
          type="text"
          class="classic-input"
          value={ctrl.draft.surveyor ?? ''}
          disabled={fieldDisabled('surveyor')}
          aria-invalid={ctrl.headerValidation.surveyor ? 'true' : undefined}
          oninput={(e) =>
            setText('surveyor', e.currentTarget.value, FS882_ACCESS_TEXT_LIMITS.surveyor, 'Site Surveyor')}
        />
        {#if ctrl.headerValidation.surveyor}<p class="classic-field-error" role="alert">
            {ctrl.headerValidation.surveyor}
          </p>{/if}
      </div>
      <div
        class="classic-cell"
        class:is-draft={isFieldDraft('photo')}
        class:is-error={Boolean(ctrl.headerValidation.photo)}
        style="grid-column: span 2;"
      >
        <label class="classic-label" for="classic-photo">Photo Roll / Frame</label>
        <input
          id="classic-photo"
          data-column="Photo"
          type="text"
          class="classic-input classic-mono"
          value={ctrl.draft.photo ?? ''}
          disabled={fieldDisabled('photo')}
          aria-invalid={ctrl.headerValidation.photo ? 'true' : undefined}
          oninput={(e) => setText('photo', e.currentTarget.value, FS882_ACCESS_TEXT_LIMITS.photo, 'Photo')}
        />
        {#if ctrl.headerValidation.photo}<p class="classic-field-error" role="alert">
            {ctrl.headerValidation.photo}
          </p>{/if}
      </div>
    </div>

    <FS882CardSiteLocationSection {ctrl} {fieldDisabled} {isFieldDraft} {setText} {numDisplay} {setNumber} />

    <!-- Sub-band: BGC & Edatopic Classification -->
    <div class="classic-subband">
      <span>BGC &amp; Edatopic Classification</span>
      <span class="classic-mono">{bgcMask}</span>
    </div>
    <div class="classic-grid">
      <div
        class="classic-cell"
        class:is-draft={isFieldDraft('zone')}
        class:is-error={Boolean(ctrl.headerValidation.zone)}
        style="grid-column: span 2;"
      >
        <label class="classic-label" for="classic-zone">BGC Zone</label>
        <LibraryCombobox
          id="classic-zone"
          dataColumn="Zone"
          value={ctrl.draft.zone ?? ''}
          options={becZoneOptions}
          disabled={fieldDisabled('zone')}
          ariaInvalid={Boolean(ctrl.headerValidation.zone)}
          showUnmatchedHint={true}
          onOpen={refreshBecLookups}
          onValueChange={(next) => {
            setText('zone', next, FS882_ACCESS_TEXT_LIMITS.zone, 'BGC Zone');
            void ctrl.children.ensureBecChoices(next || null, ctrl.draft.subZone ?? null);
          }}
        />
        {#if ctrl.headerValidation.zone}<p class="classic-field-error" role="alert">
            {ctrl.headerValidation.zone}
          </p>{/if}
      </div>
      <div
        class="classic-cell"
        class:is-draft={isFieldDraft('subZone')}
        class:is-error={Boolean(ctrl.headerValidation.subZone)}
        style="grid-column: span 2;"
      >
        <label class="classic-label" for="classic-subZone">Subzone / Var.</label>
        <LibraryCombobox
          id="classic-subZone"
          dataColumn="SubZone"
          value={ctrl.draft.subZone ?? ''}
          options={becSubZoneOptions}
          disabled={fieldDisabled('subZone')}
          ariaInvalid={Boolean(ctrl.headerValidation.subZone)}
          showUnmatchedHint={true}
          onOpen={refreshBecLookups}
          onValueChange={(next) => {
            setText('subZone', next, FS882_ACCESS_TEXT_LIMITS.subZone, 'Subzone');
            void ctrl.children.ensureBecChoices(ctrl.draft.zone ?? null, next || null);
          }}
        />
        {#if ctrl.headerValidation.subZone}<p class="classic-field-error" role="alert">
            {ctrl.headerValidation.subZone}
          </p>{/if}
      </div>
      <div
        class="classic-cell"
        class:is-draft={isFieldDraft('siteSeries')}
        class:is-error={Boolean(ctrl.headerValidation.siteSeries)}
        style="grid-column: span 2;"
      >
        <label class="classic-label" for="classic-siteSeries">Site Series</label>
        <LibraryCombobox
          id="classic-siteSeries"
          dataColumn="SiteSeries"
          value={ctrl.draft.siteSeries ?? ''}
          options={becSiteSeriesOptions}
          disabled={fieldDisabled('siteSeries')}
          ariaInvalid={Boolean(ctrl.headerValidation.siteSeries)}
          showUnmatchedHint={true}
          onOpen={refreshBecLookups}
          onValueChange={(next) => setText('siteSeries', next, FS882_ACCESS_TEXT_LIMITS.siteSeries, 'Site Series')}
        />
        {#if ctrl.headerValidation.siteSeries}<p class="classic-field-error" role="alert">
            {ctrl.headerValidation.siteSeries}
          </p>{/if}
      </div>
      <div
        class="classic-cell"
        class:is-draft={isFieldDraft('transition')}
        class:is-error={Boolean(ctrl.headerValidation.transition)}
        style="grid-column: span 2;"
      >
        <label class="classic-label" for="classic-transition">Transitional</label>
        <LibraryCombobox
          id="classic-transition"
          dataColumn="TransDistrib"
          value={ctrl.draft.transition ?? ''}
          options={transDistribOptions}
          disabled={fieldDisabled('transition')}
          ariaInvalid={Boolean(ctrl.headerValidation.transition)}
          showUnmatchedHint={true}
          onValueChange={(next) => setText('transition', next, FS882_ACCESS_TEXT_LIMITS.transition, 'Transitional')}
        />
        {#if ctrl.headerValidation.transition}<p class="classic-field-error" role="alert">
            {ctrl.headerValidation.transition}
          </p>{/if}
      </div>
      <div
        class="classic-cell"
        class:is-draft={isFieldDraft('moistureRegime')}
        class:is-error={Boolean(ctrl.headerValidation.moistureRegime)}
        style="grid-column: span 2;"
        data-help-id="site.moisture_regime"
      >
        <label class="classic-label" for="classic-moistureRegime">Moisture (rSMR)</label>
        <LibraryCombobox
          id="classic-moistureRegime"
          dataColumn="MoistureRegime"
          value={ctrl.draft.moistureRegime ?? ''}
          options={moistureOptions}
          disabled={fieldDisabled('moistureRegime')}
          ariaInvalid={Boolean(ctrl.headerValidation.moistureRegime)}
          showUnmatchedHint={true}
          onValueChange={(next) =>
            setText('moistureRegime', next, FS882_ACCESS_TEXT_LIMITS.moistureRegime, 'Moisture Regime')}
        />
        {#if ctrl.headerValidation.moistureRegime}<p class="classic-field-error" role="alert">
            {ctrl.headerValidation.moistureRegime}
          </p>{/if}
      </div>
      <div
        class="classic-cell"
        class:is-draft={isFieldDraft('nutrientRegime')}
        class:is-error={Boolean(ctrl.headerValidation.nutrientRegime)}
        style="grid-column: span 2;"
      >
        <label class="classic-label" for="classic-nutrientRegime">Nutrient (rSNR)</label>
        <LibraryCombobox
          id="classic-nutrientRegime"
          dataColumn="NutrientRegime"
          value={ctrl.draft.nutrientRegime ?? ''}
          options={nutrientOptions}
          disabled={fieldDisabled('nutrientRegime')}
          ariaInvalid={Boolean(ctrl.headerValidation.nutrientRegime)}
          showUnmatchedHint={true}
          onValueChange={(next) =>
            setText('nutrientRegime', next, FS882_ACCESS_TEXT_LIMITS.nutrientRegime, 'Nutrient Regime')}
        />
        {#if ctrl.headerValidation.nutrientRegime}<p class="classic-field-error" role="alert">
            {ctrl.headerValidation.nutrientRegime}
          </p>{/if}
      </div>
      <div
        class="classic-cell"
        class:is-draft={isFieldDraft('becSiteUnit')}
        class:is-error={Boolean(ctrl.headerValidation.becSiteUnit)}
        style="grid-column: span 4;"
      >
        <label class="classic-label" for="classic-becSiteUnit">BEC Master Site Unit</label>
        <input
          id="classic-becSiteUnit"
          data-column="BECSiteUnit"
          type="text"
          class="classic-input classic-mono"
          value={ctrl.draft.becSiteUnit ?? ''}
          disabled={fieldDisabled('becSiteUnit') || !ctrl.masterAllowed}
          aria-invalid={ctrl.headerValidation.becSiteUnit ? 'true' : undefined}
          oninput={(e) =>
            setText('becSiteUnit', e.currentTarget.value, FS882_ACCESS_TEXT_LIMITS.becSiteUnit, 'BEC Master Site Unit')}
        />
        {#if ctrl.headerValidation.becSiteUnit}<p class="classic-field-error" role="alert">
            {ctrl.headerValidation.becSiteUnit}
          </p>{/if}
      </div>
      <div
        class="classic-cell"
        class:is-draft={isFieldDraft('userSiteUnit')}
        class:is-error={Boolean(ctrl.headerValidation.userSiteUnit)}
        style="grid-column: span 4;"
      >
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
          aria-invalid={ctrl.headerValidation.userSiteUnit ? 'true' : undefined}
          oninput={(e) =>
            setText('userSiteUnit', e.currentTarget.value, FS882_ACCESS_TEXT_LIMITS.userSiteUnit, 'Working Site Unit')}
        />
        {#if ctrl.headerValidation.userSiteUnit}<p class="classic-field-error" role="alert">
            {ctrl.headerValidation.userSiteUnit}
          </p>{/if}
      </div>
      <div
        class="classic-cell"
        class:is-draft={isFieldDraft('realmClass')}
        class:is-error={Boolean(ctrl.headerValidation.realmClass)}
        style="grid-column: span 2;"
      >
        <label class="classic-label" for="classic-realmClass">Realm / Class</label>
        <LibraryCombobox
          id="classic-realmClass"
          dataColumn="RealmClass"
          value={ctrl.draft.realmClass ?? ''}
          options={realmClassOptions}
          disabled={fieldDisabled('realmClass')}
          ariaInvalid={Boolean(ctrl.headerValidation.realmClass)}
          showUnmatchedHint={true}
          onValueChange={(next) => setText('realmClass', next, FS882_ACCESS_TEXT_LIMITS.realmClass, 'Realm / Class')}
        />
        {#if ctrl.headerValidation.realmClass}<p class="classic-field-error" role="alert">
            {ctrl.headerValidation.realmClass}
          </p>{/if}
      </div>
      <div
        class="classic-cell"
        class:is-draft={isFieldDraft('mapUnit')}
        class:is-error={Boolean(ctrl.headerValidation.mapUnit)}
        style="grid-column: span 2;"
      >
        <label class="classic-label" for="classic-mapUnit">Map Unit</label>
        <input
          id="classic-mapUnit"
          data-column="MapUnit"
          type="text"
          class="classic-input classic-mono"
          value={ctrl.draft.mapUnit ?? ''}
          disabled={fieldDisabled('mapUnit')}
          aria-invalid={ctrl.headerValidation.mapUnit ? 'true' : undefined}
          oninput={(e) => setText('mapUnit', e.currentTarget.value, FS882_ACCESS_TEXT_LIMITS.mapUnit, 'Map Unit')}
        />
        {#if ctrl.headerValidation.mapUnit}<p class="classic-field-error" role="alert">
            {ctrl.headerValidation.mapUnit}
          </p>{/if}
      </div>
      <div
        class="classic-cell"
        class:is-draft={isFieldDraft('plotRepresenting')}
        class:is-error={Boolean(ctrl.headerValidation.plotRepresenting)}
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
          aria-invalid={ctrl.headerValidation.plotRepresenting ? 'true' : undefined}
          oninput={(e) =>
            setText(
              'plotRepresenting',
              e.currentTarget.value,
              FS882_ACCESS_TEXT_LIMITS.plotRepresenting,
              'Plot Representing'
            )}
        />
        {#if ctrl.headerValidation.plotRepresenting}<p class="classic-field-error" role="alert">
            {ctrl.headerValidation.plotRepresenting}
          </p>{/if}
      </div>
    </div>
  </section>

  <!-- Major Paper Chunk 2: Topography, Stand, Substrate & Site Notes -->
  <section class="classic-block" data-classic-site-chunk="2">
    <div class="classic-block-header">
      <span>2. Topography, Stand, Substrate &amp; Site Notes</span>
      <span class="classic-mono">SUBSTRATE TOTAL: {substrateTotal !== null ? `${substrateTotal}%` : '—'} / 100%</span>
    </div>

    <FS882CardSiteTopographySection {ctrl} {fieldDisabled} {isFieldDraft} {setText} {numDisplay} {setNumber}>
      {#snippet extendedArcticFields()}
        {#if ctrl.extendedShrubs}
          <div
            class="classic-cell"
            class:is-error={Boolean(ctrl.headerValidation.snowCoverRegime)}
            style="grid-column: span 6;"
            data-column="SnowCoverregime"
            data-extended-arctic-fields
          >
            <label class="classic-label" for="header-snowCoverregime">Snow Cover Regime (Extended)</label>
            <LibraryCombobox
              id="header-snowCoverregime"
              value={ctrl.snowCoverRegimeInput}
              options={snowCoverOptions}
              disabled={ctrl.arcticInputsDisabled || ctrl.capabilities.snowCoverRegime !== true}
              ariaInvalid={Boolean(ctrl.headerValidation.snowCoverRegime)}
              showUnmatchedHint={true}
              onValueChange={(next) => ctrl.stageSnowCoverRegime(next)}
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
  </section>

  <!-- Non-Card Office & Administrative Add-On Fields (Bottom of Card 1) -->
  <section class="classic-block classic-office-block" data-classic-office-section>
    <div class="classic-block-header">
      <span>Office &amp; Administrative (Non-Card Fields)</span>
    </div>
    <div class="classic-grid">
      <div
        class="classic-cell"
        class:is-draft={isFieldDraft('enteredBy')}
        class:is-error={Boolean(ctrl.headerValidation.enteredBy)}
        style="grid-column: span 4;"
      >
        <label class="classic-label" for="classic-enteredBy">Entered By</label>
        <input
          id="classic-enteredBy"
          data-column="EnteredBy"
          type="text"
          class="classic-input"
          value={ctrl.draft.enteredBy ?? ''}
          disabled={fieldDisabled('enteredBy')}
          aria-invalid={ctrl.headerValidation.enteredBy ? 'true' : undefined}
          oninput={(e) => setText('enteredBy', e.currentTarget.value, FS882_ACCESS_TEXT_LIMITS.enteredBy, 'Entered By')}
        />
        {#if ctrl.headerValidation.enteredBy}<p class="classic-field-error" role="alert">
            {ctrl.headerValidation.enteredBy}
          </p>{/if}
      </div>
      <div class="classic-cell" class:is-draft={isFieldDraft('updatedFromCards')} style="grid-column: span 3;">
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
      <div
        class="classic-cell"
        class:is-draft={isFieldDraft('officeNotes')}
        class:is-error={Boolean(ctrl.headerValidation.officeNotes)}
        style="grid-column: span 5;"
        data-full-row
      >
        <label class="classic-label" for="classic-officeNotes">Office Notes</label>
        <textarea
          id="classic-officeNotes"
          data-column="OfficeNotes"
          rows={2}
          class="classic-textarea"
          value={ctrl.draft.officeNotes ?? ''}
          disabled={fieldDisabled('officeNotes')}
          aria-invalid={ctrl.headerValidation.officeNotes ? 'true' : undefined}
          oninput={(e) => setText('officeNotes', e.currentTarget.value, 0, 'Office Notes')}></textarea>
        {#if ctrl.headerValidation.officeNotes}<p class="classic-field-error" role="alert">
            {ctrl.headerValidation.officeNotes}
          </p>{/if}
      </div>
    </div>
  </section>

  {#if !(IS_WEB_READONLY && $webMeta?.picturesAvailable === false) && ctrl.pState?.activeProject && ctrl.original}
    <details
      class="classic-block classic-office-block"
      open={picturesExpanded}
      ontoggle={(e) => {
        picturesExpanded = e.currentTarget.open;
      }}
    >
      <summary class="classic-block-header cursor-pointer">
        <span>Linked Plot Pictures</span>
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
