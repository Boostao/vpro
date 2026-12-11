<script lang="ts">
  import type { Snippet } from 'svelte';
  import type { SIVIParentSharedColumn } from './siviParentSharedSession';
  import source from '../../../resources/fs1333-sivi-layout.json';
  import { metadataCellText } from '../admin/projectMetadataEditor';
  import { siviParentActionDisplay } from './siviParentTransport';
  import type { SIVIParentReadView } from './siviParentReadSession';
  import type { SIVIParentSourceView } from './siviParentSourceSession';
  import SIVIParentDirectField from './SIVIParentDirectField.svelte';
  import SIVIParentActionField from './SIVIParentActionField.svelte';
  import SIVIProjectAssignmentField from './SIVIProjectAssignmentField.svelte';
  import {
    siviProjectAssignmentDirty,
    type SIVIProjectAssignmentInput,
    type SIVIProjectAssignmentView,
  } from './siviProjectAssignmentSession';
  import { isSIVIParentDirectColumn, type SIVIParentWriteView } from './siviParentWriteSession';
  import { siviParentDirty, siviParentOriginalCell, type SIVIParentInput } from './siviParentEditor';
  import { IS_WEB_READONLY } from '../web/runtimeMode';

  let {
    view,
    onreload,
    oncancel,
    reloadDisabled,
    initialViewMode = 'card',
    sourceView = null,
    onSourceReload = () => {},
    onSourceCancel = () => {},
    onSourceChange = (_source: number) => {},
    writeView = null,
    writeDisabled = true,
    writeCanSave = false,
    onWriteOperation = (_operation: 'load' | 'save' | 'undo' | 'retain' | 'prune') => {},
    onWriteStage = (_column: string, _input: SIVIParentInput) => {},
    onWriteCancel = () => {},
    actionView = null,
    actionDisabled = true,
    actionCanSave = false,
    onActionOperation = (_operation: 'load' | 'save' | 'undo' | 'retain' | 'prune') => {},
    onActionStage = (_column: string, _input: SIVIParentInput) => {},
    onActionCancel = () => {},
    onMetadata = undefined,
    metadataDisabled = true,
    assignmentView = null,
    assignmentDisabled = true,
    assignmentCanSave = false,
    onAssignmentOperation = (_operation: 'load' | 'save' | 'undo' | 'retain' | 'prune') => {},
    onAssignmentStage = (_input: SIVIProjectAssignmentInput) => {},
    onAssignmentCancel = () => {},
    sharedEditor = null,
  }: {
    view: SIVIParentReadView;
    onreload: () => void;
    oncancel: () => void;
    reloadDisabled: boolean;
    initialViewMode?: 'card' | 'table';
    sourceView?: SIVIParentSourceView | null;
    onSourceReload?: () => void;
    onSourceCancel?: () => void;
    onSourceChange?: (source: number) => void;
    writeView?: SIVIParentWriteView | null;
    writeDisabled?: boolean;
    writeCanSave?: boolean;
    onWriteOperation?: (operation: 'load' | 'save' | 'undo' | 'retain' | 'prune') => void;
    onWriteStage?: (column: string, input: SIVIParentInput) => void;
    onWriteCancel?: () => void;
    actionView?: SIVIParentWriteView | null;
    actionDisabled?: boolean;
    actionCanSave?: boolean;
    onActionOperation?: (operation: 'load' | 'save' | 'undo' | 'retain' | 'prune') => void;
    onActionStage?: (column: string, input: SIVIParentInput) => void;
    onActionCancel?: () => void;
    onMetadata?: () => void;
    metadataDisabled?: boolean;
    assignmentView?: SIVIProjectAssignmentView | null;
    assignmentDisabled?: boolean;
    assignmentCanSave?: boolean;
    onAssignmentOperation?: (operation: 'load' | 'save' | 'undo' | 'retain' | 'prune') => void;
    onAssignmentStage?: (input: SIVIProjectAssignmentInput) => void;
    onAssignmentCancel?: () => void;
    sharedEditor?: {
      liveColumns: readonly SIVIParentSharedColumn[];
      content: Snippet;
      busy: boolean;
      unsaved: boolean;
    } | null;
  } = $props();

  let userViewMode = $state<'card' | 'table' | null>(null);
  const viewMode = $derived(userViewMode ?? initialViewMode);

  const fields = source.forms[0].fields.filter((field) => field.binding);
  const groups = [
    { name: 'Plot & location', page: null },
    { name: 'Site description', page: 'form:frmSIVIsite/Site' },
    { name: 'Vegetation', page: 'form:frmSIVIsite/Veg' },
  ];
  const displayedOriginal = $derived(
    assignmentView?.original ?? writeView?.original ?? actionView?.original ?? view.original
  );
  const writeUnsaved = $derived(writeView?.blocked || (writeView && siviParentDirty(writeView.drafts)));
  const actionUnsaved = $derived(actionView?.blocked || (actionView && siviParentDirty(actionView.drafts)));
  const assignmentUnsaved = $derived(
    Boolean(assignmentView?.blocked || (assignmentView && siviProjectAssignmentDirty(assignmentView.drafts)))
  );
  const actions = $derived(displayedOriginal ? siviParentActionDisplay(displayedOriginal) : []);
  const wideBindings = new Set(['siteNotes', 'SiteNotes', 'VegNotes', 'Location', 'PlotRepresenting']);
