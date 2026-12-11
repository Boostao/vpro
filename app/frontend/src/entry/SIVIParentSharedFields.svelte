<script lang="ts">
  import { metadataCellText } from '../admin/projectMetadataEditor';
  import CoordinateHelper from './CoordinateHelper.svelte';
  import {
    siviParentSharedFieldsFor,
    siviParentSharedCell,
    siviParentSharedDirty,
    type SIVIParentSharedColumn,
    type SIVIParentSharedInput,
    type SIVIParentSharedView,
  } from './siviParentSharedSession';

  let {
    view,
    disabled = true,
    canSave = false,
    initialViewMode = 'card',
    onstage,
    onoperation,
    oncancel,
    onreferences,
    extendedShrubs = false,
    onExtendedShrubsChange,
    snowCoverRegime,
    activeLayerDepth,
    snowCoverRegimeDisabled = false,
    activeLayerDepthDisabled = false,
    snowCoverRegimeError = null,
    activeLayerDepthError = null,
    onSnowCoverRegimeChange,
    onActiveLayerDepthChange,
  }: {
    view: SIVIParentSharedView;
    disabled?: boolean;
    canSave?: boolean;
    initialViewMode?: 'card' | 'table';
    onstage: (column: SIVIParentSharedColumn, input: SIVIParentSharedInput) => void;
    onoperation: (operation: 'load' | 'save' | 'undo' | 'retain' | 'prune') => void;
    oncancel: () => void;
    onreferences?: () => void;
    extendedShrubs?: boolean;
    onExtendedShrubsChange?: (enabled: boolean) => void;
    snowCoverRegime?: string;
    activeLayerDepth?: string;
    snowCoverRegimeDisabled?: boolean;
    activeLayerDepthDisabled?: boolean;
    snowCoverRegimeError?: string | null;
    activeLayerDepthError?: string | null;
    onSnowCoverRegimeChange?: (value: string) => void;
    onActiveLayerDepthChange?: (value: string) => void;
  } = $props();

  let userViewMode = $state<'card' | 'table' | null>(null);
  const viewMode = $derived(userViewMode ?? initialViewMode);

  function projectedEnvCellText(column: string): string {
    if (!view.original?.Rows[0]?.Env) return '';
    const index = view.original.EnvColumns.findIndex((col) => col.name.toLowerCase() === column.toLowerCase());
    if (index < 0) return '';
    const cell = view.original.Rows[0].Env.cells[index];
    return !cell || cell.storage === 'null' ? '' : metadataCellText(cell);
  }
  const displayedSnowCoverRegime = $derived(snowCoverRegime ?? projectedEnvCellText('SnowCoverregime'));
  const displayedActiveLayerDepth = $derived(activeLayerDepth ?? projectedEnvCellText('ActiveLayerDepth'));

  let coordHelperOpen = $state(false);
  const groups = [
    { label: 'Plot & survey', scope: 'plot' },
    { label: 'Site description', scope: 'site' },
    { label: 'Topography & stand', scope: 'topography' },
    { label: 'TERRAIN', scope: 'terrain' },
    { label: 'SOIL', scope: 'soils' },
    { label: 'Vegetation', scope: 'veg' },
    { label: 'Notes', scope: 'notes' },
  ];
  const dirty = $derived(siviParentSharedDirty(view.drafts));
  const fields = $derived(siviParentSharedFieldsFor(Boolean(view.referencesEnabled)));
</script>

<section
  class="classic-card sivi-card-shell space-y-3"
  aria-label="SIVI shared-field editor"
  data-sivi-shared-panel
  data-sivi-shared-layout={viewMode}
