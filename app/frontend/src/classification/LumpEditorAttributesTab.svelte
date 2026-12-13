<script lang="ts">
  import { onDestroy, onMount } from 'svelte';
  import { formatError } from '../shared/readRequests';
  import { notifications } from '../shell/notificationService.svelte';
  import { IS_WEB_READONLY } from '../web/runtimeMode';
  import {
    ATTRIBUTE_LUMP_OPERATORS,
    MAX_ATTRIBUTE_LUMP_CODE_LENGTH,
    validateAttributeLumpDraft,
    type AttributeLumpApplyResult,
    type AttributeLumpOperator,
    type AttributeLumpPreview,
    type AttributeLumpRequest,
    type LumpEditorPort,
    type LumpTableSummary,
    type SpeciesAttributeFieldInfo,
    type SpeciesAttributeValueCount,
  } from './lumpEditor';

  let {
    contextId,
    busy,
    operationHeld,
    editLocked = false,
    editLockReason = '',
    port,
    projectTables,
    selectedTable,
    bumpGeneration,
    isCurrent,
    onSetBusy,
    onError,
    onNotice,
    onTableActivated,
    onChanged,
    onRefreshTables,
  }: {
    contextId: string;
    busy: boolean;
    operationHeld: boolean;
    editLocked?: boolean;
    editLockReason?: string;
    port: LumpEditorPort;
    projectTables: LumpTableSummary[];
    selectedTable: string;
    bumpGeneration: () => number;
    isCurrent: (reqGen: number, owner: string) => boolean;
    onSetBusy: (next: boolean) => void;
    onError: (msg: string) => void;
    onNotice: (msg: string) => void;
    onTableActivated: (tableName: string, dbPath: string) => void;
    onChanged: (tableName: string) => void;
    onRefreshTables: () => Promise<void>;
  } = $props();

  let fields = $state.raw<SpeciesAttributeFieldInfo[]>([]);
  let loadingFields = $state(false);
  let selectedField = $state('');
  let values = $state.raw<SpeciesAttributeValueCount[]>([]);
  let loadingValues = $state(false);

  let operator = $state<AttributeLumpOperator>('=');
  let selectedValue = $state('');
  let selectedInValues = $state<string[]>([]);
  let extraInValuesText = $state('');
  let targetLumpCode = $state('');
  let scopeToProjectSpecies = $state(true);
  let overwriteExisting = $state(false);
  let targetTable = $state('');

  let previewing = $state(false);
  let preview = $state.raw<AttributeLumpPreview | null>(null);
  let lastApplied = $state.raw<AttributeLumpApplyResult | null>(null);
  let localError = $state('');

  let fieldRequestGen = 0;
  let valueRequestGen = 0;
  let previewRequestGen = 0;
  let lastLoadedContext = '';

  const draftCheck = $derived.by(() =>
    validateAttributeLumpDraft({
      field: selectedField,
      operator,
      value: operator === 'IN' ? extraInValuesText : selectedValue,
      values: operator === 'IN' ? selectedInValues : [],
      targetLumpCode,
    })
  );

  const selectedFieldInfo = $derived.by(() => fields.find((f) => f.field === selectedField) ?? null);
  const canWrite = $derived(!IS_WEB_READONLY && !editLocked);
  const effectiveTargetTable = $derived.by(() => {
    if (targetTable && projectTables.some((t) => t.tableName === targetTable)) return targetTable;
    if (selectedTable && projectTables.some((t) => t.tableName === selectedTable)) return selectedTable;
    return projectTables[0]?.tableName ?? '';
  });
  const canApply = $derived(
    canWrite &&
      Boolean(contextId) &&
      Boolean(effectiveTargetTable) &&
      draftCheck.valid &&
      !busy &&
      !operationHeld &&
      !previewing &&
      Boolean(port.applyAttributeLump)
  );

  function cleanError(cause: unknown): string {
    return formatError(cause)
      .replace(/(?:RuntimeError|Error):\s*/gi, '')
      .trim();
  }

  function buildRequest(): AttributeLumpRequest {
    const req: AttributeLumpRequest = {
      field: selectedField.trim(),
      operator,
      targetLumpCode: draftCheck.normalizedLumpCode,
      scopeToProjectSpecies,
      overwriteExisting,
    };
    if (operator === '=' || operator === '!=' || operator === 'LIKE') {
      req.value = selectedValue.trim();
    } else if (operator === 'IN') {
      req.values = $state.snapshot(draftCheck.normalizedValues);
    }
    return req;
  }

  async function loadFields() {
    if (!contextId || !port.listSpeciesAttributeFields) return;
    const reqGen = ++fieldRequestGen;
    const owner = contextId;
    loadingFields = true;
    localError = '';
    try {
      const loaded = await port.listSpeciesAttributeFields(owner);
      if (reqGen !== fieldRequestGen || owner !== contextId) return;
      fields = loaded ?? [];
      if (fields.length > 0 && !fields.some((f) => f.field === selectedField)) {
        selectedField = fields[0].field;
      }
      if (selectedField) {
        await loadValuesForField(selectedField);
      } else {
        values = [];
      }
    } catch (cause) {
      if (reqGen === fieldRequestGen && owner === contextId) {
        localError = cleanError(cause);
      }
    } finally {
      if (reqGen === fieldRequestGen && owner === contextId) {
        loadingFields = false;
      }
    }
  }

  async function loadValuesForField(fieldName: string) {
    if (!contextId || !fieldName || !port.listSpeciesAttributeValues) {
      values = [];
      return;
    }
    const reqGen = ++valueRequestGen;
    const owner = contextId;
    loadingValues = true;
    localError = '';
    preview = null;
    try {
      const loaded = await port.listSpeciesAttributeValues(owner, fieldName);
      if (reqGen !== valueRequestGen || owner !== contextId) return;
      values = loaded ?? [];
      selectedInValues = [];
      extraInValuesText = '';
      if (operator === '=' || operator === '!=') {
        selectedValue = values[0]?.value ?? '';
      } else if (operator === 'LIKE') {
        selectedValue = '';
      }
    } catch (cause) {
      if (reqGen === valueRequestGen && owner === contextId) {
        localError = cleanError(cause);
      }
    } finally {
      if (reqGen === valueRequestGen && owner === contextId) {
        loadingValues = false;
      }
    }
  }

  async function runPreview() {
    if (!contextId || !port.previewAttributeLump) return;
    if (!draftCheck.valid) {
      localError = draftCheck.error;
      preview = null;
      return;
    }
    const reqGen = ++previewRequestGen;
    const owner = contextId;
    const req = $state.snapshot(buildRequest());
    previewing = true;
    localError = '';
    onError('');
    try {
      const result = await port.previewAttributeLump(owner, req);
      if (reqGen !== previewRequestGen || owner !== contextId) return;
      preview = result;
    } catch (cause) {
      if (reqGen === previewRequestGen && owner === contextId) {
        localError = cleanError(cause);
        preview = null;
      }
    } finally {
      if (reqGen === previewRequestGen && owner === contextId) {
        previewing = false;
      }
    }
  }

  function maybeAutoPreview() {
    preview = null;
    localError = '';
    if (draftCheck.valid && !loadingFields && !loadingValues) {
      void runPreview();
    }
  }

  function toggleInValue(val: string) {
    if (selectedInValues.includes(val)) {
      selectedInValues = selectedInValues.filter((item) => item !== val);
    } else {
      selectedInValues = [...selectedInValues, val];
    }
    maybeAutoPreview();
  }

  async function runApply() {
    if (!canApply || !port.applyAttributeLump) return;
    const tableName = effectiveTargetTable;
    const reqGen = bumpGeneration();
    const owner = contextId;
    const req = $state.snapshot(buildRequest());
    localError = '';
    onError('');
    onNotice('');
    onSetBusy(true);
    try {
      const res = await port.applyAttributeLump(owner, tableName, req);
      if (!isCurrent(reqGen, owner)) return;
      lastApplied = res;
      const matchedTable = projectTables.find((t) => t.tableName === res.tableName || t.tableName === tableName);
      if (matchedTable) {
        onTableActivated(matchedTable.tableName, matchedTable.databasePath);
      }
      const summary = `Applied ${res.targetLumpCode} to ${res.tableName}: ${res.insertedCount} added, ${res.updatedCount} updated, ${res.skippedCount} skipped (${res.matchedCount} matched).`;
      onNotice(summary);
      notifications.push({
        severity: 'success',
        category: 'background',
        source: 'Species Attribute Lumping',
        title: `Updated ${res.tableName}`,
        message: summary,
      });
      onChanged(res.tableName);
    } catch (cause) {
      if (isCurrent(reqGen, owner)) {
        const msg = cleanError(cause);
        localError = msg;
        onError(msg);
      }
      onSetBusy(false);
      return;
    }
    onSetBusy(false);
    await onRefreshTables();
  }

  onMount(() => {
    if (contextId) {
      lastLoadedContext = contextId;
      void loadFields();
    }
  });

  $effect(() => {
    const cid = contextId;
    if (cid && cid !== lastLoadedContext) {
      lastLoadedContext = cid;
      fieldRequestGen++;
      valueRequestGen++;
      previewRequestGen++;
      preview = null;
      lastApplied = null;
      void loadFields();
    }
  });

  onDestroy(() => {
    fieldRequestGen++;
    valueRequestGen++;
    previewRequestGen++;
  });
