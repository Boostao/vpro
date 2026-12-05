<script lang="ts">
  import type { Snippet } from 'svelte';
  import type { FS882Header } from '../../bindings/github.com/boostao/vpro/app';
  import type { FS882Controller } from './fs882FormController.svelte';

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

  const STRUCTURAL_STAGE_OPTIONS = [
    ['1', '1 — Non-vegetated / Sparse'],
    ['1a', '1a — Sparse'],
    ['1b', '1b — Bryoid'],
    ['1c', '1c — Lichen'],
    ['2', '2 — Herb'],
    ['2a', '2a — Forb-dominated'],
    ['2b', '2b — Graminoid-dominated'],
    ['2c', '2c — Aquatic'],
    ['2d', '2d — Dwarf shrub'],
    ['3', '3 — Shrub / Stunted trees'],
    ['3a', '3a — Low shrub (< 2 m)'],
    ['3b', '3b — Tall shrub (2–10 m)'],
    ['3c', '3c — Short stunted trees'],
    ['3d', '3d — Tall stunted trees'],
    ['4', '4 — Pole / Sapling'],
    ['5', '5 — Young Forest'],
    ['6', '6 — Mature Forest'],
    ['7', '7 — Old Forest'],
    ['7a', '7a — Old Forest (even/multi)'],
    ['7b', '7b — Very Old Forest'],
  ] as const;

  const SUCCESSIONAL_STATUS_OPTIONS = [
    ['NV', 'NV — Non-vegetated'],
    ['PS', 'PS — Pioneer seral'],
    ['YS', 'YS — Young seral'],
    ['MS', 'MS — Maturing seral'],
    ['OS', 'OS — Overmature seral'],
    ['YC', 'YC — Young climax'],
    ['MC', 'MC — Maturing climax'],
    ['OC', 'OC — Old climax'],
    ['DC', 'DC — Disclimax'],
  ] as const;
</script>