>
  <header class="classic-card-masthead">
    <div class="min-w-0">
      <div class="classic-card-kicker">FS1333 Site Visit · Field Card Entry</div>
      <h3 class="classic-card-title m-0">SIVI / FS1333 shared fields</h3>
    </div>
    <div class="classic-card-badges">
      {#if view.original}
        <span class="classic-card-stamp">PLOT {view.original.Plot}</span>
      {/if}
      {#if dirty}
        <span class="classic-card-stamp classic-card-stamp-draft">UNSAVED</span>
      {/if}
      <div class="sivi-view-toggle" role="group" aria-label="SIVI shared layout view">
        <button
          type="button"
          class="classic-mini-btn"
          class:classic-mini-btn-primary={viewMode === 'card'}
          data-sivi-shared-view-mode="card"
          aria-pressed={viewMode === 'card'}
          onclick={() => {
            userViewMode = 'card';
          }}
        >
          Field Card
        </button>
        <button
          type="button"
          class="classic-mini-btn"
          class:classic-mini-btn-primary={viewMode === 'table'}
          data-sivi-shared-view-mode="table"
          aria-pressed={viewMode === 'table'}
          onclick={() => {
            userViewMode = 'table';
          }}
        >
          Compact Table
        </button>
      </div>
      {#if onExtendedShrubsChange}
        <label class="classic-check-label">
          <input
            type="checkbox"
            data-sivi-extended-shrubs
            checked={extendedShrubs}
            disabled={view.busy}
            onchange={(event) => onExtendedShrubsChange(event.currentTarget.checked)}
          />
          Show extended shrub layers
        </label>
      {/if}
    </div>
  </header>
  {#if extendedShrubs}
    <p class="text-xs text-vpro-ink-secondary" data-sivi-extended-summary>
      Extended shrub cover columns (Cover5a–Cover5c only; height fields remain disabled) and Arctic site fields
      (SnowCoverregime, ActiveLayerDepth) are active.
    </p>
    <fieldset class="classic-block p-2" data-sivi-arctic-fields>
      <legend class="px-1 text-xs font-bold uppercase tracking-wide">Arctic / extended site fields</legend>
      <div class="grid grid-cols-1 gap-3 sm:grid-cols-2">
        <div class="min-w-0 space-y-1">
          <label for="sivi-arctic-SnowCoverregime" class="classic-label">Snow cover regime</label>
          <input
            id="sivi-arctic-SnowCoverregime"
            data-column="SnowCoverregime"
            type="text"
            class="classic-input"
            value={displayedSnowCoverRegime}
            disabled={snowCoverRegimeDisabled || view.busy || view.blocked || !onSnowCoverRegimeChange}
            aria-invalid={snowCoverRegimeError ? 'true' : undefined}
            oninput={(event) => onSnowCoverRegimeChange?.(event.currentTarget.value)}
          />
          {#if snowCoverRegimeError}<p role="alert" class="classic-field-error">{snowCoverRegimeError}</p>{/if}
        </div>
        <div class="min-w-0 space-y-1">
          <label for="sivi-arctic-ActiveLayerDepth" class="classic-label">Active layer depth (cm)</label>
          <input
            id="sivi-arctic-ActiveLayerDepth"
            data-column="ActiveLayerDepth"
            type="text"
            inputmode="decimal"
            class="classic-input classic-mono"
            value={displayedActiveLayerDepth}
            disabled={activeLayerDepthDisabled || view.busy || view.blocked || !onActiveLayerDepthChange}
            aria-invalid={activeLayerDepthError ? 'true' : undefined}
            oninput={(event) => onActiveLayerDepthChange?.(event.currentTarget.value)}
          />
          {#if activeLayerDepthError}<p role="alert" class="classic-field-error">{activeLayerDepthError}</p>{/if}
        </div>
      </div>
    </fieldset>
  {/if}
  {#if view.error}<p role="alert" class="text-sm text-red-700">{view.error}</p>{/if}
  {#if view.referenceError}<p role="alert" data-sivi-reference-error>{view.referenceError}</p>{/if}
  {#if view.blocked}<p role="alert">
      Commit outcome or refresh is unresolved. Undo / reload before continuing; never replay Save.
    </p>{/if}
  {#if view.busy}<p role="status">Shared-field operation: {view.operation}...</p>{/if}
  <div class="sivi-toolbar-strip">
    <button
      type="button"
      class="classic-mini-btn"
      disabled={disabled || view.busy || view.blocked || dirty}
      onclick={() => onoperation('load')}
    >
      Load shared fields
    </button>
    <button
      type="button"
      class="classic-mini-btn classic-mini-btn-primary"
      disabled={disabled || !canSave || view.busy || view.blocked}
      onclick={() => onoperation('save')}
    >
      Save shared fields
    </button>
    <button type="button" class="classic-mini-btn" disabled={view.busy} onclick={() => onoperation('undo')}>
      Undo / reload
    </button>
    {#if view.historyId}
      <button
        type="button"
        class="classic-mini-btn"
        disabled={disabled || !canSave || view.busy || view.blocked || dirty}
        onclick={() => onoperation('retain')}
      >
        Restore (retain audits)
      </button>
      <button
        type="button"
        class="classic-mini-btn"
        disabled={disabled || !canSave || view.busy || view.blocked || dirty}
        onclick={() => onoperation('prune')}
      >
        Restore (prune audits)
      </button>
    {/if}
    {#if view.busy && view.operation === 'read'}<button type="button" class="classic-mini-btn" onclick={oncancel}>
        Cancel shared read
      </button>{/if}
    {#if fields.length > 32 && onreferences}
      <button
        type="button"
        class="classic-mini-btn"
        disabled={disabled || view.busy || view.blocked || !view.original}
        onclick={onreferences}
      >
        Reload reference choices
      </button>
    {/if}
  </div>
  {#if view.original}
    {#each groups.filter((group) => fields.some((field) => field.policy.scope === group.scope)) as group, groupIdx}
      {@const groupFields = fields.filter((field) => field.policy.scope === group.scope)}
      <section aria-label={group.label} class="classic-block">
        <div class="classic-block-header">
          <h4 class="m-0 text-inherit font-bold">{groupIdx + 1}. {group.label}</h4>
          <span class="classic-hint">{groupFields.length} fields</span>
        </div>
        {#if viewMode === 'table'}
          <div class="classic-table-wrap">
            <table class="classic-table" data-sivi-shared-table={group.scope}>
              <thead>
                <tr>
                  <th style="width: 24%;">Field</th>
                  <th style="width: 48%;">Value</th>
                  <th style="width: 28%;">Actions · Storage</th>
                </tr>
              </thead>
              <tbody>
                {#each groupFields as field (field.column)}
                  {@const original = siviParentSharedCell(view.original, field.column)}
                  {@const draft = view.drafts[field.column]}
                  {@const value = draft?.value ?? original}
                  {@const raw =
                    draft?.input.kind === 'text'
                      ? draft.input.raw
                      : value.storage === 'null'
                        ? ''
                        : metadataCellText(value)}
                  {@const id = `sivi-shared-${field.column}`}
                  {@const reference = view.references?.fields.find((row) => row.column === field.column)}
                  <tr
                    class:is-draft={Boolean(draft)}
                    data-sivi-shared-field={field.column}
                    data-source-control={field.controlId}
                  >
                    <th scope="row">
                      <label for={id} class="font-semibold">{field.label}</label>
                    </th>
                    <td>
                      {#if field.policy.kind === 'memo'}
                        <textarea
                          {id}
                          rows="2"
                          class="classic-textarea"
                          value={raw}
                          disabled={disabled || view.busy || view.blocked}
                          aria-invalid={Boolean(draft?.error)}
                          aria-describedby={draft?.error ? `${id}-error` : undefined}
                          oninput={(event) => onstage(field.column, { kind: 'text', raw: event.currentTarget.value })}
                        ></textarea>
                      {:else}
                        <input
                          {id}
                          type="text"
                          class="classic-input"
                          value={raw}
                          list={field.policy.kind === 'reference' ? `${id}-options` : undefined}
                          disabled={disabled || view.busy || view.blocked}
                          aria-invalid={Boolean(draft?.error)}
                          aria-describedby={draft?.error ? `${id}-error` : undefined}
                          oninput={(event) => onstage(field.column, { kind: 'text', raw: event.currentTarget.value })}
                        />
                      {/if}
                      {#if field.policy.kind === 'reference'}
                        <datalist id={`${id}-options`}>
                          {#each reference?.available ? reference.choices.filter((row) => row.selectable && row.code !== null) : [] as choice}
                            <option value={choice.code ?? ''} data-reference-row={choice.rowId}>
                              {choice.description ?? '(NULL description)'}
                            </option>
                          {/each}
                        </datalist>
                        {#if reference && !reference.available}
                          <p role="status" class="m-0 mt-1 text-xs text-amber-800" data-sivi-reference-unavailable>
                            {reference.diagnostic}
                          </p>
                        {/if}
                        {#if view.advisories?.[field.column]}
                          <p
                            role="status"
                            class="m-0 mt-1 text-xs text-vpro-ink-secondary"
                            data-sivi-reference-advisory={field.column}
                          >
                            {view.advisories[field.column]}
                          </p>
                        {/if}
                      {/if}
                      {#if field.column === 'Latitude' && coordHelperOpen}
                        <div class="mt-1.5">
                          <CoordinateHelper
                            idPrefix="sivi"
                            variant="sivi"
                            disabled={disabled || view.busy || view.blocked}
                            onApplyUTM={(projected) => {
                              onstage('Latitude', { kind: 'text', raw: String(projected.latitude) });
                              onstage('Longitude', { kind: 'text', raw: String(projected.longitude) });
                            }}
                            onApplyAxis={(axis, dd) => {
                              onstage(axis === 'latitude' ? 'Latitude' : 'Longitude', {
                                kind: 'text',
                                raw: String(dd),
                              });
                            }}
                          />
                        </div>
                      {/if}
                      {#if draft?.error}<p id={`${id}-error`} role="alert" class="classic-field-error">
                          {draft.error}
                        </p>{/if}
                    </td>
                    <td>
                      <div class="flex flex-wrap items-center gap-1.5 text-[11px]">
                        <button
                          type="button"
                          class="classic-mini-btn"
                          disabled={disabled || view.busy || view.blocked}
                          onclick={() => onstage(field.column, { kind: 'clear' })}
                        >
                          Clear to NULL
                        </button>
                        <button
                          type="button"
                          class="classic-mini-btn"
                          disabled={disabled || view.busy || view.blocked}
                          onclick={() => onstage(field.column, { kind: 'original' })}
                        >
                          Retain original
                        </button>
                        {#if field.column === 'Latitude'}
                          <button
                            type="button"
                            class="classic-mini-btn"
                            data-sivi-coord-toggle
                            onclick={() => {
                              coordHelperOpen = !coordHelperOpen;
                            }}
                          >
                            {coordHelperOpen ? 'Close DD/DM/DMS/UTM' : 'Coordinate Modes (DM/DMS/UTM)'}
                          </button>
                        {/if}
                        <span class="sivi-cell-meta" data-storage={value.storage}>
                          {value.storage === 'text' && value.text === '' ? 'empty text' : value.storage}
                        </span>
                      </div>
                    </td>
                  </tr>
                {/each}
              </tbody>
            </table>
          </div>
        {:else}
          <div class="sivi-shared-card-grid grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-3">
            {#each groupFields as field (field.column)}
              {@const original = siviParentSharedCell(view.original, field.column)}
              {@const draft = view.drafts[field.column]}
              {@const value = draft?.value ?? original}
              {@const raw =
                draft?.input.kind === 'text'
                  ? draft.input.raw
                  : value.storage === 'null'
                    ? ''
                    : metadataCellText(value)}
              {@const id = `sivi-shared-${field.column}`}
              {@const reference = view.references?.fields.find((row) => row.column === field.column)}
              <div
                class="sivi-card-cell"
                class:is-wide={field.policy.kind === 'memo'}
                class:is-draft={Boolean(draft)}
                class:is-error={Boolean(draft?.error)}
                data-sivi-shared-field={field.column}
                data-source-control={field.controlId}
              >
                <label for={id} class="classic-label">
                  <span>{field.label}</span>
                  <span class="sivi-cell-meta" data-storage={value.storage}>
                    {value.storage === 'text' && value.text === '' ? 'empty text' : value.storage}
                  </span>
                </label>
                {#if field.policy.kind === 'memo'}
                  <textarea
                    {id}
                    rows="3"
                    class="classic-textarea"
                    value={raw}
                    disabled={disabled || view.busy || view.blocked}
                    aria-invalid={Boolean(draft?.error)}
                    aria-describedby={draft?.error ? `${id}-error` : undefined}
                    oninput={(event) => onstage(field.column, { kind: 'text', raw: event.currentTarget.value })}
                  ></textarea>
                {:else}
                  <input
                    {id}
                    type="text"
                    class="classic-input"
                    value={raw}
                    list={field.policy.kind === 'reference' ? `${id}-options` : undefined}
                    disabled={disabled || view.busy || view.blocked}
                    aria-invalid={Boolean(draft?.error)}
                    aria-describedby={draft?.error ? `${id}-error` : undefined}
                    oninput={(event) => onstage(field.column, { kind: 'text', raw: event.currentTarget.value })}
                  />
                {/if}
                {#if field.policy.kind === 'reference'}
                  <datalist id={`${id}-options`}>
                    {#each reference?.available ? reference.choices.filter((row) => row.selectable && row.code !== null) : [] as choice}
                      <option value={choice.code ?? ''} data-reference-row={choice.rowId}>
                        {choice.description ?? '(NULL description)'}
                      </option>
                    {/each}
                  </datalist>
                  {#if reference && !reference.available}
                    <p role="status" class="m-0 text-xs text-amber-800" data-sivi-reference-unavailable>
                      {reference.diagnostic}
                    </p>
                  {/if}
                  {#if view.advisories?.[field.column]}
                    <p
                      role="status"
                      class="m-0 text-xs text-vpro-ink-secondary"
                      data-sivi-reference-advisory={field.column}
                    >
                      {view.advisories[field.column]}
                    </p>
                  {/if}
                {/if}
                <div class="flex flex-wrap gap-1.5 pt-0.5 text-[11px]">
                  <button
                    type="button"
                    class="classic-mini-btn"
                    disabled={disabled || view.busy || view.blocked}
                    onclick={() => onstage(field.column, { kind: 'clear' })}
                  >
                    Clear to NULL
                  </button>
                  <button
                    type="button"
                    class="classic-mini-btn"
                    disabled={disabled || view.busy || view.blocked}
                    onclick={() => onstage(field.column, { kind: 'original' })}
                  >
                    Retain original
                  </button>
                  {#if field.column === 'Latitude'}
                    <button
                      type="button"
                      class="classic-mini-btn"
                      data-sivi-coord-toggle
                      onclick={() => {
                        coordHelperOpen = !coordHelperOpen;
                      }}
                    >
                      {coordHelperOpen ? 'Close DD/DM/DMS/UTM' : 'Coordinate Modes (DM/DMS/UTM)'}
                    </button>
                  {/if}
                </div>
                {#if field.column === 'Latitude' && coordHelperOpen}
                  <CoordinateHelper
                    idPrefix="sivi"
                    variant="sivi"
                    disabled={disabled || view.busy || view.blocked}
                    onApplyUTM={(projected) => {
                      onstage('Latitude', { kind: 'text', raw: String(projected.latitude) });
                      onstage('Longitude', { kind: 'text', raw: String(projected.longitude) });
                    }}
                    onApplyAxis={(axis, dd) => {
                      onstage(axis === 'latitude' ? 'Latitude' : 'Longitude', { kind: 'text', raw: String(dd) });
                    }}
                  />
                {/if}
                {#if draft?.error}<p id={`${id}-error`} role="alert" class="classic-field-error">{draft.error}</p>{/if}
              </div>
            {/each}
          </div>
        {/if}
      </section>
    {/each}
  {/if}
  <p class="text-xs text-vpro-ink-secondary">
    {fields.length} source-bound fields reuse storage validation and owned audited transactions. Explicit Save, Undo and restoration
    are desktop safety adaptations, not SIVI parent-event parity. ProjectID, source actions and XL callbacks are not part
    of this editor.
  </p>
  <p class="text-xs text-vpro-ink-secondary">
    Latitude and longitude use signed decimal degrees with changed-value limits of +/-90 and +/-180: a desktop safety
    adaptation. Source Fixed/six-decimal formatting is presentation evidence; editable and stored precision is not
    rounded. Yr. is an Admin integer, not a date or metadata update. Stand Age does not change Est./Meas. options.
  </p>
  <p class="text-xs text-vpro-ink-secondary">
    Date uses exact YYYY-MM-DD HH:MM:SS with an optional 1-9 digit fraction, years 0100-9999, and explicit NULL. This
    desktop wall-clock entry adaptation shows the full stored timestamp rather than source Medium Date formatting hiding
    time/precision. No timezone conversion, localized coercion, date-only completion, trimming or precision
    normalization is applied.
  </p>
  {#if fields.length > 32}
    <p class="text-xs text-vpro-ink-secondary">
      Reference suggestions preserve duplicate definitions. Only Exposure 1/2, Soil Drainage and Successional Status
      require exact listed Items; other reference fields retain physically valid free entry without acknowledgement.
      Changing BGC refreshes SubZone suggestions without clearing SubZone or changing Site Unit. Configured imported
      VLists ownership is not frozen DAO provenance.
    </p>
  {/if}
</section>
