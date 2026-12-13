<script lang="ts">
  import { formatError } from '../shared/readRequests';
  import { projectState } from '../shared/state';
  import {
    formatHierarchyMergeSummary,
    isValidHierarchyNodeId,
    stripHierarchySuffix,
    validateMergeHierarchyDraft,
    validateSaveHierarchyUnderNodeDraft,
    type ClassificationBackendPort,
    type ClassificationDialogKind,
    type CreateSUFromEnvFieldsResult,
    type HierarchyExplorerNode,
    type HierarchyInfo,
    type HierarchyMergeMode,
    type MergeHierarchyTablesResult,
    type SUFromEnvMode,
  } from './classificationExplorer';

  interface Props {
    activeDialog: ClassificationDialogKind;
    effectiveContextId: string;
    activeHierarchy: string;
    selectedHierarchyNode?: HierarchyExplorerNode | null;
    availableHierarchies?: HierarchyInfo[];
    editLocked?: boolean;
    port: ClassificationBackendPort;
    mutating: boolean;
    newSUName: string;
    newSUDestination: 'project' | 'new_file';
    newSUFilePath: string;
    populateAllPlots: boolean;
    seedFromUserSU: boolean;
    onClose: () => void;
    onSubmitCreateSU: () => void;
    onMutatingChange: (v: boolean) => void;
    onError: (msg: string) => void;
    onStatus: (msg: string) => void;
    onActivated: (contextId: string, newState: unknown) => void;
    onReloadSU: () => Promise<void>;
    onReloadHierarchy: () => Promise<void>;
    onHierarchyMutated?: (historyId?: number) => void;
  }

  let {
    activeDialog,
    effectiveContextId,
    activeHierarchy,
    selectedHierarchyNode = null,
    availableHierarchies = [],
    editLocked = false,
    port,
    mutating,
    newSUName = $bindable(),
    newSUDestination = $bindable(),
    newSUFilePath = $bindable(),
    populateAllPlots = $bindable(),
    seedFromUserSU = $bindable(),
    onClose,
    onSubmitCreateSU,
    onMutatingChange,
    onError,
    onStatus,
    onActivated,
    onReloadSU,
    onReloadHierarchy,
    onHierarchyMutated,
  }: Props = $props();

  const AVAILABLE_ENV_FIELDS = [
    'Zone',
    'SubZone',
    'SiteSeries',
    'SiteModifier1',
    'MoistureRegime',
    'NutrientRegime',
    'StructuralStage',
    'Ecosection',
    'UserSiteUnit',
    'GIS_BGC',
  ];

  let saveAsNewName = $state('');
  let saveAsDestination = $state<'project' | 'new_file'>('project');
  let saveAsFilePath = $state('');

  let envConcatFields = $state<string[]>(['Zone', 'SubZone', 'SiteSeries']);
  let envSeparator = $state('/');
  let envUseBECSlash = $state(true);
  let envConcatMode = $state<SUFromEnvMode>('fill_unassigned_only');
  let envNewSUName = $state('');
  let envDestination = $state<'project' | 'new_file'>('project');
  let envFilePath = $state('');
  let envScopeToExistingOnly = $state(false);
  let envSkipIncomplete = $state(false);
  let envConcatPreview = $state.raw<CreateSUFromEnvFieldsResult | null>(null);

  let newHierarchyTableName = $state('');
  let newHierarchyDestination = $state<'project' | 'new_file'>('project');
  let newHierarchyFilePath = $state('');

  let saveHierarchyAsName = $state('');
  let saveHierarchyAsDestination = $state<'project' | 'new_file'>('project');
  let saveHierarchyAsFilePath = $state('');

  let saveUnderName = $state('');
  let saveUnderDestination = $state<'project' | 'new_file'>('project');
  let saveUnderFilePath = $state('');
  let saveUnderActivate = $state(true);

  let mergeSourceChoice = $state('__custom__');
  let mergeSourceCustom = $state('');
  let mergeSourceDbPath = $state('');
  let mergeMode = $state<HierarchyMergeMode>('skip_existing');
  let mergeResult = $state.raw<MergeHierarchyTablesResult | null>(null);

  const knownHierarchies = $derived.by(() => {
    const raw = availableHierarchies.length > 0 ? availableHierarchies : ($projectState?.hierarchies ?? []);
    const activeBase = stripHierarchySuffix(activeHierarchy).toLowerCase();
    const activePath = ($projectState?.hierarchyPath ?? '').trim();
    return raw.filter((item) => {
      if (!item.name || item.name === 'None') return false;
      const itemBase = stripHierarchySuffix(item.name).toLowerCase();
      const itemPath = (item.path ?? '').trim();
      if (itemBase === activeBase && (!itemPath || !activePath || itemPath === activePath)) return false;
      return true;
    });
  });

  const effectiveMergeSourceName = $derived.by(() => {
    if (mergeSourceChoice !== '__custom__') {
      const idx = Number(mergeSourceChoice);
      if (Number.isInteger(idx) && idx >= 0 && idx < knownHierarchies.length) {
        return knownHierarchies[idx].name;
      }
    }
    return mergeSourceCustom;
  });

  const saveUnderValidationError = $derived(
    validateSaveHierarchyUnderNodeDraft({
      rootNodeId: selectedHierarchyNode?.id,
      newName: saveUnderName,
      destination: saveUnderDestination,
      filePath: saveUnderFilePath,
    })
  );

  const mergeValidationError = $derived(
    validateMergeHierarchyDraft({
      targetHierarchy: activeHierarchy,
      sourceHierarchy: effectiveMergeSourceName,
      sourceDbPath: mergeSourceDbPath,
      mode: mergeMode,
    })
  );

  async function browseAttachableHierarchyPath(applyPath: (picked: string) => void) {
    if (!effectiveContextId || !port.chooseAttachableHierarchyFile) return;
    try {
      const picked = await port.chooseAttachableHierarchyFile(effectiveContextId);
      if (picked) applyPath(picked);
    } catch (err) {
      onError(`Select source hierarchy file failed: ${formatError(err)}`);
    }
  }

  async function browseNewSQLitePath(suggestedName: string, applyPath: (picked: string) => void) {
    if (!effectiveContextId || !port.chooseNewSQLiteProjectFile) return;
    try {
      const picked = await port.chooseNewSQLiteProjectFile(
        effectiveContextId,
        suggestedName.trim() || 'StandaloneTable'
      );
      if (picked) applyPath(picked);
    } catch (err) {
      onError(`Select external SQLite path failed: ${formatError(err)}`);
    }
  }

  async function submitSaveSUAs() {
    if (!saveAsNewName.trim() || mutating) return;
    if (saveAsDestination === 'new_file' && !saveAsFilePath.trim()) {
      onError('Enter or browse an external .db file path for Save SU As.');
      return;
    }
    onMutatingChange(true);
    onError('');
    try {
      const res = await port.saveSUTableAs(effectiveContextId, {
        sourceSu: '',
        newName: saveAsNewName.trim(),
        destination: saveAsDestination,
        filePath: saveAsDestination === 'new_file' ? saveAsFilePath.trim() : '',
        activate: true,
      });
      if (res.activated) onActivated(res.contextId, res.newState);
      onClose();
      saveAsNewName = '';
      saveAsFilePath = '';
      saveAsDestination = 'project';
      onStatus(`Saved SU copy as ${res.tableName} (${res.plotCount} plot(s)).`);
      await onReloadSU();
    } catch (err) {
      onError(`Save SU As failed: ${formatError(err)}`);
    } finally {
      onMutatingChange(false);
    }
  }

  async function runSUFromEnv(previewOnly: boolean) {
    if (envConcatFields.length === 0 || mutating) return;
    if (envConcatMode === 'new_table' && envDestination === 'new_file' && !envFilePath.trim()) {
      onError('Enter or browse an external .db file path when writing a new SU file.');
      return;
    }
    onMutatingChange(true);
    onError('');
    try {
      const res = await port.createSUFromEnvFields(effectiveContextId, {
        fields: $state.snapshot(envConcatFields),
        separator: envSeparator,
        useBecSlashFormat: envUseBECSlash,
        mode: envConcatMode,
        targetSuName: envConcatMode === 'new_table' ? envNewSUName.trim() : undefined,
        destination: envConcatMode === 'new_table' ? envDestination : 'project',
        filePath: envConcatMode === 'new_table' && envDestination === 'new_file' ? envFilePath.trim() : undefined,
        scopeToExistingSuRowsOnly: envScopeToExistingOnly,
        skipIncompleteRows: envSkipIncomplete,
        previewOnly,
        activate: envConcatMode === 'new_table',
      });
      if (previewOnly) {
        envConcatPreview = res;
      } else {
        if (res.activated) onActivated(res.contextId, res.newState);
        envConcatPreview = null;
        onClose();
        onStatus(
          `Populated ${res.tableName}: ${res.insertedCount} inserted, ${res.updatedCount} updated, ${res.preservedCount} preserved.`
        );
        await onReloadSU();
      }
    } catch (err) {
      onError(`Create SU from Env Fields failed: ${formatError(err)}`);
    } finally {
      onMutatingChange(false);
    }
  }

  async function submitCreateHierarchyTable() {
    if (!newHierarchyTableName.trim() || mutating) return;
    if (newHierarchyDestination === 'new_file' && !newHierarchyFilePath.trim()) {
      onError('Enter or browse an external .db file path for the new hierarchy.');
      return;
    }
    onMutatingChange(true);
    onError('');
    try {
      const res = await port.createHierarchyTable(effectiveContextId, {
        name: newHierarchyTableName.trim(),
        destination: newHierarchyDestination,
        filePath: newHierarchyDestination === 'new_file' ? newHierarchyFilePath.trim() : '',
        activate: true,
      });
      if (res.activated) onActivated(res.contextId, res.newState);
      onClose();
      newHierarchyTableName = '';
      newHierarchyFilePath = '';
      newHierarchyDestination = 'project';
      onStatus(`Created and activated ${res.tableName}.`);
      await onReloadHierarchy();
    } catch (err) {
      onError(`Create Hierarchy failed: ${formatError(err)}`);
    } finally {
      onMutatingChange(false);
    }
  }

  async function submitSaveHierarchyAs() {
    if (!saveHierarchyAsName.trim() || !port.saveHierarchyTableAs || mutating) return;
    if (saveHierarchyAsDestination === 'new_file' && !saveHierarchyAsFilePath.trim()) {
      onError('Enter or browse an external .db file path for Save Hierarchy As.');
      return;
    }
    onMutatingChange(true);
    onError('');
    try {
      const res = await port.saveHierarchyTableAs(effectiveContextId, {
        sourceHierarchy: activeHierarchy,
        newName: saveHierarchyAsName.trim(),
        destination: saveHierarchyAsDestination,
        filePath: saveHierarchyAsDestination === 'new_file' ? saveHierarchyAsFilePath.trim() : '',
        activate: true,
      });
      if (res?.activated) onActivated(res.contextId, res.newState);
      onClose();
      saveHierarchyAsName = '';
      saveHierarchyAsFilePath = '';
      saveHierarchyAsDestination = 'project';
      onStatus(res ? `Saved hierarchy copy as ${res.tableName}.` : 'Saved hierarchy table copy.');
      await onReloadHierarchy();
    } catch (err) {
      onError(`Save Hierarchy As failed: ${formatError(err)}`);
    } finally {
      onMutatingChange(false);
    }
  }

  async function submitSaveHierarchyUnderNode() {
    if (editLocked || mutating || !port.saveHierarchyUnderNode) return;
    const validationErr = validateSaveHierarchyUnderNodeDraft({
      rootNodeId: selectedHierarchyNode?.id,
      newName: saveUnderName,
      destination: saveUnderDestination,
      filePath: saveUnderFilePath,
    });
    if (validationErr) {
      onError(validationErr);
      return;
    }
    if (!selectedHierarchyNode || !isValidHierarchyNodeId(selectedHierarchyNode.id)) return;
    onMutatingChange(true);
    onError('');
    try {
      const res = await port.saveHierarchyUnderNode(effectiveContextId, {
        sourceHierarchy: activeHierarchy || undefined,
        rootNodeId: selectedHierarchyNode.id,
        newName: saveUnderName.trim(),
        destination: saveUnderDestination,
        filePath: saveUnderDestination === 'new_file' ? saveUnderFilePath.trim() : '',
        activate: saveUnderActivate,
      });
      if (res?.activated) onActivated(res.contextId, res.newState);
      onHierarchyMutated?.(res?.historyId);
      const rootLabel = selectedHierarchyNode.name;
      onClose();
      saveUnderName = '';
      saveUnderFilePath = '';
      saveUnderDestination = 'project';
      onStatus(
        res
          ? `Saved ${res.nodeCount} node(s) under "${rootLabel}" as ${res.tableName}.`
          : `Saved subtree under "${rootLabel}".`
      );
      await onReloadHierarchy();
    } catch (err) {
      onError(`Save Hierarchy Under Break failed: ${formatError(err)}`);
    } finally {
      onMutatingChange(false);
    }
  }

  async function submitMergeHierarchy() {
    if (editLocked || mutating || !port.mergeHierarchyTables) return;
    const validationErr = validateMergeHierarchyDraft({
      targetHierarchy: activeHierarchy,
      sourceHierarchy: effectiveMergeSourceName,
      sourceDbPath: mergeSourceDbPath,
      mode: mergeMode,
    });
    if (validationErr) {
      onError(validationErr);
      return;
    }
    onMutatingChange(true);
    onError('');
    mergeResult = null;
    try {
      const res = await port.mergeHierarchyTables(effectiveContextId, {
        targetHierarchy: activeHierarchy || undefined,
        sourceHierarchy: effectiveMergeSourceName.trim(),
        sourceDbPath: mergeSourceDbPath.trim() || undefined,
        mode: mergeMode,
      });
      mergeResult = res ?? null;
      onHierarchyMutated?.(res?.historyId);
      onStatus(res ? formatHierarchyMergeSummary(res) : 'Merged hierarchy tables.');
      await onReloadHierarchy();
    } catch (err) {
      onError(`Merge Hierarchy failed: ${formatError(err)}`);
    } finally {
      onMutatingChange(false);
    }
  }