<!-- Section 4: Topography, Stand, Disturbance & Quality -->
<section class="classic-block">
  <div class="classic-block-header">
    <span>4. Topography, Stand Structure, Disturbance &amp; Plot Quality</span>
  </div>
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
        inputmode="decimal"
        class="classic-input classic-mono classic-num"
        value={numDisplay('elevation')}
        disabled={fieldDisabled('elevation')}
        oninput={(e) => setNumber('elevation', e.currentTarget.value, 'Elevation')}
      />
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
        oninput={(e) => setNumber('slope', e.currentTarget.value, 'Slope', { min: 0 })}
      />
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
        inputmode="decimal"
        class="classic-input classic-mono classic-num"
        value={numDisplay('aspect')}
        disabled={fieldDisabled('aspect')}
        oninput={(e) => setNumber('aspect', e.currentTarget.value, 'Aspect', { min: 0, max: 999 })}
      />
    </div>
    <div class="classic-cell" class:is-draft={isFieldDraft('mesoSlopePos')} style="grid-column: span 3;">
      <label class="classic-label" for="classic-mesoSlopePos">Meso Slope Position</label>
      {#if ctrl.children.lists.mesoSlopePos.length > 0}
        <select
          id="classic-mesoSlopePos"
          data-column="MesoSlopePosition"
          class="classic-select classic-mono"
          value={ctrl.draft.mesoSlopePos ?? ''}
          disabled={fieldDisabled('mesoSlopePos')}
          onchange={(e) => setText('mesoSlopePos', e.currentTarget.value, 10, 'Meso Slope Position')}
        >
          <option value=""></option>
          {#each ctrl.children.lists.mesoSlopePos as opt (opt.item)}
            <option value={opt.item}>{opt.item}{opt.itemDescription ? ` — ${opt.itemDescription}` : ''}</option>
          {/each}
        </select>
      {:else}
        <input
          id="classic-mesoSlopePos"
          data-column="MesoSlopePosition"
          type="text"
          class="classic-input classic-mono"
          value={ctrl.draft.mesoSlopePos ?? ''}
          disabled={fieldDisabled('mesoSlopePos')}
          oninput={(e) => setText('mesoSlopePos', e.currentTarget.value, 10, 'Meso Slope Position')}
        />
      {/if}
    </div>
    <div class="classic-cell" class:is-draft={isFieldDraft('surfaceShape')} style="grid-column: span 3;">
      <label class="classic-label" for="classic-surfaceShape">Surface Shape</label>
      {#if ctrl.children.lists.surfaceShape.length > 0}
        <select
          id="classic-surfaceShape"
          data-column="SurfaceShape"
          class="classic-select classic-mono"
          value={ctrl.draft.surfaceShape ?? ''}
          disabled={fieldDisabled('surfaceShape')}
          onchange={(e) => setText('surfaceShape', e.currentTarget.value, 10, 'Surface Shape')}
        >
          <option value=""></option>
          {#each ctrl.children.lists.surfaceShape as opt (opt.item)}
            <option value={opt.item}>{opt.item}{opt.itemDescription ? ` — ${opt.itemDescription}` : ''}</option>
          {/each}
        </select>
      {:else}
        <input
          id="classic-surfaceShape"
          data-column="SurfaceShape"
          type="text"
          class="classic-input classic-mono"
          value={ctrl.draft.surfaceShape ?? ''}
          disabled={fieldDisabled('surfaceShape')}
          oninput={(e) => setText('surfaceShape', e.currentTarget.value, 10, 'Surface Shape')}
        />
      {/if}
    </div>
    <div class="classic-cell" class:is-draft={isFieldDraft('structuralStage')} style="grid-column: span 4;">
      <label class="classic-label" for="classic-structuralStage">Structural Stage</label>
      <select
        id="classic-structuralStage"
        data-column="StructuralStage"
        class="classic-select"
        value={ctrl.draft.structuralStage ?? ''}
        disabled={fieldDisabled('structuralStage')}
        onchange={(e) => setText('structuralStage', e.currentTarget.value, 5, 'Structural Stage')}
      >
        <option value=""></option>
        {#each STRUCTURAL_STAGE_OPTIONS as [code, desc] (code)}
          <option value={code}>{desc}</option>
        {/each}
      </select>
    </div>
    <div class="classic-cell" class:is-draft={isFieldDraft('successional')} style="grid-column: span 4;">
      <label class="classic-label" for="classic-successional">Successional Status</label>
      <select
        id="classic-successional"
        data-column="SuccessionalStatus"
        class="classic-select"
        value={ctrl.draft.successional ?? ''}
        disabled={fieldDisabled('successional')}
        onchange={(e) => setText('successional', e.currentTarget.value, 5, 'Successional Status')}
      >
        <option value=""></option>
        {#each SUCCESSIONAL_STATUS_OPTIONS as [code, desc] (code)}
          <option value={code}>{desc}</option>
        {/each}
      </select>
    </div>
    <div class="classic-cell" class:is-draft={isFieldDraft('standAge')} style="grid-column: span 2;">
      <label class="classic-label" for="classic-standAge">Stand Age (yr)</label>
      <input
        id="classic-standAge"
        data-column="StandAge"
        type="text"
        inputmode="numeric"
        class="classic-input classic-mono classic-num"
        value={numDisplay('standAge')}
        disabled={fieldDisabled('standAge')}
        oninput={(e) => setNumber('standAge', e.currentTarget.value, 'Stand Age', { integer: true, min: 0 })}
      />
    </div>
    <div class="classic-cell" class:is-draft={isFieldDraft('microtopType')} style="grid-column: span 2;">
      <label class="classic-label" for="classic-microtopType">Microtop. Type/Size</label>
      <div class="flex gap-1">
        <input
          id="classic-microtopType"
          data-column="SurfaceTopographyType"
          type="text"
          placeholder="Type"
          class="classic-input classic-mono"
          value={ctrl.draft.microtopType ?? ''}
          disabled={fieldDisabled('microtopType')}
          oninput={(e) => setText('microtopType', e.currentTarget.value, 5, 'Microtopography Type')}
        />
        <input
          id="classic-microtopSize"
          data-column="SurfaceTopographySize"
          aria-label="Microtopography size"
          type="text"
          placeholder="Size"
          class="classic-input classic-mono"
          value={ctrl.draft.microtopSize ?? ''}
          disabled={fieldDisabled('microtopSize')}
          oninput={(e) => setText('microtopSize', e.currentTarget.value, 5, 'Microtopography Size')}
        />
      </div>
    </div>
    <div
      class="classic-cell"
      class:is-draft={isFieldDraft('exposure1') || isFieldDraft('exposure2')}
      style="grid-column: span 3;"
    >
      <label class="classic-label" for="classic-exposure1">Exposure (1 / 2)</label>
      <div class="flex gap-1">
        <input
          id="classic-exposure1"
          data-column="Exposure1"
          type="text"
          class="classic-input classic-mono"
          value={ctrl.draft.exposure1 ?? ''}
          disabled={fieldDisabled('exposure1')}
          oninput={(e) => setText('exposure1', e.currentTarget.value, 5, 'Exposure 1')}
        />
        <input
          id="classic-exposure2"
          data-column="Exposure2"
          aria-label="Exposure 2"
          type="text"
          class="classic-input classic-mono"
          value={ctrl.draft.exposure2 ?? ''}
          disabled={fieldDisabled('exposure2')}
          oninput={(e) => setText('exposure2', e.currentTarget.value, 5, 'Exposure 2')}
        />
      </div>
    </div>
    <div
      class="classic-cell"
      class:is-draft={isFieldDraft('siteDisturbance1') ||
        isFieldDraft('siteDisturbance2') ||
        isFieldDraft('siteDisturbance3')}
      style="grid-column: span 4;"
    >
      <label class="classic-label" for="classic-siteDisturbance1">Site Disturbance (1 / 2 / 3)</label>
      <div class="flex gap-1">
        <input
          id="classic-siteDisturbance1"
          data-column="SiteDisturbance1"
          type="text"
          class="classic-input classic-mono"
          value={ctrl.draft.siteDisturbance1 ?? ''}
          disabled={fieldDisabled('siteDisturbance1')}
          oninput={(e) => setText('siteDisturbance1', e.currentTarget.value, 10, 'Site Disturbance 1')}
        />
        <input
          id="classic-siteDisturbance2"
          data-column="SiteDisturbance2"
          aria-label="Site Disturbance 2"
          type="text"
          class="classic-input classic-mono"
          value={ctrl.draft.siteDisturbance2 ?? ''}
          disabled={fieldDisabled('siteDisturbance2')}
          oninput={(e) => setText('siteDisturbance2', e.currentTarget.value, 10, 'Site Disturbance 2')}
        />
        <input
          id="classic-siteDisturbance3"
          data-column="SiteDisturbance3"
          aria-label="Site Disturbance 3"
          type="text"
          class="classic-input classic-mono"
          value={ctrl.draft.siteDisturbance3 ?? ''}
          disabled={fieldDisabled('siteDisturbance3')}
          oninput={(e) => setText('siteDisturbance3', e.currentTarget.value, 10, 'Site Disturbance 3')}
        />
      </div>
    </div>
    <div
      class="classic-cell"
      class:is-draft={isFieldDraft('sitePlotQuality') ||
        isFieldDraft('vegPlotQuality') ||
        isFieldDraft('soilPlotQuality')}
      style="grid-column: span 5;"
    >
      <label class="classic-label" for="classic-sitePlotQuality">Plot Quality (Site / Veg / Soil)</label>
      <div class="flex gap-1">
        <input
          id="classic-sitePlotQuality"
          data-column="SitePlotQuality"
          type="text"
          placeholder="Site"
          class="classic-input classic-mono"
          value={ctrl.draft.sitePlotQuality ?? ''}
          disabled={fieldDisabled('sitePlotQuality')}
          oninput={(e) => setText('sitePlotQuality', e.currentTarget.value, 15, 'Site Plot Quality')}
        />
        <input
          id="classic-vegPlotQuality"
          data-column="VegPlotQuality"
          aria-label="Veg Plot Quality"
          type="text"
          placeholder="Veg"
          class="classic-input classic-mono"
          value={ctrl.draft.vegPlotQuality ?? ''}
          disabled={fieldDisabled('vegPlotQuality')}
          oninput={(e) => setText('vegPlotQuality', e.currentTarget.value, 15, 'Veg Plot Quality')}
        />
        <input
          id="classic-soilPlotQuality"
          data-column="SoilPlotQuality"
          aria-label="Soil Plot Quality"
          type="text"
          placeholder="Soil"
          class="classic-input classic-mono"
          value={ctrl.draft.soilPlotQuality ?? ''}
          disabled={fieldDisabled('soilPlotQuality')}
          oninput={(e) => setText('soilPlotQuality', e.currentTarget.value, 15, 'Soil Plot Quality')}
        />
      </div>
    </div>

    {@render extendedArcticFields?.()}
  </div>
</section>
