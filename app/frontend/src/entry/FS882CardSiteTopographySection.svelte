<script lang="ts">
  import type { Snippet } from 'svelte';
  import type { FS882Header } from '../../bindings/github.com/boostao/vpro/app';
  import LibraryCombobox from './LibraryCombobox.svelte';
  import { FS882_ACCESS_TEXT_LIMITS } from './fs882FieldConstraints';
  import type { FS882Controller } from './fs882FormController.svelte';
  import type { LibraryOption } from './libraryComboboxHelpers';

  type NullableTextKey = {
    [K in keyof FS882Header]: FS882Header[K] extends string | null ? K : never;
  }[keyof FS882Header];
  type NumberKey = {
    [K in keyof FS882Header]: FS882Header[K] extends number | null ? K : never;
  }[keyof FS882Header];

  let {
    ctrl,
    fieldDisabled,
    isFieldDraft,
    setText,
    numDisplay,
    setNumber,
    extendedArcticFields,
  }: {
    ctrl: FS882Controller;
    fieldDisabled: (key: keyof FS882Header) => boolean;
    isFieldDraft: (key: keyof FS882Header) => boolean;
    setText: (key: Exclude<NullableTextKey, 'plotNumber'>, raw: string, maxLen?: number, label?: string) => void;
    numDisplay: (key: NumberKey) => string;
    setNumber: (
      key: NumberKey,
      raw: string,
      label: string,
      opts?: { integer?: boolean; min?: number; max?: number }
    ) => void;
    extendedArcticFields?: Snippet;
  } = $props();

  const FALLBACK_STRUCTURAL_STAGE_OPTIONS: readonly LibraryOption[] = [
    { code: '1', description: 'Non-vegetated / Sparse' },
    { code: '1a', description: 'Sparse' },
    { code: '1b', description: 'Bryoid' },
    { code: '1c', description: 'Lichen' },
    { code: '2', description: 'Herb' },
    { code: '2a', description: 'Forb-dominated' },
    { code: '2b', description: 'Graminoid-dominated' },
    { code: '2c', description: 'Aquatic' },
    { code: '2d', description: 'Dwarf shrub' },
    { code: '3', description: 'Shrub / Stunted trees' },
    { code: '3a', description: 'Low shrub (< 2 m)' },
    { code: '3b', description: 'Tall shrub (2–10 m)' },
    { code: '3c', description: 'Short stunted trees' },
    { code: '3d', description: 'Tall stunted trees' },
    { code: '4', description: 'Pole / Sapling' },
    { code: '5', description: 'Young Forest' },
    { code: '6', description: 'Mature Forest' },
    { code: '7', description: 'Old Forest' },
    { code: '7a', description: 'Old Forest (even/multi)' },
    { code: '7b', description: 'Very Old Forest' },
  ];

  const FALLBACK_SUCCESSIONAL_STATUS_OPTIONS: readonly LibraryOption[] = [
    { code: 'NV', description: 'Non-vegetated' },
    { code: 'PS', description: 'Pioneer seral' },
    { code: 'YS', description: 'Young seral' },
    { code: 'MS', description: 'Maturing seral' },
    { code: 'OS', description: 'Overmature seral' },
    { code: 'YC', description: 'Young climax' },
    { code: 'MC', description: 'Maturing climax' },
    { code: 'OC', description: 'Old climax' },
    { code: 'DC', description: 'Disclimax' },
  ];

  const mesoSlopeOptions = $derived(ctrl.children.getListOptions('MesoSlopePosition'));
  const surfaceShapeOptions = $derived(ctrl.children.getListOptions('SurfaceShape'));
  const structuralStageOptions = $derived.by(() => {
    const loaded = ctrl.children.getListOptions('StructuralStage');
    return loaded.length > 0 ? loaded : FALLBACK_STRUCTURAL_STAGE_OPTIONS;
  });
  const successionalStatusOptions = $derived.by(() => {
    const loaded = ctrl.children.getListOptions('SuccessionalStatus');
    return loaded.length > 0 ? loaded : FALLBACK_SUCCESSIONAL_STATUS_OPTIONS;
  });
  const microtopTypeOptions = $derived(ctrl.children.getListOptions('SurfaceTopography'));
  const microtopSizeOptions = $derived(ctrl.children.getListOptions('SurfaceTopographySize'));
  const exposureOptions = $derived(ctrl.children.getListOptions('Exposure'));
  const disturbanceOptions = $derived(ctrl.children.getListOptions('SiteDisturbance'));
  const qualityOptions = $derived(ctrl.children.getListOptions('PlotQualitySite'));