</script>

<div class="bcgov-card" data-lump-attributes-tab>
  <h3>Group Species by Attribute</h3>
  <p class="helper-copy">
    Find species in the BC Plant Species Attributes catalogue by ecological indicator, conservation status, weed status,
    or lifeform, preview matches, and apply them to a project lumping table.
  </p>

  {#if !IS_WEB_READONLY && editLocked}
    <p class="lock-banner" role="status" data-attr-lump-locked>
      {editLockReason ||
        'Editing is locked. Sign in to apply attribute rules to a lumping table. Preview remains available.'}
    </p>
  {/if}

  {#if localError}
    <p class="error" role="alert">{localError}</p>
  {/if}

  <div class="attr-form-grid">
    <label class="field-block">
      <span>Species Attribute Field</span>
      <select
        aria-label="Species attribute field"
        value={selectedField}
        disabled={busy || operationHeld || loadingFields || fields.length === 0}
        onchange={(e) => {
          selectedField = e.currentTarget.value;
          void loadValuesForField(selectedField).then(() => maybeAutoPreview());
        }}
      >
        {#if fields.length === 0}
          <option value="">{loadingFields ? 'Loading attribute fields...' : 'No attribute fields available'}</option>
        {:else}
          {#each fields as info (info.field)}
            <option value={info.field}>
              {info.label} ({info.field}) — {info.populatedCount} species
            </option>
          {/each}
        {/if}
      </select>
    </label>

    <label class="field-block">
      <span>Condition</span>
      <select
        aria-label="Attribute match condition"
        value={operator}
        disabled={busy || operationHeld || loadingFields}
        onchange={(e) => {
          operator = e.currentTarget.value as AttributeLumpOperator;
          if ((operator === '=' || operator === '!=') && !selectedValue && values.length > 0) {
            selectedValue = values[0].value;
          }
          maybeAutoPreview();
        }}
      >
        {#each ATTRIBUTE_LUMP_OPERATORS as op (op.value)}
          <option value={op.value}>{op.label}</option>
        {/each}
      </select>
    </label>

    <label class="field-block">
      <span>Target LumpCode (max {MAX_ATTRIBUTE_LUMP_CODE_LENGTH} characters)</span>
      <input
        type="text"
        aria-label="Target LumpCode"
        maxlength={MAX_ATTRIBUTE_LUMP_CODE_LENGTH}
        bind:value={targetLumpCode}
        placeholder="e.g. WETOBL"
        disabled={busy || operationHeld}
        oninput={() => {
          preview = null;
          localError = '';
        }}
        onkeydown={(e) => {
          if (e.key === 'Enter') {
            e.preventDefault();
            void runPreview();
          }
        }}
      />
      {#if targetLumpCode.trim().length > 0 && targetLumpCode.trim().length > MAX_ATTRIBUTE_LUMP_CODE_LENGTH}
        <span class="field-error" role="alert">
          Target LumpCode must be at most {MAX_ATTRIBUTE_LUMP_CODE_LENGTH} characters.
        </span>
      {:else if targetLumpCode.trim().length > 0}
        <span class="field-hint">
          Will save as <strong class="mono">{targetLumpCode.trim().toUpperCase()}</strong> ({targetLumpCode.trim()
            .length}/{MAX_ATTRIBUTE_LUMP_CODE_LENGTH})
        </span>
      {/if}
    </label>
  </div>

  <div class="value-section">
    {#if operator === '=' || operator === '!='}
      {#if values.length > 0}
        <label class="field-block">
          <span>Attribute Value {selectedFieldInfo ? `(${selectedFieldInfo.label})` : ''}</span>
          <select
            aria-label="Attribute value"
            value={selectedValue}
            disabled={busy || operationHeld || loadingValues}
            onchange={(e) => {
              selectedValue = e.currentTarget.value;
              maybeAutoPreview();
            }}
          >
            {#each values as item (item.value)}
              <option value={item.value}>{item.value} ({item.speciesCount} species)</option>
            {/each}
          </select>
        </label>
      {:else}
        <label class="field-block">
          <span>Attribute Value</span>
          <input
            type="text"
            aria-label="Attribute value"
            bind:value={selectedValue}
            placeholder={loadingValues ? 'Loading values...' : 'Enter value to match'}
            disabled={busy || operationHeld || loadingValues}
          />
        </label>
      {/if}
    {:else if operator === 'LIKE'}
      <label class="field-block">
        <span>Pattern (use * or ? wildcards)</span>
        <input
          type="text"
          aria-label="Attribute pattern"
          bind:value={selectedValue}
          placeholder="e.g. FAC* or *wet*"
          disabled={busy || operationHeld}
          onkeydown={(e) => {
            if (e.key === 'Enter') {
              e.preventDefault();
              void runPreview();
            }
          }}
        />
      </label>
      {#if values.length > 0}
        <p class="field-hint">
          Common values: {values
            .slice(0, 8)
            .map((v) => `${v.value} (${v.speciesCount})`)
            .join(', ')}
        </p>
      {/if}
    {:else if operator === 'IN'}
      <div class="field-block">
        <span>Select Attribute Values ({selectedInValues.length} chosen)</span>
        {#if values.length > 0}
          <div class="value-chip-grid" role="group" aria-label="Available attribute values">
            {#each values.slice(0, 40) as item (item.value)}
              {@const checked = selectedInValues.includes(item.value)}
              <button
                type="button"
                class="value-chip"
                class:selected={checked}
                aria-pressed={checked}
                disabled={busy || operationHeld || loadingValues}
                onclick={() => toggleInValue(item.value)}
              >
                <span class="mono">{item.value}</span>
                <span class="chip-count">({item.speciesCount})</span>
              </button>
            {/each}
          </div>
        {/if}
        <label class="field-block mt-input">
          <span>Additional comma-separated values (optional)</span>
          <input
            type="text"
            aria-label="Additional comma-separated attribute values"
            bind:value={extraInValuesText}
            placeholder="e.g. 1, 2, 3"
            disabled={busy || operationHeld}
          />
        </label>
      </div>
    {:else}
      <p class="field-hint">
        Matches every species with a recorded value for {selectedFieldInfo?.label ?? selectedField}.
      </p>
    {/if}
  </div>

  <div class="options-row">
    <label class="checkbox-label">
      <input
        type="checkbox"
        bind:checked={scopeToProjectSpecies}
        disabled={busy || operationHeld}
        onchange={() => maybeAutoPreview()}
      />
      <span>Limit to species present in active project</span>
    </label>
    {#if !IS_WEB_READONLY}
      <label class="checkbox-label">
        <input type="checkbox" bind:checked={overwriteExisting} disabled={busy || operationHeld || editLocked} />
        <span>Overwrite existing mappings for matched species</span>
      </label>
    {/if}
  </div>

  <div class="actions-row">
    <button
      type="button"
      class={IS_WEB_READONLY ? 'bcgov-btn-primary' : 'bcgov-btn-secondary'}
      disabled={busy || operationHeld || previewing || !contextId || !draftCheck.valid}
      title={!draftCheck.valid ? draftCheck.error : 'Preview species matching this attribute rule'}
      onclick={() => void runPreview()}
    >
      {previewing ? 'Previewing...' : 'Preview Matched Species'}
    </button>

    {#if !IS_WEB_READONLY}
      <label class="inline-select">
        <span>Target Lump Table</span>
        <select
          aria-label="Target project lump table"
          value={effectiveTargetTable}
          disabled={busy || operationHeld || editLocked || projectTables.length === 0}
          onchange={(e) => (targetTable = e.currentTarget.value)}
        >
          {#if projectTables.length === 0}
            <option value="">No active project lump table</option>
          {:else}
            {#each projectTables as tbl (`${tbl.databasePath}::${tbl.tableName}`)}
              <option value={tbl.tableName}>{tbl.tableName} ({tbl.rowCount} rows)</option>
            {/each}
          {/if}
        </select>
      </label>

      <button
        type="button"
        class="bcgov-btn-primary"
        data-apply-attribute-lump
        disabled={!canApply}
        title={editLocked
          ? editLockReason || 'Sign in to unlock editing before applying.'
          : !effectiveTargetTable
            ? 'Create a project lumping table on the Lumping Tables tab first.'
            : !draftCheck.valid
              ? draftCheck.error
              : 'Apply matched species to the selected project lumping table'}
        onclick={() => void runApply()}
      >
        Apply to Lump Table
      </button>
    {/if}
  </div>

  {#if !IS_WEB_READONLY && projectTables.length === 0}
    <p class="field-hint">Create a lumping table on the Lumping Tables tab before applying attribute rules.</p>
  {/if}

  {#if lastApplied}
    <p class="bcgov-notice" role="status" data-attr-lump-applied>
      Applied <strong class="mono">{lastApplied.targetLumpCode}</strong> to
      <strong class="mono">{lastApplied.tableName}</strong>:
      {lastApplied.insertedCount} added, {lastApplied.updatedCount} updated, {lastApplied.skippedCount} skipped ({lastApplied.matchedCount}
      matched).
    </p>
  {/if}

  {#if preview}
    <div class="preview-results" data-attr-lump-preview>
      <p class="preview-summary">
        <strong>Matched Species:</strong>
        {preview.matchedCount} |
        <strong>Field:</strong> <span class="mono">{preview.field}</span> |
        <strong>Condition:</strong> <span class="mono">{preview.operator}</span> |
        <strong>Target LumpCode:</strong> <span class="mono">{preview.targetLumpCode}</span>
      </p>
      {#if (preview.matches ?? []).length === 0}
        <p class="empty-row">No species matched this attribute filter.</p>
      {:else}
        <div class="table-scroll">
          <table>
            <thead>
              <tr>
                <th>SppCode</th>
                <th>Target LumpCode</th>
                <th>Attribute Value</th>
                <th>Scientific Name</th>
                <th>English Name</th>
                <th>Catalogue</th>
              </tr>
            </thead>
            <tbody>
              {#each (preview.matches ?? []).slice(0, 200) as match (match.sppCode)}
                <tr>
                  <td class="mono">{match.sppCode}</td>
                  <td class="mono">{match.targetLumpCode}</td>
                  <td class="mono">{match.attributeValue}</td>
                  <td>{match.scientificName || 'Unlisted taxon'}</td>
                  <td>{match.englishName}</td>
                  <td>{match.sourceCatalog}</td>
                </tr>
              {/each}
            </tbody>
          </table>
        </div>
        {#if (preview.matches ?? []).length > 200}
          <p class="field-hint">Showing the first 200 of {preview.matchedCount} matched species.</p>
        {/if}
      {/if}
    </div>
  {/if}
</div>

<style>
  .bcgov-card {
    background: var(--vpro-surface);
    border: 1px solid var(--vpro-border);
    border-top: 3px solid var(--vpro-navy);
    border-radius: 4px;
    padding: 1rem;
    min-width: 0;
  }
  .bcgov-card h3 {
    margin: 0 0 0.45rem;
    font-size: 1rem;
    color: var(--vpro-navy);
  }
  .helper-copy {
    margin: 0 0 0.85rem;
    font-size: 0.84rem;
    color: var(--vpro-ink-secondary);
  }
  .attr-form-grid {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(min(100%, 220px), 1fr));
    gap: 0.75rem;
    margin-bottom: 0.75rem;
  }
  .value-section {
    margin-bottom: 0.75rem;
  }
  .field-block {
    display: grid;
    gap: 0.3rem;
    font-size: 0.82rem;
    align-content: start;
  }
  .mt-input {
    margin-top: 0.5rem;
  }
  .field-hint {
    margin: 0.25rem 0 0;
    font-size: 0.78rem;
    color: var(--vpro-ink-secondary);
  }
  .field-error {
    font-size: 0.78rem;
    color: var(--vpro-error);
    font-weight: 600;
  }
  .value-chip-grid {
    display: flex;
    flex-wrap: wrap;
    gap: 0.35rem;
  }
  .value-chip {
    background: var(--vpro-canvas);
    color: var(--vpro-ink);
    border: 1px solid var(--vpro-border);
    border-radius: 4px;
    padding: 0.25rem 0.55rem;
    font-size: 0.8rem;
    display: inline-flex;
    gap: 0.25rem;
    align-items: center;
  }
  .value-chip.selected {
    background: var(--vpro-navy);
    color: var(--vpro-surface);
    border-color: var(--vpro-navy);
    font-weight: 600;
  }
  .chip-count {
    font-size: 0.72rem;
    opacity: 0.85;
  }
  .options-row {
    display: flex;
    flex-wrap: wrap;
    gap: 0.9rem;
    margin-bottom: 0.75rem;
  }
  .actions-row {
    display: flex;
    flex-wrap: wrap;
    gap: 0.65rem;
    align-items: end;
    margin-bottom: 0.5rem;
  }
  .inline-select {
    display: grid;
    gap: 0.2rem;
    font-size: 0.78rem;
  }
  .checkbox-label {
    display: inline-flex;
    align-items: center;
    gap: 0.4rem;
    font-size: 0.83rem;
  }
  input:not([type='checkbox']),
  select {
    padding: 0.45rem 0.6rem;
    border: 1px solid var(--vpro-border);
    border-radius: 4px;
    font-size: 0.85rem;
    max-width: 100%;
    background: var(--vpro-surface);
    color: var(--vpro-ink);
  }
  .bcgov-btn-primary {
    background: var(--vpro-navy);
    color: var(--vpro-surface);
    border: 1px solid var(--vpro-navy);
    border-bottom: 2px solid var(--vpro-gold);
    padding: 0.48rem 0.85rem;
    border-radius: 4px;
    font-weight: 600;
    font-size: 0.84rem;
  }
  .bcgov-btn-secondary {
    background: var(--vpro-surface);
    color: var(--vpro-navy);
    border: 1px solid var(--vpro-navy);
    padding: 0.48rem 0.85rem;
    border-radius: 4px;
    font-weight: 600;
    font-size: 0.84rem;
  }
  button:disabled {
    opacity: 0.55;
    cursor: not-allowed;
  }
  .lock-banner {
    padding: 0.55rem 0.8rem;
    background: rgba(252, 186, 25, 0.2);
    border-left: 4px solid var(--vpro-gold);
    color: var(--vpro-navy);
    margin: 0 0 0.75rem;
    font-size: 0.83rem;
  }
  .error {
    padding: 0.65rem 0.9rem;
    background: rgba(216, 41, 47, 0.08);
    border-left: 4px solid var(--vpro-error);
    color: var(--vpro-error);
    margin: 0 0 0.75rem;
    font-size: 0.85rem;
  }
  .bcgov-notice {
    padding: 0.65rem 0.9rem;
    background: var(--vpro-canvas);
    border-left: 4px solid var(--vpro-gold);
    color: var(--vpro-navy);
    margin: 0.75rem 0 0;
    font-size: 0.85rem;
  }
  .preview-results {
    margin-top: 0.85rem;
  }
  .preview-summary {
    margin: 0 0 0.5rem;
    font-size: 0.84rem;
  }
  .empty-row {
    font-size: 0.82rem;
    color: var(--vpro-ink-secondary);
    padding: 0.5rem 0;
  }
  .mono {
    font-family: var(--vpro-font-mono, var(--font-mono, monospace));
    font-variant-numeric: tabular-nums;
  }
  @media (pointer: coarse) {
    .bcgov-btn-primary,
    .bcgov-btn-secondary,
    input:not([type='checkbox']),
    select {
      min-height: 44px;
    }
  }
</style>
