<script lang="ts">
  import { Plus, Trash2 } from '@lucide/svelte';
  import type { FS882Header, HumusRecord, MineralRecord } from '../../bindings/github.com/boostao/vpro/app';
  import { IS_WEB_READONLY } from '../web/runtimeMode';
  import LibraryCombobox from './LibraryCombobox.svelte';
  import { sortHumusHorizonsLMH25, sortMineralHorizonsLMH25 } from './classicFS882Helpers';
  import { FS882_ACCESS_TEXT_LIMITS, validateHeaderTextConstraint } from './fs882FieldConstraints';
  import type { FS882Controller } from './fs882FormController.svelte';

  type NullableTextKey = {
    [K in keyof FS882Header]: FS882Header[K] extends string | null ? K : never;
  }[keyof FS882Header];
  type NumberKey = {
    [K in keyof FS882Header]: FS882Header[K] extends number | null ? K : never;
  }[keyof FS882Header];

  let { ctrl }: { ctrl: FS882Controller } = $props();

  let rawNumbers = $state<Partial<Record<NumberKey, string>>>({});
  let lastRevisionKey = '';

  $effect(() => {
    const key = `${ctrl.original?.plotNumber ?? '__new__'}:${ctrl.headerRevision}`;
    if (key !== lastRevisionKey) {
      lastRevisionKey = key;
      rawNumbers = {};
    }
  });

  const disabled = $derived(ctrl.headerInputsDisabled);
  const soilDisabled = $derived(IS_WEB_READONLY || ctrl.children.soilEditingDisabled);
  const sortedHumus = $derived(sortHumusHorizonsLMH25(ctrl.children.humusList, ctrl.children.soilDrafts));
  const sortedMineral = $derived(sortMineralHorizonsLMH25(ctrl.children.mineralList, ctrl.children.soilDrafts));

  const subgroupOptions = $derived(ctrl.children.getListOptions('SoilClassSubgroup'));
  const greatGroupOptions = $derived(ctrl.children.getListOptions('SoilClassGroup'));
  const drainageOptions = $derived(ctrl.children.getListOptions('SoilDrainage'));
  const humusFormOptions = $derived(ctrl.children.getListOptions('HumusForm'));
  const humusPhaseOptions = $derived(ctrl.children.getListOptions('HumusFormPhase'));
  const rootRestrictOptions = $derived(ctrl.children.getListOptions('RootRestrictingType'));
  const rootZoneOptions = $derived(ctrl.children.getListOptions('RootZoneParticleSize'));
  const waterSourceOptions = $derived(ctrl.children.getListOptions('WaterSource'));
  const floodFreqOptions = $derived(ctrl.children.getListOptions('FloodingRegimeFreq'));
  const floodDurOptions = $derived(ctrl.children.getListOptions('FloodingRegimeDur'));
  const terrainTextureOptions = $derived(ctrl.children.getListOptions('TerrainTexture'));
  const surficialMaterialOptions = $derived(ctrl.children.getListOptions('SurficialMaterial'));
  const surfaceExpOptions = $derived(ctrl.children.getListOptions('SurfaceExp'));
  const geoMorProOptions = $derived(ctrl.children.getListOptions('GeoMorPro'));
  const bedrockOptions = $derived(ctrl.children.getListOptions('BedrockType'));

  const humusHorizonOptions = $derived(ctrl.children.getListOptions('HumusHorizon'));
  const humusStrDegOptions = $derived(ctrl.children.getListOptions('HumusStructureDegree'));
  const humusStrKindOptions = $derived(ctrl.children.getListOptions('HumusStructureKind'));
  const mycelOptions = $derived(ctrl.children.getListOptions('MycelAbundance'));
  const rootAbundOptions = $derived(ctrl.children.getListOptions('RootAbundance'));
  const rootSizeOptions = $derived(ctrl.children.getListOptions('RootSize'));
  const vonPostOptions = $derived(ctrl.children.getListOptions('vonPost'));
  const soilTextureOptions = $derived(ctrl.children.getListOptions('SoilTexture'));

  const terrainFields = [
    {
      key: 'terrainTextureSurf',
      col: 'TerrainTextureSurf',
      label: 'Surf. Texture',
      max: FS882_ACCESS_TEXT_LIMITS.terrainTextureSurf,
      list: 'TerrainTexture',
    },
    {
      key: 'surficialMaterialSurf',
      col: 'SurficialMaterialSurf',
      label: 'Surf. Material',
      max: FS882_ACCESS_TEXT_LIMITS.surficialMaterialSurf,
      list: 'SurficialMaterial',
    },
    {
      key: 'surfaceExpSurf',
      col: 'SurfaceExpSurf',
      label: 'Surf. Expression',
      max: FS882_ACCESS_TEXT_LIMITS.surfaceExpSurf,
      list: 'SurfaceExp',
    },
    {
      key: 'geoMorProSurf',
      col: 'GeoMorProSurf',
      label: 'Surf. Geomorph.',
      max: FS882_ACCESS_TEXT_LIMITS.geoMorProSurf,
      list: 'GeoMorPro',
    },
    {
      key: 'terrainTextureSubSurf',
      col: 'TerrainTextureSubSurf',
      label: 'Subsurf. Texture',
      max: FS882_ACCESS_TEXT_LIMITS.terrainTextureSubSurf,
      list: 'TerrainTexture',
    },
    {
      key: 'surficialMaterialSubSurf',
      col: 'SurficialMaterialSubSurf',
      label: 'Subsurf. Material',
      max: FS882_ACCESS_TEXT_LIMITS.surficialMaterialSubSurf,
      list: 'SurficialMaterial',
    },
    {
      key: 'surfaceExpSubSurf',
      col: 'SurfaceExpSubSurf',
      label: 'Subsurf. Expr.',
      max: FS882_ACCESS_TEXT_LIMITS.surfaceExpSubSurf,
      list: 'SurfaceExp',
    },
    {
      key: 'geoMorProSubSurf',
      col: 'GeoMorProSubSurf',
      label: 'Subsurf. Geomorph.',
      max: FS882_ACCESS_TEXT_LIMITS.geoMorProSubSurf,
      list: 'GeoMorPro',
    },
  ] as const;

  const geologyFields = [
    {
      key: 'bedrockGeology1',
      col: 'BedrockGeology1',
      label: 'Bedrock 1',
      max: FS882_ACCESS_TEXT_LIMITS.bedrockGeology1,
    },
    {
      key: 'bedrockGeology2',
      col: 'BedrockGeology2',
      label: 'Bedrock 2',
      max: FS882_ACCESS_TEXT_LIMITS.bedrockGeology2,
    },
    {
      key: 'bedrockGeology3',
      col: 'BedrockGeology3',
      label: 'Bedrock 3',
      max: FS882_ACCESS_TEXT_LIMITS.bedrockGeology3,
    },
    {
      key: 'coarseFragLith1',
      col: 'CoarseFragLith1',
      label: 'CF Lith 1',
      max: FS882_ACCESS_TEXT_LIMITS.coarseFragLith1,
    },
    {
      key: 'coarseFragLith2',
      col: 'CoarseFragLith2',
      label: 'CF Lith 2',
      max: FS882_ACCESS_TEXT_LIMITS.coarseFragLith2,
    },
    {
      key: 'coarseFragLith3',
      col: 'CoarseFragLith3',
      label: 'CF Lith 3',
      max: FS882_ACCESS_TEXT_LIMITS.coarseFragLith3,
    },
  ] as const;

  function terrainOptionsFor(list: 'TerrainTexture' | 'SurficialMaterial' | 'SurfaceExp' | 'GeoMorPro') {
    if (list === 'TerrainTexture') return terrainTextureOptions;
    if (list === 'SurficialMaterial') return surficialMaterialOptions;
    if (list === 'SurfaceExp') return surfaceExpOptions;
    return geoMorProOptions;
  }

  function fieldDisabled(key: keyof FS882Header): boolean {
    if (disabled) return true;
    if (Object.keys(ctrl.capabilities).length > 0 && ctrl.capabilities[key] !== true) return true;
    return false;
  }

  function isFieldDraft(key: keyof FS882Header): boolean {
    if (!ctrl.original) return ctrl.draft[key] != null && ctrl.draft[key] !== '';
    return ctrl.draft[key] !== ctrl.original[key];
  }

  function setText(key: Exclude<NullableTextKey, 'plotNumber'>, raw: string, maxLen = 0, label = String(key)) {
    const value = raw === '' ? null : raw;
    ctrl.draft[key] = value;
    const origVal = ctrl.original ? ctrl.original[key] : null;
    ctrl.validateHeader(key, validateHeaderTextConstraint(value, origVal, maxLen, label));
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
    const origVal = ctrl.original ? ctrl.original[key] : null;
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

  function humusCellVal(row: HumusRecord, field: keyof HumusRecord, draftKey: string): string {
    const staged = ctrl.children.soilDrafts[`Humus/${row.id}`]?.cells?.[draftKey];
    if (staged !== undefined) return staged.raw;
    const val = row[field];
    return val == null ? '' : String(val);
  }

  function humusCellErr(row: HumusRecord, draftKey: string): string | null {
    return ctrl.children.soilDrafts[`Humus/${row.id}`]?.cells?.[draftKey]?.error ?? null;
  }

  function humusRowDraft(row: HumusRecord): boolean {
    return Boolean(ctrl.children.soilDrafts[`Humus/${row.id}`]);
  }

  function mineralCellVal(row: MineralRecord, field: keyof MineralRecord, draftKey: string): string {
    const staged = ctrl.children.soilDrafts[`Mineral/${row.id}`]?.cells?.[draftKey];
    if (staged !== undefined) return staged.raw;
    const val = row[field];
    return val == null ? '' : String(val);
  }

  function mineralCellErr(row: MineralRecord, draftKey: string): string | null {
    return ctrl.children.soilDrafts[`Mineral/${row.id}`]?.cells?.[draftKey]?.error ?? null;
  }

  function mineralRowDraft(row: MineralRecord): boolean {
    return Boolean(ctrl.children.soilDrafts[`Mineral/${row.id}`]);
  }
</script>

<article class="classic-card" data-classic-card="soil" aria-label="FS882 Card 2 — Soil and Terrain">
  <header class="classic-card-masthead">
    <div>
      <div class="classic-card-kicker">B.C. Ministry of Forests · LMH25 Field Card</div>
      <div class="classic-card-title">CARD 2 — SOIL &amp; TERRAIN (FS882)</div>
    </div>
    <div class="classic-card-badges">
      {#if ctrl.draft.soilClassSubGroup || ctrl.draft.soilClassGroup}
        <span class="classic-card-stamp">
          {[ctrl.draft.soilClassSubGroup, ctrl.draft.soilClassGroup].filter(Boolean).join('.')}
        </span>
      {/if}
      {#if ctrl.draft.humusForm}
        <span class="classic-card-stamp">HUMUS: {ctrl.draft.humusForm}</span>
      {/if}
      <span class="classic-card-stamp">PLOT: {ctrl.draft.plotNumber || '(New)'}</span>
    </div>
  </header>

  <!-- Section 1: Soil Classification, Humus Form & Drainage -->
  <section class="classic-block">
    <div class="classic-block-header">
      <span>1. Soil Classification, Humus Form, Rooting &amp; Drainage</span>
    </div>
    <div class="classic-grid">
      <div
        class="classic-cell"
        class:is-draft={isFieldDraft('soilSurveyor')}
        class:is-error={Boolean(ctrl.headerValidation.soilSurveyor)}
        style="grid-column: span 3;"
      >
        <label class="classic-label" for="header-soilSurveyor">Soil Surveyor</label>
        <input
          id="header-soilSurveyor"
          data-column="SoilSurveyor"
          type="text"
          class="classic-input"
          value={ctrl.draft.soilSurveyor ?? ''}
          disabled={fieldDisabled('soilSurveyor')}
          aria-invalid={ctrl.headerValidation.soilSurveyor ? 'true' : undefined}
          oninput={(e) =>
            setText('soilSurveyor', e.currentTarget.value, FS882_ACCESS_TEXT_LIMITS.soilSurveyor, 'Soil Surveyor')}
        />
        {#if ctrl.headerValidation.soilSurveyor}<p class="classic-field-error" role="alert">
            {ctrl.headerValidation.soilSurveyor}
          </p>{/if}
      </div>
      <div
        class="classic-cell"
        class:is-draft={isFieldDraft('soilClassSubGroup')}
        class:is-error={Boolean(ctrl.headerValidation.soilClassSubGroup)}
        style="grid-column: span 3;"
      >
        <label class="classic-label" for="classic-soilClassSubGroup">Soil Subgroup</label>
        <LibraryCombobox
          id="classic-soilClassSubGroup"
          dataColumn="SoilClassSubGroup"
          value={ctrl.draft.soilClassSubGroup ?? ''}
          options={subgroupOptions}
          disabled={fieldDisabled('soilClassSubGroup')}
          ariaInvalid={Boolean(ctrl.headerValidation.soilClassSubGroup)}
          showUnmatchedHint={true}
          onValueChange={(next) =>
            setText('soilClassSubGroup', next, FS882_ACCESS_TEXT_LIMITS.soilClassSubGroup, 'Soil Subgroup')}
        />
        {#if ctrl.headerValidation.soilClassSubGroup}<p class="classic-field-error" role="alert">
            {ctrl.headerValidation.soilClassSubGroup}
          </p>{/if}
      </div>
      <div
        class="classic-cell"
        class:is-draft={isFieldDraft('soilClassGroup')}
        class:is-error={Boolean(ctrl.headerValidation.soilClassGroup)}
        style="grid-column: span 3;"
      >
        <label class="classic-label" for="classic-soilClassGroup">Great Group</label>
        <LibraryCombobox
          id="classic-soilClassGroup"
          dataColumn="SoilClassGroup"
          value={ctrl.draft.soilClassGroup ?? ''}
          options={greatGroupOptions}
          disabled={fieldDisabled('soilClassGroup')}
          ariaInvalid={Boolean(ctrl.headerValidation.soilClassGroup)}
          showUnmatchedHint={true}
          onValueChange={(next) =>
            setText('soilClassGroup', next, FS882_ACCESS_TEXT_LIMITS.soilClassGroup, 'Great Group')}
        />
        {#if ctrl.headerValidation.soilClassGroup}<p class="classic-field-error" role="alert">
            {ctrl.headerValidation.soilClassGroup}
          </p>{/if}
      </div>
      <div
        class="classic-cell"
        class:is-draft={isFieldDraft('soilDrainage')}
        class:is-error={Boolean(ctrl.headerValidation.soilDrainage)}
        style="grid-column: span 3;"
      >
        <label class="classic-label" for="classic-soilDrainage">Soil Drainage</label>
        <LibraryCombobox
          id="classic-soilDrainage"
          dataColumn="SoilDrainage"
          value={ctrl.draft.soilDrainage ?? ''}
          options={drainageOptions}
          disabled={fieldDisabled('soilDrainage')}
          ariaInvalid={Boolean(ctrl.headerValidation.soilDrainage)}
          showUnmatchedHint={true}
          onValueChange={(next) =>
            setText('soilDrainage', next, FS882_ACCESS_TEXT_LIMITS.soilDrainage, 'Soil Drainage')}
        />
        {#if ctrl.headerValidation.soilDrainage}<p class="classic-field-error" role="alert">
            {ctrl.headerValidation.soilDrainage}
          </p>{/if}
      </div>
      <div
        class="classic-cell"
        class:is-draft={isFieldDraft('humusForm')}
        class:is-error={Boolean(ctrl.headerValidation.humusForm)}
        style="grid-column: span 3;"
      >
        <label class="classic-label" for="classic-humusForm">Humus Form</label>
        <LibraryCombobox
          id="classic-humusForm"
          dataColumn="HumusForm"
          value={ctrl.draft.humusForm ?? ''}
          options={humusFormOptions}
          disabled={fieldDisabled('humusForm')}
          ariaInvalid={Boolean(ctrl.headerValidation.humusForm)}
          showUnmatchedHint={true}
          onValueChange={(next) => setText('humusForm', next, FS882_ACCESS_TEXT_LIMITS.humusForm, 'Humus Form')}
        />
        {#if ctrl.headerValidation.humusForm}<p class="classic-field-error" role="alert">
            {ctrl.headerValidation.humusForm}
          </p>{/if}
      </div>
      <div
        class="classic-cell"
        class:is-draft={isFieldDraft('humusFormPhase')}
        class:is-error={Boolean(ctrl.headerValidation.humusFormPhase)}
        style="grid-column: span 3;"
      >
        <label class="classic-label" for="classic-humusFormPhase">Humus Phase</label>
        <LibraryCombobox
          id="classic-humusFormPhase"
          dataColumn="HumusFormPhase"
          value={ctrl.draft.humusFormPhase ?? ''}
          options={humusPhaseOptions}
          disabled={fieldDisabled('humusFormPhase')}
          ariaInvalid={Boolean(ctrl.headerValidation.humusFormPhase)}
          showUnmatchedHint={true}
          onValueChange={(next) =>
            setText('humusFormPhase', next, FS882_ACCESS_TEXT_LIMITS.humusFormPhase, 'Humus Phase')}
        />
        {#if ctrl.headerValidation.humusFormPhase}<p class="classic-field-error" role="alert">
            {ctrl.headerValidation.humusFormPhase}
          </p>{/if}
      </div>
      <div
        class="classic-cell"
        class:is-draft={isFieldDraft('humusThickness')}
        class:is-error={Boolean(ctrl.headerValidation.humusThickness)}
        style="grid-column: span 2;"
      >
        <label class="classic-label" for="classic-humusThickness">Humus Thick. (cm)</label>
        <input
          id="classic-humusThickness"
          data-column="HumusThickness"
          type="text"
          inputmode="decimal"
          class="classic-input classic-mono classic-num"
          value={numDisplay('humusThickness')}
          disabled={fieldDisabled('humusThickness')}
          aria-invalid={ctrl.headerValidation.humusThickness ? 'true' : undefined}
          oninput={(e) => setNumber('humusThickness', e.currentTarget.value, 'Humus Thickness', { min: 0 })}
        />
        {#if ctrl.headerValidation.humusThickness}<p class="classic-field-error" role="alert">
            {ctrl.headerValidation.humusThickness}
          </p>{/if}
      </div>
      <div
        class="classic-cell"
        class:is-draft={isFieldDraft('rootingDepth')}
        class:is-error={Boolean(ctrl.headerValidation.rootingDepth)}
        style="grid-column: span 2;"
      >
        <label class="classic-label" for="classic-rootingDepth">Rooting Depth (cm)</label>
        <input
          id="classic-rootingDepth"
          data-column="RootingDepth"
          type="text"
          inputmode="numeric"
          class="classic-input classic-mono classic-num"
          value={numDisplay('rootingDepth')}
          disabled={fieldDisabled('rootingDepth')}
          aria-invalid={ctrl.headerValidation.rootingDepth ? 'true' : undefined}
          oninput={(e) =>
            setNumber('rootingDepth', e.currentTarget.value, 'Rooting Depth', { integer: true, min: 0, max: 32767 })}
        />
        {#if ctrl.headerValidation.rootingDepth}<p class="classic-field-error" role="alert">
            {ctrl.headerValidation.rootingDepth}
          </p>{/if}
      </div>
      <div
        class="classic-cell"
        class:is-draft={isFieldDraft('seepageDepth')}
        class:is-error={Boolean(ctrl.headerValidation.seepageDepth)}
        style="grid-column: span 2;"
      >
        <label class="classic-label" for="classic-seepageDepth">Seepage Depth (cm)</label>
        <input
          id="classic-seepageDepth"
          data-column="SeepageDepth"
          type="text"
          inputmode="numeric"
          class="classic-input classic-mono classic-num"
          value={numDisplay('seepageDepth')}
          disabled={fieldDisabled('seepageDepth')}
          aria-invalid={ctrl.headerValidation.seepageDepth ? 'true' : undefined}
          oninput={(e) =>
            setNumber('seepageDepth', e.currentTarget.value, 'Seepage Depth', { integer: true, min: 0, max: 32767 })}
        />
        {#if ctrl.headerValidation.seepageDepth}<p class="classic-field-error" role="alert">
            {ctrl.headerValidation.seepageDepth}
          </p>{/if}
      </div>
      <div
        class="classic-cell"
        class:is-draft={isFieldDraft('rootRestrictingType')}
        class:is-error={Boolean(ctrl.headerValidation.rootRestrictingType)}
        style="grid-column: span 3;"
      >
        <label class="classic-label" for="classic-rootRestrictingType">Root Restrict. Type</label>
        <LibraryCombobox
          id="classic-rootRestrictingType"
          dataColumn="RootRestrictingType"
          value={ctrl.draft.rootRestrictingType ?? ''}
          options={rootRestrictOptions}
          disabled={fieldDisabled('rootRestrictingType')}
          ariaInvalid={Boolean(ctrl.headerValidation.rootRestrictingType)}
          showUnmatchedHint={true}
          onValueChange={(next) =>
            setText('rootRestrictingType', next, FS882_ACCESS_TEXT_LIMITS.rootRestrictingType, 'Root Restricting Type')}
        />
        {#if ctrl.headerValidation.rootRestrictingType}<p class="classic-field-error" role="alert">
            {ctrl.headerValidation.rootRestrictingType}
          </p>{/if}
      </div>
      <div
        class="classic-cell"
        class:is-draft={isFieldDraft('rootRestrictingDepth')}
        class:is-error={Boolean(ctrl.headerValidation.rootRestrictingDepth)}
        style="grid-column: span 2;"
      >
        <label class="classic-label" for="classic-rootRestrictingDepth">Restrict. Depth (cm)</label>
        <input
          id="classic-rootRestrictingDepth"
          data-column="RootRestrictingDepth"
          type="text"
          inputmode="numeric"
          class="classic-input classic-mono classic-num"
          value={numDisplay('rootRestrictingDepth')}
          disabled={fieldDisabled('rootRestrictingDepth')}
          aria-invalid={ctrl.headerValidation.rootRestrictingDepth ? 'true' : undefined}
          oninput={(e) =>
            setNumber('rootRestrictingDepth', e.currentTarget.value, 'Restricting Depth', {
              integer: true,
              min: 0,
              max: 32767,
            })}
        />
        {#if ctrl.headerValidation.rootRestrictingDepth}<p class="classic-field-error" role="alert">
            {ctrl.headerValidation.rootRestrictingDepth}
          </p>{/if}
      </div>
      <div
        class="classic-cell"
        class:is-draft={isFieldDraft('rootZoneParticleSize')}
        class:is-error={Boolean(ctrl.headerValidation.rootZoneParticleSize)}
        style="grid-column: span 2;"
      >
        <label class="classic-label" for="classic-rootZoneParticleSize">Root Zone Part. Size</label>
        <LibraryCombobox
          id="classic-rootZoneParticleSize"
          dataColumn="RootZoneParticleSize"
          value={ctrl.draft.rootZoneParticleSize ?? ''}
          options={rootZoneOptions}
          disabled={fieldDisabled('rootZoneParticleSize')}
          ariaInvalid={Boolean(ctrl.headerValidation.rootZoneParticleSize)}
          showUnmatchedHint={true}
          onValueChange={(next) =>
            setText(
              'rootZoneParticleSize',
              next,
              FS882_ACCESS_TEXT_LIMITS.rootZoneParticleSize,
              'Root Zone Particle Size'
            )}
        />
        {#if ctrl.headerValidation.rootZoneParticleSize}<p class="classic-field-error" role="alert">
            {ctrl.headerValidation.rootZoneParticleSize}
          </p>{/if}
      </div>
      <div
        class="classic-cell"
        class:is-draft={isFieldDraft('waterSource')}
        class:is-error={Boolean(ctrl.headerValidation.waterSource)}
        style="grid-column: span 2;"
      >
        <label class="classic-label" for="classic-waterSource">Water Source</label>
        <LibraryCombobox
          id="classic-waterSource"
          dataColumn="WaterSource"
          value={ctrl.draft.waterSource ?? ''}
          options={waterSourceOptions}
          disabled={fieldDisabled('waterSource')}
          ariaInvalid={Boolean(ctrl.headerValidation.waterSource)}
          showUnmatchedHint={true}
          onValueChange={(next) => setText('waterSource', next, FS882_ACCESS_TEXT_LIMITS.waterSource, 'Water Source')}
        />
        {#if ctrl.headerValidation.waterSource}<p class="classic-field-error" role="alert">
            {ctrl.headerValidation.waterSource}
          </p>{/if}
      </div>
      <div
        class="classic-cell"
        class:is-draft={isFieldDraft('floodingRegimeFreq') || isFieldDraft('floodingRegimeDur')}
        class:is-error={Boolean(ctrl.headerValidation.floodingRegimeFreq || ctrl.headerValidation.floodingRegimeDur)}
        style="grid-column: span 3;"
      >
        <label class="classic-label" for="classic-floodingRegimeFreq">Flooding (Freq / Dur)</label>
        <div class="flex gap-1">
          <LibraryCombobox
            id="classic-floodingRegimeFreq"
            dataColumn="FloodingRegimeFreq"
            placeholder="Freq"
            value={ctrl.draft.floodingRegimeFreq ?? ''}
            options={floodFreqOptions}
            disabled={fieldDisabled('floodingRegimeFreq')}
            ariaInvalid={Boolean(ctrl.headerValidation.floodingRegimeFreq)}
            compact={true}
            showUnmatchedHint={true}
            onValueChange={(next) =>
              setText('floodingRegimeFreq', next, FS882_ACCESS_TEXT_LIMITS.floodingRegimeFreq, 'Flooding Freq')}
          />
          <LibraryCombobox
            id="classic-floodingRegimeDur"
            dataColumn="FloodingRegimeDur"
            ariaLabel="Flooding Duration"
            placeholder="Dur"
            value={ctrl.draft.floodingRegimeDur ?? ''}
            options={floodDurOptions}
            disabled={fieldDisabled('floodingRegimeDur')}
            ariaInvalid={Boolean(ctrl.headerValidation.floodingRegimeDur)}
            compact={true}
            showUnmatchedHint={true}
            onValueChange={(next) =>
              setText('floodingRegimeDur', next, FS882_ACCESS_TEXT_LIMITS.floodingRegimeDur, 'Flooding Dur')}
          />
        </div>
        {#if ctrl.headerValidation.floodingRegimeFreq || ctrl.headerValidation.floodingRegimeDur}
          <p class="classic-field-error" role="alert">
            {ctrl.headerValidation.floodingRegimeFreq ?? ctrl.headerValidation.floodingRegimeDur}
          </p>
        {/if}
      </div>
    </div>
  </section>

  <!-- Section 2: Bedrock & Parent Material / Terrain -->
  <section class="classic-block">
    <div class="classic-block-header">
      <span>2. Bedrock Geology &amp; Parent Material (Surface / Subsurface)</span>
    </div>
    <div class="classic-grid">
      {#each terrainFields as field (field.key)}
        <div
          class="classic-cell"
          class:is-draft={isFieldDraft(field.key)}
          class:is-error={Boolean(ctrl.headerValidation[field.key])}
          style="grid-column: span 3;"
        >
          <label class="classic-label" for={`classic-${field.key}`}>{field.label}</label>
          <LibraryCombobox
            id={`classic-${field.key}`}
            dataColumn={field.col}
            value={ctrl.draft[field.key] ?? ''}
            options={terrainOptionsFor(field.list)}
            disabled={fieldDisabled(field.key)}
            ariaInvalid={Boolean(ctrl.headerValidation[field.key])}
            showUnmatchedHint={true}
            onValueChange={(next) => setText(field.key, next, field.max, field.label)}
          />
          {#if ctrl.headerValidation[field.key]}<p class="classic-field-error" role="alert">
              {ctrl.headerValidation[field.key]}
            </p>{/if}
        </div>
      {/each}
      {#each geologyFields as field (field.key)}
        <div
          class="classic-cell"
          class:is-draft={isFieldDraft(field.key)}
          class:is-error={Boolean(ctrl.headerValidation[field.key])}
          style="grid-column: span 2;"
        >
          <label class="classic-label" for={`classic-${field.key}`}>{field.label}</label>
          <LibraryCombobox
            id={`classic-${field.key}`}
            dataColumn={field.col}
            value={ctrl.draft[field.key] ?? ''}
            options={bedrockOptions}
            disabled={fieldDisabled(field.key)}
            ariaInvalid={Boolean(ctrl.headerValidation[field.key])}
            compact={true}
            showUnmatchedHint={true}
            onValueChange={(next) => setText(field.key, next, field.max, field.label)}
          />
          {#if ctrl.headerValidation[field.key]}<p class="classic-field-error" role="alert">
              {ctrl.headerValidation[field.key]}
            </p>{/if}
        </div>
      {/each}
    </div>
  </section>

  <!-- Section 3: Organic Horizons (_Humus) — LMH25 Upward/Downward Ordering -->
  <section class="classic-block" data-classic-organic-horizons data-help-id="humus.upper_lower_depth">
    <div class="classic-block-header">
      <span>
        3. Organic Horizons ({sortedHumus.length}) — Upland L/F/H Upward (DESC) · Wetland Of/Om/Oh Downward (ASC)
      </span>
      <div class="flex items-center gap-1">
        {#if !IS_WEB_READONLY}
          <button
            type="button"
            class="classic-mini-btn classic-mini-btn-primary"
            data-classic-add-humus
            disabled={soilDisabled || ctrl.children.soilUnsaved}
            onclick={() => ctrl.children.openNewChild('humus')}
          >
            <Plus size={11} aria-hidden="true" /> Add Organic Horizon
          </button>
        {/if}
      </div>
    </div>
    {#if ctrl.children.historicalSoilUnavailable}
      <p role="status" class="p-2 text-xs text-amber-900 bg-amber-50">{ctrl.children.historicalSoilUnavailable}</p>
    {/if}
    <div class="classic-table-wrap">
      <table class="classic-table">
        <thead>
          <tr>
            <th>Horizon</th>
            <th>Upper (cm)</th>
            <th>Lower (cm)</th>
            <th>Str. Deg</th>
            <th>Str. Kind</th>
            <th>Mycel</th>
            <th>Fecal</th>
            <th>Roots Ab/Sz</th>
            <th>von Post</th>
            <th>pH</th>
            <th>Comment</th>
            {#if !IS_WEB_READONLY}<th style="width: 32px;">Del</th>{/if}
          </tr>
        </thead>
        <tbody>
          {#each sortedHumus as row (row.id)}
            <tr class:is-draft={humusRowDraft(row)} data-classic-humus-row={row.id}>
              <td style="min-width: 72px;">
                <LibraryCombobox
                  ariaLabel={`Organic horizon ${row.id}`}
                  className="classic-input classic-mono font-semibold"
                  value={humusCellVal(row, 'horizon', 'horizon')}
                  options={humusHorizonOptions}
                  disabled={soilDisabled}
                  ariaInvalid={Boolean(humusCellErr(row, 'horizon'))}
                  compact={true}
                  onValueChange={(next) => ctrl.children.stageSoilCell('Humus', row.id, 'Horizon', next)}
                />
              </td>
              <td style="width: 56px;">
                <input
                  type="text"
                  inputmode="decimal"
                  class="classic-input classic-mono classic-num"
                  aria-label={`Organic upper depth ${row.id}`}
                  value={humusCellVal(row, 'upperDepth', 'upperDepth')}
                  disabled={soilDisabled}
                  aria-invalid={humusCellErr(row, 'upperDepth') ? 'true' : undefined}
                  title={humusCellErr(row, 'upperDepth') ?? undefined}
                  oninput={(e) => ctrl.children.stageSoilCell('Humus', row.id, 'UpperDepth', e.currentTarget.value)}
                />
              </td>
              <td style="width: 56px;">
                <input
                  type="text"
                  inputmode="decimal"
                  class="classic-input classic-mono classic-num"
                  aria-label={`Organic lower depth ${row.id}`}
                  value={humusCellVal(row, 'lowerDepth', 'lowerDepth')}
                  disabled={soilDisabled}
                  aria-invalid={humusCellErr(row, 'lowerDepth') ? 'true' : undefined}
                  title={humusCellErr(row, 'lowerDepth') ?? undefined}
                  oninput={(e) => ctrl.children.stageSoilCell('Humus', row.id, 'LowerDepth', e.currentTarget.value)}
                />
              </td>
              <td style="width: 60px;">
                <LibraryCombobox
                  ariaLabel={`Humus structure degree ${row.id}`}
                  value={humusCellVal(row, 'humusStructureDegree', 'humusStructureDegree')}
                  options={humusStrDegOptions}
                  disabled={soilDisabled}
                  ariaInvalid={Boolean(humusCellErr(row, 'humusStructureDegree'))}
                  compact={true}
                  onValueChange={(next) => ctrl.children.stageSoilCell('Humus', row.id, 'HumusStructureDegree', next)}
                />
              </td>
              <td style="width: 64px;">
                <LibraryCombobox
                  ariaLabel={`Humus structure kind ${row.id}`}
                  value={humusCellVal(row, 'humusStructureKind', 'humusStructureKind')}
                  options={humusStrKindOptions}
                  disabled={soilDisabled}
                  ariaInvalid={Boolean(humusCellErr(row, 'humusStructureKind'))}
                  compact={true}
                  onValueChange={(next) => ctrl.children.stageSoilCell('Humus', row.id, 'HumusStructureKind', next)}
                />
              </td>
              <td style="width: 56px;">
                <LibraryCombobox
                  ariaLabel={`Mycelium abundance ${row.id}`}
                  value={humusCellVal(row, 'mycelAbundance', 'mycelAbundance')}
                  options={mycelOptions}
                  disabled={soilDisabled}
                  ariaInvalid={Boolean(humusCellErr(row, 'mycelAbundance'))}
                  compact={true}
                  onValueChange={(next) => ctrl.children.stageSoilCell('Humus', row.id, 'MycelAbundance', next)}
                />
              </td>
              <td style="width: 56px;">
                <LibraryCombobox
                  ariaLabel={`Fecal abundance ${row.id}`}
                  value={humusCellVal(row, 'fecalAbundance', 'fecalAbundance')}
                  options={mycelOptions}
                  disabled={soilDisabled}
                  ariaInvalid={Boolean(humusCellErr(row, 'fecalAbundance'))}
                  compact={true}
                  onValueChange={(next) => ctrl.children.stageSoilCell('Humus', row.id, 'FecalAbundance', next)}
                />
              </td>
              <td style="width: 98px;">
                <div class="flex gap-0.5">
                  <LibraryCombobox
                    ariaLabel={`Humus roots abundance ${row.id}`}
                    placeholder="Ab"
                    value={humusCellVal(row, 'rootsAbundance', 'rootsAbundance')}
                    options={rootAbundOptions}
                    disabled={soilDisabled}
                    compact={true}
                    onValueChange={(next) => ctrl.children.stageSoilCell('Humus', row.id, 'RootsAbundance', next)}
                  />
                  <LibraryCombobox
                    ariaLabel={`Humus roots size ${row.id}`}
                    placeholder="Sz"
                    value={humusCellVal(row, 'rootsSize', 'rootsSize')}
                    options={rootSizeOptions}
                    disabled={soilDisabled}
                    compact={true}
                    onValueChange={(next) => ctrl.children.stageSoilCell('Humus', row.id, 'RootsSize', next)}
                  />
                </div>
              </td>
              <td style="width: 58px;">
                <LibraryCombobox
                  ariaLabel={`von Post ${row.id}`}
                  className="classic-input classic-mono classic-num"
                  value={humusCellVal(row, 'vonPost', 'vonPost')}
                  options={vonPostOptions}
                  disabled={soilDisabled}
                  ariaInvalid={Boolean(humusCellErr(row, 'vonPost'))}
                  compact={true}
                  onValueChange={(next) => ctrl.children.stageSoilCell('Humus', row.id, 'vonPost', next)}
                />
              </td>
              <td style="width: 48px;">
                <input
                  type="text"
                  inputmode="decimal"
                  class="classic-input classic-mono classic-num"
                  aria-label={`Humus pH ${row.id}`}
                  value={humusCellVal(row, 'ph', 'ph')}
                  disabled={soilDisabled}
                  aria-invalid={humusCellErr(row, 'ph') ? 'true' : undefined}
                  title={humusCellErr(row, 'ph') ?? undefined}
                  oninput={(e) => ctrl.children.stageSoilCell('Humus', row.id, 'HumusFormpH', e.currentTarget.value)}
                />
              </td>
              <td style="min-width: 100px;">
                <input
                  type="text"
                  class="classic-input"
                  aria-label={`Humus comment ${row.id}`}
                  value={humusCellVal(row, 'comment', 'comment')}
                  disabled={soilDisabled}
                  oninput={(e) => ctrl.children.stageSoilCell('Humus', row.id, 'Comment', e.currentTarget.value)}
                />
              </td>
              {#if !IS_WEB_READONLY}
                <td>
                  <button
                    type="button"
                    class="classic-mini-btn classic-mini-btn-danger"
                    title="Delete organic horizon"
                    aria-label={`Delete organic horizon ${row.id}`}
                    disabled={soilDisabled || ctrl.children.soilUnsaved}
                    onclick={() => void ctrl.children.deleteHumus(row.id)}
                  >
                    <Trash2 size={11} aria-hidden="true" />
                  </button>
                </td>
              {/if}
            </tr>
          {:else}
            <tr>
              <td colspan={IS_WEB_READONLY ? 11 : 12} class="text-center italic py-2 text-vpro-ink-muted">
                No organic horizons recorded.
              </td>
            </tr>
          {/each}
        </tbody>
      </table>
    </div>
  </section>

  <!-- Section 4: Mineral Horizons (_Mineral) — LMH25 Downward Ordering -->
  <section class="classic-block" data-classic-mineral-horizons data-help-id="mineral.texture_cf">
    <div class="classic-block-header">
      <span>4. Mineral Horizons ({sortedMineral.length}) — Downward from 0 cm (UpperDepth ASC)</span>
      {#if !IS_WEB_READONLY}
        <button
          type="button"
          class="classic-mini-btn classic-mini-btn-primary"
          data-classic-add-mineral
          disabled={soilDisabled || ctrl.children.soilUnsaved}
          onclick={() => ctrl.children.openNewChild('mineral')}
        >
          <Plus size={11} aria-hidden="true" /> Add Mineral Horizon
        </button>
      {/if}
    </div>
    <div class="classic-table-wrap">
      <table class="classic-table">
        <thead>
          <tr>
            <th>Horizon</th>
            <th>Upper (cm)</th>
            <th>Lower (cm)</th>
            <th>Texture</th>
            <th>Colour</th>
            <th>CF G/C/S</th>
            <th>CF Tot%</th>
            <th>Roots Ab/Sz</th>
            <th>pH</th>
            <th>Comments</th>
            {#if !IS_WEB_READONLY}<th style="width: 32px;">Del</th>{/if}
          </tr>
        </thead>
        <tbody>
          {#each sortedMineral as row (row.id)}
            <tr class:is-draft={mineralRowDraft(row)} data-classic-mineral-row={row.id}>
              <td style="min-width: 58px;">
                <input
                  type="text"
                  class="classic-input classic-mono font-semibold"
                  aria-label={`Mineral horizon ${row.id}`}
                  value={mineralCellVal(row, 'horizon', 'horizon')}
                  disabled={soilDisabled}
                  aria-invalid={mineralCellErr(row, 'horizon') ? 'true' : undefined}
                  title={mineralCellErr(row, 'horizon') ?? 'Max 8 characters'}
                  oninput={(e) => ctrl.children.stageSoilCell('Mineral', row.id, 'Horizon', e.currentTarget.value)}
                />
              </td>
              <td style="width: 54px;">
                <input
                  type="text"
                  inputmode="decimal"
                  class="classic-input classic-mono classic-num"
                  aria-label={`Mineral upper depth ${row.id}`}
                  value={mineralCellVal(row, 'upperDepth', 'upperDepth')}
                  disabled={soilDisabled}
                  aria-invalid={mineralCellErr(row, 'upperDepth') ? 'true' : undefined}
                  title={mineralCellErr(row, 'upperDepth') ?? undefined}
                  oninput={(e) => ctrl.children.stageSoilCell('Mineral', row.id, 'UpperDepth', e.currentTarget.value)}
                />
              </td>
              <td style="width: 54px;">
                <input
                  type="text"
                  inputmode="decimal"
                  class="classic-input classic-mono classic-num"
                  aria-label={`Mineral lower depth ${row.id}`}
                  value={mineralCellVal(row, 'lowerDepth', 'lowerDepth')}
                  disabled={soilDisabled}
                  aria-invalid={mineralCellErr(row, 'lowerDepth') ? 'true' : undefined}
                  title={mineralCellErr(row, 'lowerDepth') ?? undefined}
                  oninput={(e) => ctrl.children.stageSoilCell('Mineral', row.id, 'LowerDepth', e.currentTarget.value)}
                />
              </td>
              <td style="width: 68px;">
                <LibraryCombobox
                  ariaLabel={`Mineral texture ${row.id}`}
                  value={mineralCellVal(row, 'texture', 'texture')}
                  options={soilTextureOptions}
                  disabled={soilDisabled}
                  ariaInvalid={Boolean(mineralCellErr(row, 'texture'))}
                  compact={true}
                  onValueChange={(next) => ctrl.children.stageSoilCell('Mineral', row.id, 'Texture', next)}
                />
              </td>
              <td style="width: 82px;">
                <input
                  type="text"
                  class="classic-input classic-mono"
                  aria-label={`Mineral colour ${row.id}`}
                  value={mineralCellVal(row, 'colour', 'colour')}
                  disabled={soilDisabled}
                  aria-invalid={mineralCellErr(row, 'colour') ? 'true' : undefined}
                  title={mineralCellErr(row, 'colour') ?? 'Max 14 characters'}
                  oninput={(e) => ctrl.children.stageSoilCell('Mineral', row.id, 'Colour', e.currentTarget.value)}
                />
              </td>
              <td style="width: 108px;">
                <div class="flex gap-0.5">
                  <input
                    type="text"
                    inputmode="decimal"
                    class="classic-input classic-mono classic-num"
                    aria-label={`Gravel percent ${row.id}`}
                    placeholder="G"
                    value={mineralCellVal(row, 'percentCoarseFragsGravel', 'percentCoarseFragsGravel')}
                    disabled={soilDisabled}
                    aria-invalid={mineralCellErr(row, 'percentCoarseFragsGravel') ? 'true' : undefined}
                    oninput={(e) =>
                      ctrl.children.stageSoilCell('Mineral', row.id, 'PercentCoarseFragsGravel', e.currentTarget.value)}
                  />
                  <input
                    type="text"
                    inputmode="decimal"
                    class="classic-input classic-mono classic-num"
                    aria-label={`Cobbles percent ${row.id}`}
                    placeholder="C"
                    value={mineralCellVal(row, 'percentCoarseFragsCobbles', 'percentCoarseFragsCobbles')}
                    disabled={soilDisabled}
                    aria-invalid={mineralCellErr(row, 'percentCoarseFragsCobbles') ? 'true' : undefined}
                    oninput={(e) =>
                      ctrl.children.stageSoilCell(
                        'Mineral',
                        row.id,
                        'PercentCoarseFragsCobbles',
                        e.currentTarget.value
                      )}
                  />
                  <input
                    type="text"
                    inputmode="decimal"
                    class="classic-input classic-mono classic-num"
                    aria-label={`Stones percent ${row.id}`}
                    placeholder="S"
                    value={mineralCellVal(row, 'percentCoarseFragsStones', 'percentCoarseFragsStones')}
                    disabled={soilDisabled}
                    aria-invalid={mineralCellErr(row, 'percentCoarseFragsStones') ? 'true' : undefined}
                    oninput={(e) =>
                      ctrl.children.stageSoilCell('Mineral', row.id, 'PercentCoarseFragsStones', e.currentTarget.value)}
                  />
                </div>
              </td>
              <td style="width: 52px;">
                <input
                  type="text"
                  inputmode="decimal"
                  class="classic-input classic-mono classic-num"
                  aria-label={`Coarse fragments total ${row.id}`}
                  value={mineralCellVal(row, 'percentCoarseFragsTotal', 'percentCoarseFragsTotal')}
                  disabled={soilDisabled}
                  aria-invalid={mineralCellErr(row, 'percentCoarseFragsTotal') ? 'true' : undefined}
                  oninput={(e) =>
                    ctrl.children.stageSoilCell('Mineral', row.id, 'PercentCoarseFragsTotal', e.currentTarget.value)}
                />
              </td>
              <td style="width: 98px;">
                <div class="flex gap-0.5">
                  <LibraryCombobox
                    ariaLabel={`Mineral roots abundance ${row.id}`}
                    placeholder="Ab"
                    value={mineralCellVal(row, 'rootsAbundance', 'rootsAbundance')}
                    options={rootAbundOptions}
                    disabled={soilDisabled}
                    compact={true}
                    onValueChange={(next) => ctrl.children.stageSoilCell('Mineral', row.id, 'RootsAbundance', next)}
                  />
                  <LibraryCombobox
                    ariaLabel={`Mineral roots size ${row.id}`}
                    placeholder="Sz"
                    value={mineralCellVal(row, 'rootsSize', 'rootsSize')}
                    options={rootSizeOptions}
                    disabled={soilDisabled}
                    compact={true}
                    onValueChange={(next) => ctrl.children.stageSoilCell('Mineral', row.id, 'RootsSize', next)}
                  />
                </div>
              </td>
              <td style="width: 48px;">
                <input
                  type="text"
                  inputmode="decimal"
                  class="classic-input classic-mono classic-num"
                  aria-label={`Mineral pH ${row.id}`}
                  value={mineralCellVal(row, 'mineralFormpH', 'mineralFormpH')}
                  disabled={soilDisabled}
                  aria-invalid={mineralCellErr(row, 'mineralFormpH') ? 'true' : undefined}
                  oninput={(e) =>
                    ctrl.children.stageSoilCell('Mineral', row.id, 'MineralFormpH', e.currentTarget.value)}
                />
              </td>
              <td style="min-width: 100px;">
                <input
                  type="text"
                  class="classic-input"
                  aria-label={`Mineral comments ${row.id}`}
                  value={mineralCellVal(row, 'comments', 'comments')}
                  disabled={soilDisabled}
                  oninput={(e) => ctrl.children.stageSoilCell('Mineral', row.id, 'Comments', e.currentTarget.value)}
                />
              </td>
              {#if !IS_WEB_READONLY}
                <td>
                  <button
                    type="button"
                    class="classic-mini-btn classic-mini-btn-danger"
                    title="Delete mineral horizon"
                    aria-label={`Delete mineral horizon ${row.id}`}
                    disabled={soilDisabled || ctrl.children.soilUnsaved}
                    onclick={() => void ctrl.children.deleteSourceChild('SoilMineralXL', row.id)}
                  >
                    <Trash2 size={11} aria-hidden="true" />
                  </button>
                </td>
              {/if}
            </tr>
          {:else}
            <tr>
              <td colspan={IS_WEB_READONLY ? 10 : 11} class="text-center italic py-2 text-vpro-ink-muted">
                No mineral horizons recorded.
              </td>
            </tr>
          {/each}
        </tbody>
      </table>
    </div>
  </section>

  <!-- Section 5: Soil Notes -->
  <section class="classic-block">
    <div class="classic-block-header">
      <span>5. Soil Notes</span>
    </div>
    <div class="classic-grid">
      <div
        class="classic-cell"
        class:is-draft={isFieldDraft('soilNotes')}
        class:is-error={Boolean(ctrl.headerValidation.soilNotes)}
        style="grid-column: span 12;"
        data-full-row
      >
        <label class="classic-label" for="classic-soilNotes">Soil Profile &amp; Pit Notes</label>
        <textarea
          id="classic-soilNotes"
          data-column="SoilNotes"
          rows={2}
          class="classic-textarea"
          value={ctrl.draft.soilNotes ?? ''}
          disabled={fieldDisabled('soilNotes')}
          aria-invalid={ctrl.headerValidation.soilNotes ? 'true' : undefined}
          oninput={(e) => setText('soilNotes', e.currentTarget.value, 0, 'Soil Notes')}></textarea>
        {#if ctrl.headerValidation.soilNotes}<p class="classic-field-error" role="alert">
            {ctrl.headerValidation.soilNotes}
          </p>{/if}
      </div>
    </div>
  </section>
</article>