</script>

<section
  class="classic-card sivi-card-shell space-y-3"
  data-sivi-parent-panel
  data-sivi-layout={viewMode}
  aria-label={writeView ? 'SIVI parent bounded editing' : 'SIVI parent read-only'}
>
  <fieldset class="min-w-0 space-y-3 border-0 p-0" disabled={Boolean(sharedEditor?.busy || sharedEditor?.unsaved)}>
    <header class="classic-card-masthead">
      <div class="min-w-0">
        <div class="classic-card-kicker">B.C. Ministry of Forests · FS1333 Site Visit Card</div>
        <h2 class="classic-card-title">
          SIVI / FS1333 parent — {writeView ? 'directly bound fields' : 'read-only'}
        </h2>
      </div>
      <div class="classic-card-badges">
        {#if displayedOriginal}
          <span class="classic-card-stamp">PLOT {displayedOriginal.Plot}</span>
          <span class="classic-card-stamp">PROJECT {displayedOriginal.Project}</span>
        {/if}
        <div class="sivi-view-toggle" role="group" aria-label="SIVI layout view">
          <button
            type="button"
            class="classic-mini-btn"
            class:classic-mini-btn-primary={viewMode === 'card'}
            data-sivi-view-mode="card"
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
            data-sivi-view-mode="table"
            aria-pressed={viewMode === 'table'}
            onclick={() => {
              userViewMode = 'table';
            }}
          >
            Compact Table
          </button>
        </div>
      </div>
    </header>
    <p class="text-xs text-vpro-ink-secondary">
      Persisted original values, not unsaved FS882 drafts.
      {writeView
        ? 'Only fourteen directly bound fields can be drafted; Save independently rechecks physical source membership.'
        : 'Parent editing remains unavailable.'}
      {actionView
        ? 'Two independently enabled source actions use a separate audited Save and restoration history.'
        : 'Source callback workflows remain unavailable.'}
      {assignmentView
        ? 'Existing physical ProjectID selection uses its independently enabled audited Save and history.'
        : 'ProjectID assignment remains unavailable.'}
      The explicit ProjectID choice-source preference only changes YAML, not plot data.
    </p>
    {#if view.error}<p role="alert" class="text-sm text-red-700">{view.error}</p>{/if}
    {#if sourceView?.error}<p role="alert" class="text-sm text-red-700">{sourceView.error}</p>{/if}
    {#if sourceView?.authorityUnknown}
      <p data-sivi-source-unknown role="alert" class="text-sm text-red-700">
        ProjectID source preference outcome is unknown. Save, Lock, close and navigation remain blocked. Read ProjectID
        choices explicitly to observe the current setting; cancelling or failing that read does not authorize another
        preference change.
      </p>
    {/if}
    {#if writeView?.error}<p role="alert" class="text-sm text-red-700">{writeView.error}</p>{/if}
    {#if actionView?.error}<p role="alert" class="text-sm text-red-700">{actionView.error}</p>{/if}
    {#if assignmentView?.error}<p role="alert" class="text-sm text-red-700">{assignmentView.error}</p>{/if}
    {#if assignmentView?.original && !assignmentView.available}
      <p role="status" class="text-sm text-amber-800" data-sivi-assignment-unavailable>{assignmentView.diagnostic}</p>
    {/if}
    {#if view.busy}<p role="status">Loading owned SIVI parent originals...</p>{/if}
    <div class="sivi-toolbar-strip">
      <button
        type="button"
        class="classic-mini-btn"
        data-sivi-parent-reload
        disabled={reloadDisabled || view.busy}
        onclick={onreload}
      >
        Reload parent originals
      </button>
      {#if onMetadata}
        <button
          type="button"
          class="classic-mini-btn"
          data-sivi-metadata-open
          disabled={metadataDisabled ||
            view.busy ||
            Boolean(
              writeView?.busy ||
              actionView?.busy ||
              assignmentView?.busy ||
              writeUnsaved ||
              actionUnsaved ||
              assignmentUnsaved
            )}
          onclick={onMetadata}
        >
          {IS_WEB_READONLY ? 'View metadata' : 'Edit metadata'}
        </button>
      {/if}
      {#if view.busy}
        <button
          type="button"
          class="classic-mini-btn"
          data-sivi-parent-cancel
          disabled={Boolean(writeView?.busy || actionView?.busy || assignmentView?.busy)}
          onclick={oncancel}
        >
          Cancel parent read
        </button>
      {/if}
      {#if !IS_WEB_READONLY && actionView}
        <div class="flex flex-wrap gap-1.5" data-sivi-action-toolbar>
          <button
            type="button"
            data-sivi-action-load
            disabled={actionDisabled || actionView.busy || Boolean(actionUnsaved)}
            class="classic-mini-btn"
            onclick={() => onActionOperation('load')}
          >
            Load source-action editor
          </button>
          <button
            type="button"
            data-sivi-action-save
            disabled={actionDisabled || !actionCanSave}
            class="classic-mini-btn classic-mini-btn-primary"
            onclick={() => onActionOperation('save')}
          >
            Save SIVI source actions
          </button>
          <button
            type="button"
            data-sivi-action-undo
            disabled={actionView.busy || Boolean(writeUnsaved || assignmentUnsaved)}
            class="classic-mini-btn"
            onclick={() => onActionOperation('undo')}
          >
            Undo / reload source actions
          </button>
          {#if actionView.historyId}
            <button
              type="button"
              data-sivi-action-retain
              disabled={actionDisabled || !actionCanSave || Boolean(actionUnsaved)}
              class="classic-mini-btn"
              onclick={() => onActionOperation('retain')}
            >
              Restore actions (retain audits)
            </button>
            <button
              type="button"
              data-sivi-action-prune
              disabled={actionDisabled || !actionCanSave || Boolean(actionUnsaved)}
              class="classic-mini-btn"
              onclick={() => onActionOperation('prune')}
            >
              Restore actions (prune audits)
            </button>
          {/if}
          {#if actionView.busy && actionView.operation === 'read'}
            <button
              type="button"
              data-sivi-action-cancel
              disabled={Boolean(writeView?.busy || assignmentView?.busy)}
              class="classic-mini-btn"
              onclick={onActionCancel}
            >
              Cancel action editor read
            </button>
          {/if}
        </div>
        {#if actionView.busy}<p role="status">SIVI source-action operation: {actionView.operation}...</p>{/if}
      {/if}
    </div>
    {#if !IS_WEB_READONLY && writeView}
      <div class="sivi-toolbar-strip" data-sivi-direct-toolbar>
        <button
          type="button"
          data-sivi-direct-load
          disabled={writeDisabled || writeView.busy || Boolean(writeUnsaved)}
          class="classic-mini-btn"
          onclick={() => onWriteOperation('load')}
        >
          Load directly bound editor
        </button>
        <button
          type="button"
          data-sivi-direct-save
          disabled={writeDisabled || !writeCanSave}
          class="classic-mini-btn classic-mini-btn-primary"
          onclick={() => onWriteOperation('save')}
        >
          Save SIVI parent drafts
        </button>
        <button
          type="button"
          data-sivi-direct-undo
          disabled={writeView.busy || Boolean(actionUnsaved || assignmentUnsaved)}
          class="classic-mini-btn"
          onclick={() => onWriteOperation('undo')}
        >
          Undo / reload parent
        </button>
        {#if writeView.historyId}
          <button
            type="button"
            data-sivi-direct-retain
            disabled={writeDisabled || !writeCanSave || Boolean(writeUnsaved)}
            class="classic-mini-btn"
            onclick={() => onWriteOperation('retain')}
          >
            Restore parent (retain audits)
          </button>
          <button
            type="button"
            data-sivi-direct-prune
            disabled={writeDisabled || !writeCanSave || Boolean(writeUnsaved)}
            class="classic-mini-btn"
            onclick={() => onWriteOperation('prune')}
          >
            Restore parent (prune audits)
          </button>
        {/if}
        {#if writeView.busy && writeView.operation === 'read'}
          <button
            type="button"
            data-sivi-direct-cancel
            disabled={Boolean(actionView?.busy || assignmentView?.busy)}
            class="classic-mini-btn"
            onclick={onWriteCancel}
          >
            Cancel editor read
          </button>
        {/if}
      </div>
      {#if writeView.busy}<p role="status">SIVI parent operation: {writeView.operation}...</p>{/if}
    {/if}
    {#if !IS_WEB_READONLY && assignmentView}
      <div class="sivi-toolbar-strip" data-sivi-assignment-toolbar>
        <button
          type="button"
          data-sivi-assignment-load
          disabled={assignmentDisabled || assignmentView.busy || assignmentUnsaved}
          class="classic-mini-btn"
          onclick={() => onAssignmentOperation('load')}
        >
          Load existing ProjectID editor
        </button>
        <button
          type="button"
          data-sivi-assignment-save
          disabled={assignmentDisabled || !assignmentCanSave}
          class="classic-mini-btn classic-mini-btn-primary"
          onclick={() => onAssignmentOperation('save')}
        >
          Save ProjectID selection
        </button>
        <button
          type="button"
          data-sivi-assignment-undo
          disabled={assignmentView.busy || Boolean(writeUnsaved || actionUnsaved)}
          class="classic-mini-btn"
          onclick={() => onAssignmentOperation('undo')}
        >
          Undo / reload ProjectID selection
        </button>
        {#if assignmentView.historyId}
          <button
            type="button"
            data-sivi-assignment-retain
            disabled={assignmentDisabled || assignmentView.busy || assignmentUnsaved || !assignmentView.original}
            class="classic-mini-btn"
            onclick={() => onAssignmentOperation('retain')}
          >
            Restore ProjectID (retain audits)
          </button>
          <button
            type="button"
            data-sivi-assignment-prune
            disabled={assignmentDisabled || assignmentView.busy || assignmentUnsaved || !assignmentView.original}
            class="classic-mini-btn"
            onclick={() => onAssignmentOperation('prune')}
          >
            Restore ProjectID (prune audits)
          </button>
        {/if}
        {#if assignmentView.busy && assignmentView.operation === 'read'}
          <button
            type="button"
            data-sivi-assignment-cancel
            disabled={Boolean(writeView?.busy || actionView?.busy)}
            class="classic-mini-btn"
            onclick={onAssignmentCancel}
          >
            Cancel ProjectID editor read
          </button>
        {/if}
      </div>
      {#if assignmentView.busy}<p role="status">ProjectID assignment operation: {assignmentView.operation}...</p>{/if}
    {/if}
    {#if displayedOriginal}
      {@const original = displayedOriginal}
      <p class="text-xs text-vpro-ink-secondary" data-sivi-parent-owner>
        Project {original.Project}; plot {original.Plot}; Env row {original.Rows[0].Env.rowId}; Admin row {original
          .Rows[0].Admin.rowId}
      </p>
      {#each groups as group, groupIdx}
        {@const groupFields = fields.filter(
          (field) =>
            ('pageId' in field ? (field.pageId ?? null) : null) === group.page &&
            !sharedEditor?.liveColumns.some(
              (column) => (column === 'SiteNotes' ? 'siteNotes' : column) === field.binding
            )
        )}
        <section class="classic-block" aria-label={group.name}>
          <div class="classic-block-header">
            <h3 class="m-0 text-inherit font-bold">{groupIdx + 1}. {group.name}</h3>
            <span class="classic-hint">{groupFields.length} fields</span>
          </div>
          {#if viewMode === 'table'}
            <div class="classic-table-wrap">
              <table class="classic-table" data-sivi-parent-table={group.name}>
                <thead>
                  <tr>
                    <th style="width: 28%;">Field</th>
                    <th style="width: 48%;">Value</th>
                    <th style="width: 24%;">Column · Storage</th>
                  </tr>
                </thead>
                <tbody>
                  {#each groupFields as field (field.controlId)}
                    {@const binding = original.Bindings.find((item) => item.ControlID === field.controlId)}
                    {#if binding}
                      {@const cell =
                        original.Rows[0][binding.Table === original.EnvTable ? 'Env' : 'Admin'].cells[binding.Column]}
                      <tr data-sivi-parent-field={binding.Binding}>
                        <th scope="row" class="font-medium">
                          {#if !IS_WEB_READONLY && assignmentView?.original && assignmentView.choices && binding.Binding === 'ProjectID'}
                            <label for="sivi-project-assignment">
                              {field.caption || field.controlName || binding.Binding}
                            </label>
                          {:else if !IS_WEB_READONLY && actionView?.original && binding.Binding === 'PlotType'}
                            <label for="sivi-action-PlotType">Plot Type</label>
                          {:else if !IS_WEB_READONLY && writeView?.original && isSIVIParentDirectColumn(binding.Binding)}
                            <label for={`sivi-direct-${binding.Binding}`}>
                              {field.caption || field.controlName || binding.Binding}
                            </label>
                          {:else}{field.caption || field.controlName}{/if}
                        </th>
                        <td>
                          {#if !IS_WEB_READONLY && assignmentView?.original && assignmentView.choices && binding.Binding === 'ProjectID'}
                            <dl class="m-0">
                              <SIVIProjectAssignmentField
                                original={cell}
                                choices={assignmentView.choices}
                                drafts={assignmentView.drafts}
                                disabled={assignmentDisabled ||
                                  assignmentView.busy ||
                                  assignmentView.blocked ||
                                  !assignmentView.available}
                                onstage={onAssignmentStage}
                              />
                            </dl>
                          {:else if !IS_WEB_READONLY && actionView?.original && binding.Binding === 'PlotType'}
                            <dl class="m-0">
                              <SIVIParentActionField
                                column="PlotType"
                                original={siviParentOriginalCell(actionView.original, 'PlotType')}
                                draft={actionView.drafts.PlotType}
                                disabled={actionDisabled || actionView.busy || actionView.blocked}
                                onstage={(input) => onActionStage('PlotType', input)}
                              />
                            </dl>
                          {:else if !IS_WEB_READONLY && writeView?.original && isSIVIParentDirectColumn(binding.Binding)}
                            <dl class="m-0">
                              <SIVIParentDirectField
                                column={binding.Binding}
                                original={cell}
                                draft={writeView.drafts[binding.Binding]}
                                disabled={writeDisabled || writeView.busy || writeView.blocked}
                                caption={field.caption || field.controlName || binding.Binding}
                                onstage={(input) => onWriteStage(binding.Binding, input)}
                              />
                            </dl>
                          {:else}
                            <span class="whitespace-pre-wrap break-words" data-storage={cell.storage}>
                              {cell.storage === 'null'
                                ? 'NULL'
                                : cell.storage === 'text' && cell.text === ''
                                  ? '(empty text)'
                                  : metadataCellText(cell)}
                            </span>
                          {/if}
                        </td>
                        <td class="sivi-cell-meta">{binding.Binding} · {cell.storage}</td>
                      </tr>
                    {/if}
                  {/each}
                </tbody>
              </table>
            </div>
          {:else}
            <dl class="sivi-card-grid">
              {#each groupFields as field (field.controlId)}
                {@const binding = original.Bindings.find((item) => item.ControlID === field.controlId)}
                {#if binding}
                  {@const cell =
                    original.Rows[0][binding.Table === original.EnvTable ? 'Env' : 'Admin'].cells[binding.Column]}
                  <div
                    class="sivi-card-cell"
                    class:is-wide={wideBindings.has(binding.Binding)}
                    data-sivi-parent-field={binding.Binding}
                  >
                    <dt class="classic-label">
                      {#if !IS_WEB_READONLY && assignmentView?.original && assignmentView.choices && binding.Binding === 'ProjectID'}
                        <label for="sivi-project-assignment">
                          {field.caption || field.controlName || binding.Binding}
                        </label>
                      {:else if !IS_WEB_READONLY && actionView?.original && binding.Binding === 'PlotType'}
                        <label for="sivi-action-PlotType">Plot Type</label>
                      {:else if !IS_WEB_READONLY && writeView?.original && isSIVIParentDirectColumn(binding.Binding)}
                        <label for={`sivi-direct-${binding.Binding}`}>
                          {field.caption || field.controlName || binding.Binding}
                        </label>
                      {:else}{field.caption || field.controlName}{/if}
                    </dt>
                    {#if !IS_WEB_READONLY && assignmentView?.original && assignmentView.choices && binding.Binding === 'ProjectID'}
                      <SIVIProjectAssignmentField
                        original={cell}
                        choices={assignmentView.choices}
                        drafts={assignmentView.drafts}
                        disabled={assignmentDisabled ||
                          assignmentView.busy ||
                          assignmentView.blocked ||
                          !assignmentView.available}
                        onstage={onAssignmentStage}
                      />
                    {:else if !IS_WEB_READONLY && actionView?.original && binding.Binding === 'PlotType'}
                      <SIVIParentActionField
                        column="PlotType"
                        original={siviParentOriginalCell(actionView.original, 'PlotType')}
                        draft={actionView.drafts.PlotType}
                        disabled={actionDisabled || actionView.busy || actionView.blocked}
                        onstage={(input) => onActionStage('PlotType', input)}
                      />
                    {:else if !IS_WEB_READONLY && writeView?.original && isSIVIParentDirectColumn(binding.Binding)}
                      <SIVIParentDirectField
                        column={binding.Binding}
                        original={cell}
                        draft={writeView.drafts[binding.Binding]}
                        disabled={writeDisabled || writeView.busy || writeView.blocked}
                        caption={field.caption || field.controlName || binding.Binding}
                        onstage={(input) => onWriteStage(binding.Binding, input)}
                      />
                    {:else}
                      <dd class="sivi-cell-value whitespace-pre-wrap break-words" data-storage={cell.storage}>
                        {cell.storage === 'null'
                          ? 'NULL'
                          : cell.storage === 'text' && cell.text === ''
                            ? '(empty text)'
                            : metadataCellText(cell)}
                      </dd>
                    {/if}
                    <dd class="sivi-cell-meta">{binding.Binding} · {cell.storage}</dd>
                  </div>
                {/if}
              {/each}
            </dl>
          {/if}
          {#if !IS_WEB_READONLY && group.page === 'form:frmSIVIsite/Veg' && actionView?.original}
            <dl class="m-0 border-t border-vpro-border p-2">
              <dt class="classic-label">
                <label for="sivi-action-SpeciesListComplete">Spp List (species list complete)</label>
              </dt>
              <SIVIParentActionField
                column="SpeciesListComplete"
                original={siviParentOriginalCell(actionView.original, 'SpeciesListComplete')}
                draft={actionView.drafts.SpeciesListComplete}
                disabled={actionDisabled || actionView.busy || actionView.blocked}
                onstage={(input) => onActionStage('SpeciesListComplete', input)}
              />
            </dl>
          {/if}
        </section>
      {/each}
      <section class="classic-block" aria-label="Source option display">
        <div class="classic-block-header">
          <h3 class="m-0 text-inherit font-bold">Persisted source option display (not a draft)</h3>
        </div>
        <div class="space-y-1 p-2">
          {#each actions as action}
            <p class="m-0 text-xs" data-sivi-parent-action={action.controlId}>
              {action.controlId.endsWith('/optPlotType') ? 'Plot type' : 'Species list complete'}: selected option {action.option ??
                'none'}; original {action.expected.storage === 'null'
                ? 'NULL'
                : action.expected.storage === 'text' && action.expected.text === ''
                  ? '(empty text)'
                  : metadataCellText(action.expected)}
              ({action.expected.storage})
            </p>
            {#if action.diagnostic}<p class="m-0 text-xs text-amber-800" role="status">{action.diagnostic}</p>{/if}
          {/each}
        </div>
      </section>
      {#if sourceView}
        <section class="classic-block" aria-label="ProjectID source and parent join review" data-sivi-source-panel>
          <div class="classic-block-header">
            <h3 class="m-0 text-inherit font-bold">ProjectID choice source</h3>
          </div>
          <div class="space-y-2 p-2">
            {#if sourceView.join}
              <p class="text-xs" data-sivi-join-verified={sourceView.join.Verified}>
                {sourceView.join.Diagnostic} Scope: {sourceView.join.Scope}.
              </p>
            {/if}
            {#if sourceView.busy}
              <p role="status">
                {sourceView.saving
                  ? 'Committing ProjectID source preference...'
                  : 'Reading owned source and metadata choices...'}
              </p>
              {#if !sourceView.saving}
                <button type="button" class="classic-mini-btn" data-sivi-source-cancel onclick={onSourceCancel}>
                  Cancel source read
                </button>
              {/if}
            {/if}
            <div class="flex flex-wrap gap-1.5">
              <button
                type="button"
                class="classic-mini-btn"
                class:classic-mini-btn-primary={sourceView.choices?.SourceOption === 1}
                data-sivi-source-env
                aria-pressed={sourceView.choices?.SourceOption === 1}
                disabled={reloadDisabled || sourceView.busy || !sourceView.choices}
                onclick={() => onSourceChange(1)}
              >
                Env
              </button>
              <button
                type="button"
                class="classic-mini-btn"
                class:classic-mini-btn-primary={sourceView.choices?.SourceOption === 2}
                data-sivi-source-master
                aria-pressed={sourceView.choices?.SourceOption === 2}
                disabled={reloadDisabled || sourceView.busy || !sourceView.choices}
                onclick={() => onSourceChange(2)}
              >
                Master
              </button>
              <button
                type="button"
                class="classic-mini-btn"
                data-sivi-source-reload
                disabled={reloadDisabled || sourceView.busy}
                onclick={onSourceReload}
              >
                Read ProjectID choices
              </button>
            </div>
            {#if sourceView.choices}
              <p class="text-xs" data-sivi-source-owner>
                {sourceView.choices.Source}: {sourceView.choices.Alias}.{sourceView.choices.Table}. Physical definitions
                are read-only; duplicates, NULL and empty text are distinct.
              </p>
              <div class="classic-table-wrap max-h-64 overflow-auto">
                <table class="classic-table">
                  <thead><tr><th>Physical row</th><th>Project ID</th><th>Project title</th></tr></thead>
                  <tbody>
                    {#each sourceView.choices.Choices.rows as row (row.rowId)}
                      <tr data-sivi-project-choice-row={row.rowId}>
                        <th scope="row">{row.rowId}</th>
                        {#each row.cells as cell}
                          <td class="whitespace-pre-wrap break-words" data-storage={cell.storage}>
                            {cell.storage === 'null'
                              ? 'NULL'
                              : cell.storage === 'text' && cell.text === ''
                                ? '(empty text)'
                                : metadataCellText(cell)}
                            <span class="block text-[10px] text-vpro-ink-muted">{cell.storage}</span>
                          </td>
                        {/each}
                      </tr>
                    {/each}
                  </tbody>
                </table>
              </div>
            {/if}
            <p class="text-xs text-vpro-ink-secondary">
              Switching Env/Master is an immediate shared source preference, not an unsaved plot draft. Metadata
              creation and automatic NotInList completion remain unavailable.
              {assignmentView
                ? 'Assignment requires the separately loaded existing-definition editor.'
                : 'ProjectID assignment remains unavailable.'}
            </p>
          </div>
        </section>
      {/if}
      {#if assignmentView?.choices}
        <p class="text-xs text-vpro-ink-secondary">
          ProjectID selection uses {assignmentView.choices.Source}:
          {assignmentView.choices.Alias}.{assignmentView.choices.Table}. Physical duplicates and NULL/empty titles
          remain distinct.
          {assignmentView.diagnostic} Availability is not membership or commit authorization. Explicit audited Save/reload
          is a desktop adaptation, not NotInList completion or metadata creation.
        </p>
      {/if}
      {#if actionView}<p class="text-xs text-vpro-ink-secondary">
          Desktop adaptation: explicit audited Save, then owned parent reload. Plot Type carries the verified source
          Refresh directive; Spp List does not. Neither action implicitly saves other drafts. Normal-form NULL Plot Type
          remains unavailable; this is not the CHARS Variant callback.
        </p>{/if}
      <p class="text-xs text-vpro-ink-secondary">
        Literal SQLite parent membership is a labelled adaptation, not full Access join or write authorization. NULL,
        empty text and historical storage classes are retained.
      </p>
    {/if}
  </fieldset>
  {#if sharedEditor}{@render sharedEditor.content()}{/if}
</section>