</script>

{#if activeDialog === 'new_su'}
  <section class="vpro-cls-dialog" aria-label="Create New Site Unit Table">
    <h3>Create Standalone Site Unit (*_SU) Table</h3>
    <div class="vpro-cls-dialog-row">
      <label>
        <span>SU Name (without _SU)</span>
        <input type="text" bind:value={newSUName} placeholder="e.g. Working2026" />
      </label>
      <label>
        <span>Destination</span>
        <select bind:value={newSUDestination}>
          <option value="project">Active Project DB</option>
          <option value="new_file">External .db File</option>
        </select>
      </label>
      {#if newSUDestination === 'new_file'}
        <label class="vpro-cls-filepath-field">
          <span>External .db Path</span>
          <div class="vpro-cls-inline-browse">
            <input type="text" bind:value={newSUFilePath} placeholder="/path/to/WorkingSU.db" />
            {#if port.chooseNewSQLiteProjectFile}
              <button
                type="button"
                class="vpro-btn-secondary"
                onclick={() =>
                  browseNewSQLitePath(newSUName || 'WorkingSU', (picked) => {
                    newSUFilePath = picked;
                  })}
              >
                Browse...
              </button>
            {/if}
          </div>
        </label>
      {/if}
      <label class="vpro-cls-check">
        <input type="checkbox" bind:checked={populateAllPlots} /><span>Include all project plots</span>
      </label>
      <label class="vpro-cls-check">
        <input type="checkbox" bind:checked={seedFromUserSU} disabled={!populateAllPlots} /><span>
          Seed from Admin.UserSiteUnit
        </span>
      </label>
      <button type="button" class="vpro-btn-primary" disabled={mutating} onclick={onSubmitCreateSU}>
        Create &amp; Activate
      </button>
      <button type="button" class="vpro-btn-secondary" onclick={onClose}>Cancel</button>
    </div>
  </section>
{:else if activeDialog === 'save_su_as'}
  <section class="vpro-cls-dialog" aria-label="Save Site Unit Table As">
    <h3>Save Active SU Table Under New Name</h3>
    <div class="vpro-cls-dialog-row">
      <label>
        <span>New SU Name</span><input type="text" bind:value={saveAsNewName} placeholder="e.g. RegionalSubset" />
      </label>
      <label>
        <span>Destination</span>
        <select bind:value={saveAsDestination}>
          <option value="project">Active Project DB</option>
          <option value="new_file">External .db File</option>
        </select>
      </label>
      {#if saveAsDestination === 'new_file'}
        <label class="vpro-cls-filepath-field">
          <span>External .db Path</span>
          <div class="vpro-cls-inline-browse">
            <input type="text" bind:value={saveAsFilePath} placeholder="/path/to/RegionalSubset.db" />
            {#if port.chooseNewSQLiteProjectFile}
              <button
                type="button"
                class="vpro-btn-secondary"
                onclick={() =>
                  browseNewSQLitePath(saveAsNewName || 'RegionalSubset', (picked) => {
                    saveAsFilePath = picked;
                  })}
              >
                Browse...
              </button>
            {/if}
          </div>
        </label>
      {/if}
      <button type="button" class="vpro-btn-primary" disabled={mutating} onclick={submitSaveSUAs}>
        Save Copy &amp; Activate
      </button>
      <button type="button" class="vpro-btn-secondary" onclick={onClose}>Cancel</button>
    </div>
  </section>
{:else if activeDialog === 'su_from_env'}
  <section class="vpro-cls-dialog" aria-label="Create Site Units from Environment Fields">
    <h3>Populate Site Units from Concatenated Env / Admin Fields</h3>
    <div class="vpro-cls-dialog-row">
      <label>
        <span>Target Mode</span>
        <select bind:value={envConcatMode}>
          <option value="fill_unassigned_only">Existing SU — Fill Unassigned Only</option>
          <option value="overwrite">Existing SU — Overwrite All Plots</option>
          <option value="new_table">Create New *_SU Table</option>
        </select>
      </label>
      {#if envConcatMode === 'new_table'}
        <label>
          <span>New SU Table Name</span><input type="text" bind:value={envNewSUName} placeholder="e.g. FieldBEC" />
        </label>
        <label>
          <span>Destination</span>
          <select bind:value={envDestination}>
            <option value="project">Active Project DB</option>
            <option value="new_file">External .db File</option>
          </select>
        </label>
        {#if envDestination === 'new_file'}
          <label class="vpro-cls-filepath-field">
            <span>External .db Path</span>
            <div class="vpro-cls-inline-browse">
              <input type="text" bind:value={envFilePath} placeholder="/path/to/FieldBEC.db" />
              {#if port.chooseNewSQLiteProjectFile}
                <button
                  type="button"
                  class="vpro-btn-secondary"
                  onclick={() =>
                    browseNewSQLitePath(envNewSUName || 'FieldBEC', (picked) => {
                      envFilePath = picked;
                    })}
                >
                  Browse...
                </button>
              {/if}
            </div>
          </label>
        {/if}
      {/if}
      <label><span>Separator</span><input type="text" class="vpro-cls-sep-input" bind:value={envSeparator} /></label>
      <label class="vpro-cls-check">
        <input type="checkbox" bind:checked={envUseBECSlash} /><span>BEC format (Zone+SubZone + "/" + SiteSeries)</span>
      </label>
      <label class="vpro-cls-check">
        <input type="checkbox" bind:checked={envScopeToExistingOnly} /><span>Limit to plots already in SU table</span>
      </label>
      <label class="vpro-cls-check">
        <input type="checkbox" bind:checked={envSkipIncomplete} /><span>Skip incomplete rows</span>
      </label>
    </div>

    <div class="vpro-cls-field-chips" aria-label="Selected Env/Admin Columns">
      {#each AVAILABLE_ENV_FIELDS as fieldName (fieldName)}
        {@const selected = envConcatFields.includes(fieldName)}
        <button
          type="button"
          class="vpro-cls-chip"
          class:selected
          onclick={() => {
            envConcatFields = selected
              ? envConcatFields.filter((f) => f !== fieldName)
              : [...envConcatFields, fieldName];
          }}
        >
          {selected ? `${envConcatFields.indexOf(fieldName) + 1}. ` : '+ '}{fieldName}
        </button>
      {/each}
    </div>

    <div class="vpro-cls-dialog-row">
      <button
        type="button"
        class="vpro-btn-secondary"
        disabled={mutating || envConcatFields.length === 0}
        onclick={() => runSUFromEnv(true)}
      >
        Preview Assignments
      </button>
      <button
        type="button"
        class="vpro-btn-primary"
        disabled={mutating || envConcatFields.length === 0}
        onclick={() => runSUFromEnv(false)}
      >
        Apply to SU
      </button>
      <button type="button" class="vpro-btn-secondary" onclick={onClose}>Close</button>
    </div>

    {#if envConcatPreview}
      <p class="vpro-cls-preview-note">
        Preview for <code>{envConcatPreview.tableName}</code>:
        <strong>{envConcatPreview.insertedCount}</strong> insert,
        <strong>{envConcatPreview.updatedCount}</strong> update,
        <strong>{envConcatPreview.preservedCount}</strong> preserved,
        <strong>{envConcatPreview.skippedCount}</strong> blank skipped.
      </p>
    {/if}
  </section>
{:else if activeDialog === 'new_hierarchy'}
  <section class="vpro-cls-dialog" aria-label="Create New Hierarchy Table">
    <h3>Create Standalone *_Hierarchy Table</h3>
    <div class="vpro-cls-dialog-row">
      <label>
        <span>Hierarchy Name (without _Hierarchy)</span><input
          type="text"
          bind:value={newHierarchyTableName}
          placeholder="e.g. Coast2026"
        />
      </label>
      <label>
        <span>Destination</span>
        <select bind:value={newHierarchyDestination}>
          <option value="project">Active Project DB</option>
          <option value="new_file">External .db File</option>
        </select>
      </label>
      {#if newHierarchyDestination === 'new_file'}
        <label class="vpro-cls-filepath-field">
          <span>External .db Path</span>
          <div class="vpro-cls-inline-browse">
            <input type="text" bind:value={newHierarchyFilePath} placeholder="/path/to/Coast2026_Hierarchy.db" />
            {#if port.chooseNewSQLiteProjectFile}
              <button
                type="button"
                class="vpro-btn-secondary"
                onclick={() =>
                  browseNewSQLitePath(newHierarchyTableName || 'Coast2026', (picked) => {
                    newHierarchyFilePath = picked;
                  })}
              >
                Browse...
              </button>
            {/if}
          </div>
        </label>
      {/if}
      <button type="button" class="vpro-btn-primary" disabled={mutating} onclick={submitCreateHierarchyTable}>
        Create &amp; Activate
      </button>
      <button type="button" class="vpro-btn-secondary" onclick={onClose}>Cancel</button>
    </div>
  </section>
{:else if activeDialog === 'save_hierarchy_as'}
  <section class="vpro-cls-dialog" aria-label="Save Hierarchy Table As">
    <h3>Save Active Hierarchy Table As</h3>
    <div class="vpro-cls-dialog-row">
      <label>
        <span>New Hierarchy Name</span><input
          type="text"
          bind:value={saveHierarchyAsName}
          placeholder="e.g. CoastBackup"
        />
      </label>
      <label>
        <span>Destination</span>
        <select bind:value={saveHierarchyAsDestination}>
          <option value="project">Active Project DB</option>
          <option value="new_file">External .db File</option>
        </select>
      </label>
      {#if saveHierarchyAsDestination === 'new_file'}
        <label class="vpro-cls-filepath-field">
          <span>External .db Path</span>
          <div class="vpro-cls-inline-browse">
            <input type="text" bind:value={saveHierarchyAsFilePath} placeholder="/path/to/CoastBackup.db" />
            {#if port.chooseNewSQLiteProjectFile}
              <button
                type="button"
                class="vpro-btn-secondary"
                onclick={() =>
                  browseNewSQLitePath(saveHierarchyAsName || 'CoastBackup', (picked) => {
                    saveHierarchyAsFilePath = picked;
                  })}
              >
                Browse...
              </button>
            {/if}
          </div>
        </label>
      {/if}
      <button
        type="button"
        class="vpro-btn-primary"
        disabled={mutating || editLocked || !saveHierarchyAsName.trim()}
        onclick={submitSaveHierarchyAs}
      >
        Save Copy &amp; Activate
      </button>
      <button type="button" class="vpro-btn-secondary" onclick={onClose}>Cancel</button>
    </div>
  </section>
{:else if activeDialog === 'save_hierarchy_under_node'}
  <section class="vpro-cls-dialog" aria-label="Save Hierarchy Under Break" data-save-hierarchy-under-dialog>
    <h3>Save Hierarchy Under Selected Node</h3>
    {#if selectedHierarchyNode && isValidHierarchyNodeId(selectedHierarchyNode.id)}
      <p class="vpro-cls-preview-note">
        Subtree root: <strong>{selectedHierarchyNode.name}</strong> ({selectedHierarchyNode.rankName}, ID
        <code class="mono">{selectedHierarchyNode.id}</code>)
      </p>
    {:else}
      <p role="alert" class="vpro-cls-alert">Select a hierarchy node in the tree before saving a subtree.</p>
    {/if}
    <div class="vpro-cls-dialog-row">
      <label>
        <span>New Hierarchy Name (without _Hierarchy)</span>
        <input
          type="text"
          aria-label="New subtree hierarchy name"
          bind:value={saveUnderName}
          placeholder="e.g. Subtree2026"
          disabled={mutating || editLocked}
        />
      </label>
      <label>
        <span>Destination</span>
        <select aria-label="Subtree destination" bind:value={saveUnderDestination} disabled={mutating || editLocked}>
          <option value="project">Active Project DB</option>
          <option value="new_file">External .db File</option>
        </select>
      </label>
      {#if saveUnderDestination === 'new_file'}
        <label class="vpro-cls-filepath-field">
          <span>External .db Path</span>
          <div class="vpro-cls-inline-browse">
            <input
              type="text"
              aria-label="External database path for saved subtree"
              bind:value={saveUnderFilePath}
              placeholder="/path/to/Subtree2026.db"
              disabled={mutating || editLocked}
            />
            {#if port.chooseNewSQLiteProjectFile}
              <button
                type="button"
                class="vpro-btn-secondary"
                disabled={mutating || editLocked}
                onclick={() =>
                  browseNewSQLitePath(saveUnderName || 'SubtreeHierarchy', (picked) => {
                    saveUnderFilePath = picked;
                  })}
              >
                Browse...
              </button>
            {/if}
          </div>
        </label>
      {/if}
      <label class="vpro-cls-check">
        <input type="checkbox" bind:checked={saveUnderActivate} disabled={mutating || editLocked} />
        <span>Activate saved hierarchy</span>
      </label>
      <button
        type="button"
        class="vpro-btn-primary"
        data-confirm-save-under-node
        disabled={mutating || editLocked || Boolean(saveUnderValidationError) || !port.saveHierarchyUnderNode}
        onclick={() => void submitSaveHierarchyUnderNode()}
      >
        Save Subtree
      </button>
      <button type="button" class="vpro-btn-secondary" onclick={onClose}>Cancel</button>
    </div>
  </section>
{:else if activeDialog === 'merge_hierarchy'}
  <section class="vpro-cls-dialog" aria-label="Merge Hierarchy Tables" data-merge-hierarchy-dialog>
    <h3>Merge Hierarchy into {activeHierarchy || 'Active Hierarchy'}</h3>
    <div class="vpro-cls-dialog-row">
      {#if knownHierarchies.length > 0}
        <label>
          <span>Source Hierarchy</span>
          <select
            aria-label="Source hierarchy selection"
            value={mergeSourceChoice}
            disabled={mutating || editLocked}
            onchange={(e) => {
              mergeSourceChoice = e.currentTarget.value;
              mergeResult = null;
              if (mergeSourceChoice !== '__custom__') {
                const picked = knownHierarchies[Number(mergeSourceChoice)];
                const activeProjPath = ($projectState?.projectPath ?? '').trim();
                const pickedPath = (picked?.path ?? '').trim();
                mergeSourceDbPath = pickedPath && pickedPath !== activeProjPath ? pickedPath : '';
              }
            }}
          >
            <option value="__custom__">Enter custom hierarchy name...</option>
            {#each knownHierarchies as item, idx (`${item.name}::${item.path ?? item.file}`)}
              <option value={String(idx)}>
                {item.name} ({item.file || 'project'})
              </option>
            {/each}
          </select>
        </label>
      {/if}

      {#if mergeSourceChoice === '__custom__' || knownHierarchies.length === 0}
        <label>
          <span>Source Hierarchy Name</span>
          <input
            type="text"
            aria-label="Source hierarchy name"
            bind:value={mergeSourceCustom}
            placeholder="e.g. Regional2026"
            disabled={mutating || editLocked}
          />
        </label>
      {/if}

      <label class="vpro-cls-filepath-field">
        <span>External Source .db File (optional)</span>
        <div class="vpro-cls-inline-browse">
          <input
            type="text"
            aria-label="External source database path"
            bind:value={mergeSourceDbPath}
            placeholder="Leave blank to read from active project file"
            disabled={mutating || editLocked}
          />
          {#if port.chooseAttachableHierarchyFile}
            <button
              type="button"
              class="vpro-btn-secondary"
              disabled={mutating || editLocked}
              onclick={() =>
                browseAttachableHierarchyPath((picked) => {
                  mergeSourceDbPath = picked;
                })}
            >
              Browse...
            </button>
          {/if}
        </div>
      </label>

      <label>
        <span>Conflict Strategy</span>
        <select aria-label="Merge conflict strategy" bind:value={mergeMode} disabled={mutating || editLocked}>
          <option value="skip_existing">Skip conflicting nodes (keep existing target)</option>
          <option value="overwrite_existing">Overwrite conflicting nodes (use source)</option>
        </select>
      </label>

      <button
        type="button"
        class="vpro-btn-primary"
        data-confirm-merge-hierarchy
        disabled={mutating || editLocked || Boolean(mergeValidationError) || !port.mergeHierarchyTables}
        onclick={() => void submitMergeHierarchy()}
      >
        Merge into Active Hierarchy
      </button>
      <button
        type="button"
        class="vpro-btn-secondary"
        onclick={() => {
          mergeResult = null;
          onClose();
        }}
      >
        {mergeResult ? 'Close' : 'Cancel'}
      </button>
    </div>

    {#if mergeResult}
      <div class="vpro-cls-merge-summary" data-hierarchy-merge-summary>
        <p class="vpro-cls-preview-note">
          <strong>Merge Result ({mergeResult.sourceTable} -&gt; {mergeResult.targetTable}):</strong>
          <strong>{mergeResult.addedCount}</strong> added,
          <strong>{mergeResult.overwrittenCount}</strong> overwritten,
          <strong>{mergeResult.skippedCount}</strong> skipped,
          <strong>{mergeResult.conflicts?.length ?? 0}</strong> conflict(s).
        </p>
        {#if (mergeResult.conflicts?.length ?? 0) > 0}
          <div class="table-scroll">
            <table class="vpro-cls-conflict-table">
              <thead>
                <tr>
                  <th>Source Node</th>
                  <th>Target Node</th>
                  <th>Resolution</th>
                  <th>Reason</th>
                </tr>
              </thead>
              <tbody>
                {#each mergeResult.conflicts ?? [] as conflict (`${conflict.sourceId}::${conflict.targetId}`)}
                  <tr>
                    <td><span class="mono">#{conflict.sourceId}</span> {conflict.sourceName}</td>
                    <td><span class="mono">#{conflict.targetId}</span> {conflict.targetName}</td>
                    <td>{conflict.resolution}</td>
                    <td>{conflict.reason}</td>
                  </tr>
                {/each}
              </tbody>
            </table>
          </div>
        {/if}
      </div>
    {/if}
  </section>
{/if}

<style>
  .vpro-cls-merge-summary {
    margin-top: 0.75rem;
    display: grid;
    gap: 0.5rem;
  }
  .vpro-cls-conflict-table {
    width: 100%;
    border-collapse: collapse;
    font-size: 0.8rem;
  }
  .vpro-cls-conflict-table th,
  .vpro-cls-conflict-table td {
    border: 1px solid var(--vpro-border);
    padding: 0.35rem 0.5rem;
    text-align: left;
  }
  .vpro-cls-conflict-table thead th {
    background: var(--vpro-canvas);
    color: var(--vpro-navy);
    font-weight: 600;
  }
</style>