</script>

<!-- Topography, Stand Structure, Disturbance & Plot Quality -->
<div class="classic-grid">
  <div
    class="classic-cell"
    class:is-draft={isFieldDraft('elevation')}
    class:is-error={Boolean(ctrl.headerValidation.elevation)}
    style="grid-column: span 2;"
  >
    <label class="classic-label" for="classic-elevation">Elevation (m)</label>
    <input
      id="classic-elevation"
      data-column="Elevation"
      type="text"
      inputmode="numeric"
      class="classic-input classic-mono classic-num"
      value={numDisplay('elevation')}
      disabled={fieldDisabled('elevation')}
      aria-invalid={ctrl.headerValidation.elevation ? 'true' : undefined}
      oninput={(e) =>
        setNumber('elevation', e.currentTarget.value, 'Elevation', { integer: true, min: -32768, max: 32767 })}
    />
    {#if ctrl.headerValidation.elevation}<p class="classic-field-error" role="alert">
        {ctrl.headerValidation.elevation}
      </p>{/if}
  </div>
  <div
    class="classic-cell"
    class:is-draft={isFieldDraft('slope')}
    class:is-error={Boolean(ctrl.headerValidation.slope)}
    style="grid-column: span 2;"
  >
    <label class="classic-label" for="classic-slope">Slope (%)</label>
    <input
      id="classic-slope"
      data-column="SlopeGradient"
      type="text"
      inputmode="decimal"
      class="classic-input classic-mono classic-num"
      value={numDisplay('slope')}
      disabled={fieldDisabled('slope')}
      aria-invalid={ctrl.headerValidation.slope ? 'true' : undefined}
      oninput={(e) => setNumber('slope', e.currentTarget.value, 'Slope', { min: 0, max: 999 })}
    />
    {#if ctrl.headerValidation.slope}<p class="classic-field-error" role="alert">
        {ctrl.headerValidation.slope}
      </p>{/if}
  </div>
  <div
    class="classic-cell"
    class:is-draft={isFieldDraft('aspect')}
    class:is-error={Boolean(ctrl.headerValidation.aspect)}
    style="grid-column: span 2;"
  >
    <label class="classic-label" for="classic-aspect">Aspect (deg)</label>
    <input
      id="classic-aspect"
      data-column="Aspect"
      type="text"
      inputmode="numeric"
      class="classic-input classic-mono classic-num"
      value={numDisplay('aspect')}
      disabled={fieldDisabled('aspect')}
      aria-invalid={ctrl.headerValidation.aspect ? 'true' : undefined}
      oninput={(e) => setNumber('aspect', e.currentTarget.value, 'Aspect', { integer: true, min: 0, max: 999 })}
    />
    {#if ctrl.headerValidation.aspect}<p class="classic-field-error" role="alert">
        {ctrl.headerValidation.aspect}
      </p>{/if}
  </div>
  <div
    class="classic-cell"
    class:is-draft={isFieldDraft('mesoSlopePos')}
    class:is-error={Boolean(ctrl.headerValidation.mesoSlopePos)}
    style="grid-column: span 3;"
  >
    <label class="classic-label" for="classic-mesoSlopePos">Meso Slope Position</label>
    <LibraryCombobox
      id="classic-mesoSlopePos"
      dataColumn="MesoSlopePosition"
      value={ctrl.draft.mesoSlopePos ?? ''}
      options={mesoSlopeOptions}
      disabled={fieldDisabled('mesoSlopePos')}
      ariaInvalid={Boolean(ctrl.headerValidation.mesoSlopePos)}
      showUnmatchedHint={true}
      onValueChange={(next) =>
        setText('mesoSlopePos', next, FS882_ACCESS_TEXT_LIMITS.mesoSlopePos, 'Meso Slope Position')}
    />
    {#if ctrl.headerValidation.mesoSlopePos}<p class="classic-field-error" role="alert">
        {ctrl.headerValidation.mesoSlopePos}
      </p>{/if}
  </div>
  <div
    class="classic-cell"
    class:is-draft={isFieldDraft('surfaceShape')}
    class:is-error={Boolean(ctrl.headerValidation.surfaceShape)}
    style="grid-column: span 3;"
  >
    <label class="classic-label" for="classic-surfaceShape">Surface Shape</label>
    <LibraryCombobox
      id="classic-surfaceShape"
      dataColumn="SurfaceShape"
      value={ctrl.draft.surfaceShape ?? ''}
      options={surfaceShapeOptions}
      disabled={fieldDisabled('surfaceShape')}
      ariaInvalid={Boolean(ctrl.headerValidation.surfaceShape)}
      showUnmatchedHint={true}
      onValueChange={(next) => setText('surfaceShape', next, FS882_ACCESS_TEXT_LIMITS.surfaceShape, 'Surface Shape')}
    />
    {#if ctrl.headerValidation.surfaceShape}<p class="classic-field-error" role="alert">
        {ctrl.headerValidation.surfaceShape}
      </p>{/if}
  </div>
  <div
    class="classic-cell"
    class:is-draft={isFieldDraft('structuralStage')}
    class:is-error={Boolean(ctrl.headerValidation.structuralStage)}
    style="grid-column: span 3;"
  >
    <label class="classic-label" for="classic-structuralStage">Structural Stage</label>
    <LibraryCombobox
      id="classic-structuralStage"
      dataColumn="StructuralStage"
      value={ctrl.draft.structuralStage ?? ''}
      options={structuralStageOptions}
      disabled={fieldDisabled('structuralStage')}
      ariaInvalid={Boolean(ctrl.headerValidation.structuralStage)}
      showUnmatchedHint={true}
      onValueChange={(next) =>
        setText('structuralStage', next, FS882_ACCESS_TEXT_LIMITS.structuralStage, 'Structural Stage')}
    />
    {#if ctrl.headerValidation.structuralStage}<p class="classic-field-error" role="alert">
        {ctrl.headerValidation.structuralStage}
      </p>{/if}
  </div>
  <div
    class="classic-cell"
    class:is-draft={isFieldDraft('successional')}
    class:is-error={Boolean(ctrl.headerValidation.successional)}
    style="grid-column: span 3;"
  >
    <label class="classic-label" for="classic-successional">Successional Status</label>
    <LibraryCombobox
      id="classic-successional"
      dataColumn="SuccessionalStatus"
      value={ctrl.draft.successional ?? ''}
      options={successionalStatusOptions}
      disabled={fieldDisabled('successional')}
      ariaInvalid={Boolean(ctrl.headerValidation.successional)}
      showUnmatchedHint={true}
      onValueChange={(next) =>
        setText('successional', next, FS882_ACCESS_TEXT_LIMITS.successional, 'Successional Status')}
    />
    {#if ctrl.headerValidation.successional}<p class="classic-field-error" role="alert">
        {ctrl.headerValidation.successional}
      </p>{/if}
  </div>
  <div
    class="classic-cell"
    class:is-draft={isFieldDraft('standAge')}
    class:is-error={Boolean(ctrl.headerValidation.standAge)}
    style="grid-column: span 2;"
  >
    <label class="classic-label" for="classic-standAge">Stand Age (yr)</label>
    <input
      id="classic-standAge"
      data-column="StandAge"
      type="text"
      inputmode="numeric"
      class="classic-input classic-mono classic-num"
      value={numDisplay('standAge')}
      disabled={fieldDisabled('standAge')}
      aria-invalid={ctrl.headerValidation.standAge ? 'true' : undefined}
      oninput={(e) => setNumber('standAge', e.currentTarget.value, 'Stand Age', { integer: true, min: 0, max: 32767 })}
    />
    {#if ctrl.headerValidation.standAge}<p class="classic-field-error" role="alert">
        {ctrl.headerValidation.standAge}
      </p>{/if}
  </div>
  <div
    class="classic-cell"
    class:is-draft={isFieldDraft('microtopType') || isFieldDraft('microtopSize')}
    class:is-error={Boolean(ctrl.headerValidation.microtopType || ctrl.headerValidation.microtopSize)}
    style="grid-column: span 4;"
  >
    <label class="classic-label" for="classic-microtopType">Microtop. Type / Size</label>
    <div class="flex gap-1">
      <LibraryCombobox
        id="classic-microtopType"
        dataColumn="SurfaceTopographyType"
        placeholder="Type"
        value={ctrl.draft.microtopType ?? ''}
        options={microtopTypeOptions}
        disabled={fieldDisabled('microtopType')}
        ariaInvalid={Boolean(ctrl.headerValidation.microtopType)}
        compact={true}
        showUnmatchedHint={true}
        onValueChange={(next) =>
          setText('microtopType', next, FS882_ACCESS_TEXT_LIMITS.microtopType, 'Microtopography Type')}
      />
      <LibraryCombobox
        id="classic-microtopSize"
        dataColumn="SurfaceTopographySize"
        ariaLabel="Microtopography size"
        placeholder="Size"
        value={ctrl.draft.microtopSize ?? ''}
        options={microtopSizeOptions}
        disabled={fieldDisabled('microtopSize')}
        ariaInvalid={Boolean(ctrl.headerValidation.microtopSize)}
        compact={true}
        showUnmatchedHint={true}
        onValueChange={(next) =>
          setText('microtopSize', next, FS882_ACCESS_TEXT_LIMITS.microtopSize, 'Microtopography Size')}
      />
    </div>
    {#if ctrl.headerValidation.microtopType || ctrl.headerValidation.microtopSize}<p
        class="classic-field-error"
        role="alert"
      >
        {ctrl.headerValidation.microtopType ?? ctrl.headerValidation.microtopSize}
      </p>{/if}
  </div>
  <div
    class="classic-cell"
    class:is-draft={isFieldDraft('exposure1') || isFieldDraft('exposure2')}
    class:is-error={Boolean(ctrl.headerValidation.exposure1 || ctrl.headerValidation.exposure2)}
    style="grid-column: span 3;"
  >
    <label class="classic-label" for="classic-exposure1">Exposure (1 / 2)</label>
    <div class="flex gap-1">
      <LibraryCombobox
        id="classic-exposure1"
        dataColumn="Exposure1"
        value={ctrl.draft.exposure1 ?? ''}
        options={exposureOptions}
        disabled={fieldDisabled('exposure1')}
        ariaInvalid={Boolean(ctrl.headerValidation.exposure1)}
        compact={true}
        showUnmatchedHint={true}
        onValueChange={(next) => setText('exposure1', next, FS882_ACCESS_TEXT_LIMITS.exposure1, 'Exposure 1')}
      />
      <LibraryCombobox
        id="classic-exposure2"
        dataColumn="Exposure2"
        ariaLabel="Exposure 2"
        value={ctrl.draft.exposure2 ?? ''}
        options={exposureOptions}
        disabled={fieldDisabled('exposure2')}
        ariaInvalid={Boolean(ctrl.headerValidation.exposure2)}
        compact={true}
        showUnmatchedHint={true}
        onValueChange={(next) => setText('exposure2', next, FS882_ACCESS_TEXT_LIMITS.exposure2, 'Exposure 2')}
      />
    </div>
    {#if ctrl.headerValidation.exposure1 || ctrl.headerValidation.exposure2}<p class="classic-field-error" role="alert">
        {ctrl.headerValidation.exposure1 ?? ctrl.headerValidation.exposure2}
      </p>{/if}
  </div>
  <div
    class="classic-cell"
    class:is-draft={isFieldDraft('siteDisturbance1') ||
      isFieldDraft('siteDisturbance2') ||
      isFieldDraft('siteDisturbance3')}
    class:is-error={Boolean(
      ctrl.headerValidation.siteDisturbance1 ||
      ctrl.headerValidation.siteDisturbance2 ||
      ctrl.headerValidation.siteDisturbance3
    )}
    style="grid-column: span 5;"
  >
    <label class="classic-label" for="classic-siteDisturbance1">Site Disturbance (1 / 2 / 3)</label>
    <div class="flex gap-1">
      <LibraryCombobox
        id="classic-siteDisturbance1"
        dataColumn="SiteDisturbance1"
        value={ctrl.draft.siteDisturbance1 ?? ''}
        options={disturbanceOptions}
        disabled={fieldDisabled('siteDisturbance1')}
        ariaInvalid={Boolean(ctrl.headerValidation.siteDisturbance1)}
        compact={true}
        showUnmatchedHint={true}
        onValueChange={(next) =>
          setText('siteDisturbance1', next, FS882_ACCESS_TEXT_LIMITS.siteDisturbance1, 'Site Disturbance 1')}
      />
      <LibraryCombobox
        id="classic-siteDisturbance2"
        dataColumn="SiteDisturbance2"
        ariaLabel="Site Disturbance 2"
        value={ctrl.draft.siteDisturbance2 ?? ''}
        options={disturbanceOptions}
        disabled={fieldDisabled('siteDisturbance2')}
        ariaInvalid={Boolean(ctrl.headerValidation.siteDisturbance2)}
        compact={true}
        showUnmatchedHint={true}
        onValueChange={(next) =>
          setText('siteDisturbance2', next, FS882_ACCESS_TEXT_LIMITS.siteDisturbance2, 'Site Disturbance 2')}
      />
      <LibraryCombobox
        id="classic-siteDisturbance3"
        dataColumn="SiteDisturbance3"
        ariaLabel="Site Disturbance 3"
        value={ctrl.draft.siteDisturbance3 ?? ''}
        options={disturbanceOptions}
        disabled={fieldDisabled('siteDisturbance3')}
        ariaInvalid={Boolean(ctrl.headerValidation.siteDisturbance3)}
        compact={true}
        showUnmatchedHint={true}
        onValueChange={(next) =>
          setText('siteDisturbance3', next, FS882_ACCESS_TEXT_LIMITS.siteDisturbance3, 'Site Disturbance 3')}
      />
    </div>
    {#if ctrl.headerValidation.siteDisturbance1 || ctrl.headerValidation.siteDisturbance2 || ctrl.headerValidation.siteDisturbance3}
      <p class="classic-field-error" role="alert">
        {ctrl.headerValidation.siteDisturbance1 ??
          ctrl.headerValidation.siteDisturbance2 ??
          ctrl.headerValidation.siteDisturbance3}
      </p>
    {/if}
  </div>
  <div
    class="classic-cell"
    class:is-draft={isFieldDraft('sitePlotQuality') ||
      isFieldDraft('vegPlotQuality') ||
      isFieldDraft('soilPlotQuality')}
    class:is-error={Boolean(
      ctrl.headerValidation.sitePlotQuality ||
      ctrl.headerValidation.vegPlotQuality ||
      ctrl.headerValidation.soilPlotQuality
    )}
    style="grid-column: span 4;"
  >
    <label class="classic-label" for="classic-sitePlotQuality">Plot Quality (Site / Veg / Soil)</label>
    <div class="flex gap-1">
      <LibraryCombobox
        id="classic-sitePlotQuality"
        dataColumn="SitePlotQuality"
        placeholder="Site"
        value={ctrl.draft.sitePlotQuality ?? ''}
        options={qualityOptions}
        disabled={fieldDisabled('sitePlotQuality')}
        ariaInvalid={Boolean(ctrl.headerValidation.sitePlotQuality)}
        compact={true}
        showUnmatchedHint={true}
        onValueChange={(next) =>
          setText('sitePlotQuality', next, FS882_ACCESS_TEXT_LIMITS.sitePlotQuality, 'Site Plot Quality')}
      />
      <LibraryCombobox
        id="classic-vegPlotQuality"
        dataColumn="VegPlotQuality"
        ariaLabel="Veg Plot Quality"
        placeholder="Veg"
        value={ctrl.draft.vegPlotQuality ?? ''}
        options={qualityOptions}
        disabled={fieldDisabled('vegPlotQuality')}
        ariaInvalid={Boolean(ctrl.headerValidation.vegPlotQuality)}
        compact={true}
        showUnmatchedHint={true}
        onValueChange={(next) =>
          setText('vegPlotQuality', next, FS882_ACCESS_TEXT_LIMITS.vegPlotQuality, 'Veg Plot Quality')}
      />
      <LibraryCombobox
        id="classic-soilPlotQuality"
        dataColumn="SoilPlotQuality"
        ariaLabel="Soil Plot Quality"
        placeholder="Soil"
        value={ctrl.draft.soilPlotQuality ?? ''}
        options={qualityOptions}
        disabled={fieldDisabled('soilPlotQuality')}
        ariaInvalid={Boolean(ctrl.headerValidation.soilPlotQuality)}
        compact={true}
        showUnmatchedHint={true}
        onValueChange={(next) =>
          setText('soilPlotQuality', next, FS882_ACCESS_TEXT_LIMITS.soilPlotQuality, 'Soil Plot Quality')}
      />
    </div>
    {#if ctrl.headerValidation.sitePlotQuality || ctrl.headerValidation.vegPlotQuality || ctrl.headerValidation.soilPlotQuality}
      <p class="classic-field-error" role="alert">
        {ctrl.headerValidation.sitePlotQuality ??
          ctrl.headerValidation.vegPlotQuality ??
          ctrl.headerValidation.soilPlotQuality}
      </p>
    {/if}
  </div>

  {@render extendedArcticFields?.()}
</div>
