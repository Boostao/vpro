<script lang="ts">
  import { onDestroy, onMount } from 'svelte';
  import { ReadRequests, formatError, trackIfCancellable } from '../shared/readRequests';
  import { projectState } from '../shared/state';
  import type { EditorCloseState } from '../shell/closeLifecycle';
  import type { PlotProfileSelectionController } from '../shell/plotProfileOps';
  import PlotProfileSelectionSection from '../shell/PlotProfileSelectionSection.svelte';
  import ProjectPlotProfileHeader from './ProjectPlotProfileHeader.svelte';
  import ProjectPlotProfilePreviewSection from './ProjectPlotProfilePreviewSection.svelte';
  import ProjectPlotProfileRulesSection from './ProjectPlotProfileRulesSection.svelte';
  import { validateSpeciesPresencePreview, type SpeciesPresencePreview } from './projectProfileSpeciesPresence';
  import {
    ClassificationService,
    type ProfileLumpChoice,
    type ProjectPlotProfileFilterRequest,
    type ProjectPlotProfileRunRequest,
  } from '../../bindings/github.com/boostao/vpro/app';
  import {
    profileCreationErrors,
    profileRuleErrors,
    profileRulesDirty,
    validateProfileChoices,
    type ProfileRuleChoices,
    type ProfileRuleCreationDraft,
    type ProfileRulesDraft,
  } from './projectProfileRuleEditor';
  import {
    validateProfileRunResult,
    validateProjectPlotProfileReview,
    validateProjectProfileLump,
    type ProfileReviewTable,
    type ProfileRunResult,
    type ProjectPlotProfileClient,
    type ValidatedProjectPlotProfileReview,
  } from './projectPlotProfileReview';

  function createStandaloneProfileClient(cid: string): ProjectPlotProfileClient {
    return {
      ReviewProjectPlotProfile: () => ClassificationService.ReviewProjectPlotProfile(cid),
      SaveProjectPlotProfile: (request) => ClassificationService.SaveProjectPlotProfile(cid, request),
      CreateProjectPlotProfileRule: (request) => ClassificationService.CreateProjectPlotProfileRule(cid, request),
      DeleteProjectPlotProfileRule: (request) => ClassificationService.DeleteProjectPlotProfileRule(cid, request),
      ListProjectPlotProfileChoices: () => ClassificationService.ListProjectPlotProfileChoices(cid),
      ReviewProjectPlotProfileLump: () => ClassificationService.ReviewProjectPlotProfileLump(cid),
      RunProjectPlotProfile: (request) => ClassificationService.RunProjectPlotProfile(cid, request),
      PreviewProjectProfileSpeciesPresence: (request) =>
        ClassificationService.PreviewSpeciesPresence(cid, JSON.stringify(request)),
      ListProjectPlotProfileLumpTables: () => ClassificationService.ListProjectPlotProfileLumpTables(cid),
      ReviewProjectPlotProfileLumpTable: (location) =>
        ClassificationService.ReviewProjectPlotProfileLumpTable(cid, location),
    };
  }

  let {
    client: providedClient,
    profileSelection,
    standalone = false,
    onclosed,
    onClose,
    onbusy = () => {},
    onblocked = () => {},
    onBusyChange,
    onDirtyChange,
    onapply,
    onsureview,
    contextId = '',
    activeSU = '',
    allowPresence = false,
    authorityBlocked = false,
    allowSaveSU = false,
    allowFiltering = false,
    allowRun = false,
    allowEditing = false,
    allowCreation = false,
    allowDeletion = false,
  }: {
    client?: ProjectPlotProfileClient;
    profileSelection?: PlotProfileSelectionController;
    standalone?: boolean;
    onclosed?: () => void;
    onClose?: () => void;
    onbusy?: (busy: boolean) => void;
    onblocked?: (blocked: boolean) => void;
    onBusyChange?: (busy: boolean) => void;
    onDirtyChange?: (dirty: boolean) => void;
    allowRun?: boolean;
    allowEditing?: boolean;
    allowCreation?: boolean;
    allowDeletion?: boolean;
    authorityBlocked?: boolean;
    allowFiltering?: boolean;
    onapply?: (proposal: ProjectPlotProfileFilterRequest) => Promise<void>;
    allowSaveSU?: boolean;
    onsureview?: (proposal: ProjectPlotProfileFilterRequest) => Promise<void>;
    contextId?: string;
    activeSU?: string;
    allowPresence?: boolean;
  } = $props();

  const IS_WEB_READONLY = typeof __VPRO_WEB_READONLY__ !== 'undefined' && __VPRO_WEB_READONLY__ === true;
  const client = $derived<ProjectPlotProfileClient | null>(
    providedClient ?? (contextId ? createStandaloneProfileClient(contextId) : null)
  );
  const closeHandler = $derived(onclosed ?? onClose);
  const effectiveAllowEditing = $derived(allowEditing && !IS_WEB_READONLY);
  const effectiveAllowCreation = $derived(allowCreation && !IS_WEB_READONLY);
  const effectiveAllowDeletion = $derived(allowDeletion && !IS_WEB_READONLY);
  const effectiveAllowSaveSU = $derived(allowSaveSU && !IS_WEB_READONLY);

  let review = $state<ValidatedProjectPlotProfileReview | null>(null);
  let reading = $state(false);
  let running = $state(false);
  let error = $state<string | null>(null);
  let lump = $state<ProfileReviewTable | null>(null);
  let lumpChoices = $state.raw<ProfileLumpChoice[]>([]);
  let selectedLumpLocation = $state('');
  let startWithAllPlots = $state(false);
  let subvarieties = $state(false);
  let result = $state<ProfileRunResult | null>(null);
  let presenceResult = $state.raw<SpeciesPresencePreview | null>(null);
  let runInput = $state<ProjectPlotProfileRunRequest | null>(null);
  let draft = $state<ProfileRulesDraft | null>(null);
  let saving = $state(false);
  let committedFailure = $state(false);
  let success = $state<string | null>(null);
  let choices = $state<ProfileRuleChoices | null>(null);
  let creation = $state<ProfileRuleCreationDraft | null>(null);
  let deletion = $state<string | null>(null);

  const activeProfileState = $derived(
    $projectState && (!contextId || $projectState.contextId === contextId) ? $projectState.plotProfile : null
  );
  const noProfileSelected = $derived(Boolean(activeProfileState && activeProfileState.source.name === 'None'));
  const profileUnavailable = $derived(Boolean(activeProfileState && !activeProfileState.available));
  const dirty = $derived(draft ? profileRulesDirty(draft) : false);
  const errors = $derived(creation ? profileCreationErrors(creation) : draft ? profileRuleErrors(draft) : []);
  const blocked = $derived(dirty || creation !== null || deletion !== null || committedFailure);
  const busy = $derived(reading || saving);
  const profileReloadKey = $derived(
    `${contextId}::${activeProfileState?.source.name ?? ''}::${activeProfileState?.source.path ?? ''}::${activeProfileState?.available ?? ''}::${effectiveAllowEditing}`
  );
  let generation = 0;
  let mounted = false;
  let lastLoadedKey = '';
  const reads = new ReadRequests();

  onMount(() => {
    mounted = true;
    lastLoadedKey = profileReloadKey;
    void reload();
  });
  $effect(() => {
    onblocked(blocked);
    onDirtyChange?.(blocked);
  });
  $effect(() => {
    onBusyChange?.(busy);
  });
  $effect(() => {
    const key = profileReloadKey;
    if (mounted && standalone && key !== lastLoadedKey && !busy && !blocked) {
      lastLoadedKey = key;
      void reload();
    }
  });
  onDestroy(() => {
    mounted = false;
    generation++;
    reads.cancelAll();
    onbusy(false);
    onblocked(false);
    onBusyChange?.(false);
    onDirtyChange?.(false);
  });

  export function getCloseState(): EditorCloseState {
    return {
      unsaved: blocked,
      busy,
      canSave: false,
      error,
      saveReason:
        'Save or Undo profile rules explicitly before closing or changing context; ordinary plot Save never writes profile rules.',
    };
  }

  export function undo() {
    if (busy || committedFailure) {
      error = 'Wait for the operation or Reload committed rules before Undo.';
      return;
    }
    creation = null;
    deletion = null;
    presenceResult = null;
    if (draft) draft = { review: draft.review, cells: {} };
    error = null;
    success = 'Profile drafts undone; no rules, counts or history changed.';
  }

  function close() {
    if (busy || blocked) {
      error = 'Save or Undo profile drafts, or Reload committed rules, before closing this review.';
      return;
    }
    closeHandler?.();
  }

  async function reload() {
    if (!client) return;
    if (busy || dirty || creation || deletion !== null) {
      error = 'Save or Undo profile drafts before reloading; raw errors were retained.';
      return;
    }
    if (noProfileSelected) {
      generation++;
      draft = null;
      choices = null;
      presenceResult = null;
      review = null;
      error = null;
      lump = null;
      result = null;
      committedFailure = false;
      success = null;
      reading = false;
      onbusy(false);
      return;
    }
    const request = ++generation;
    draft = null;
    choices = null;
    presenceResult = null;
    review = null;
    error = null;
    lump = null;
    result = null;
    reading = true;
    onbusy(true);
    try {
      const listLumpFn = client.ListProjectPlotProfileLumpTables;
      const [source, suggestions, availableLumps] = await Promise.all([
        reads.track(client.ReviewProjectPlotProfile()),
        allowEditing ? reads.track(client.ListProjectPlotProfileChoices()) : Promise.resolve(null),
        allowRun || allowEditing || allowPresence
          ? trackIfCancellable(
              reads,
              listLumpFn
                ? listLumpFn()
                : contextId
                  ? ClassificationService.ListProjectPlotProfileLumpTables(contextId)
                  : Promise.resolve(null)
            ).catch(() => null)
          : Promise.resolve(null),
      ]);
      const validated = validateProjectPlotProfileReview(source);
      const validatedChoices = suggestions ? validateProfileChoices(suggestions) : null;
      if (request === generation) {
        review = validated;
        choices = validatedChoices;
        draft = effectiveAllowEditing ? { review: validated, cells: {} } : null;
        if (Array.isArray(availableLumps) && availableLumps.length > 0) {
          lumpChoices = availableLumps;
          if (!selectedLumpLocation || !availableLumps.some((c) => c.location === selectedLumpLocation)) {
            const firstTable = availableLumps.find((c) => c.location !== 'None');
            selectedLumpLocation = firstTable ? firstTable.location : 'None';
          }
        }
        committedFailure = false;
        success = null;
      }
    } catch (cause) {
      if (request === generation) {
        error = `Project-local profile review failed; no rules, counts or filters changed: ${formatError(cause)}`;
      }
    } finally {
      if (request === generation) {
        reading = false;
        onbusy(false);
      }
    }
  }

  async function reviewLump() {
    if (!client || (!allowRun && !effectiveAllowEditing && !allowPresence) || busy || !review) return;
    if (selectedLumpLocation === 'None') {
      lump = null;
      result = null;
      presenceResult = null;
      error = null;
      return;
    }
    const request = ++generation;
    error = null;
    lump = null;
    result = null;
    presenceResult = null;
    reading = true;
    onbusy(true);
    try {
      const reviewLumpFn = client.ReviewProjectPlotProfileLumpTable;
      const rawLoader =
        selectedLumpLocation && (reviewLumpFn || contextId)
          ? reviewLumpFn
            ? reviewLumpFn(selectedLumpLocation)
            : ClassificationService.ReviewProjectPlotProfileLumpTable(contextId, selectedLumpLocation)
          : client.ReviewProjectPlotProfileLump();
      const source = validateProjectProfileLump(await trackIfCancellable(reads, rawLoader));
      if (request === generation) lump = source;
    } catch (cause) {
      if (request === generation) {
        error = `Project-local lump review failed; no definitions changed: ${formatError(cause)}`;
      }
    } finally {
      if (request === generation) {
        reading = false;
        onbusy(false);
      }
    }
  }

  async function run() {
    if (!allowRun || busy || blocked || !review) return;
    if (!client) return;
    const source = review;
    const request = ++generation;
    const activeLumpChoice = selectedLumpLocation.trim();
    const effectiveLump = activeLumpChoice === 'None' ? null : lump;
    if (activeLumpChoice === 'None' && lump !== null) lump = null;
    const input: ProjectPlotProfileRunRequest = {
      originalRules: source.rules,
      projectLump: lump,
      subvarieties,
      ...(startWithAllPlots ? { startWithAllPlots: true } : {}),
      ...(activeLumpChoice ? { lumpTable: activeLumpChoice } : {}),
    };
    if (effectiveLump !== lump) input.projectLump = effectiveLump;
    result = null;
    presenceResult = null;
    error = null;
    reading = true;
    running = true;
    onbusy(true);
    try {
      const preview = await reads.track(client.RunProjectPlotProfile(input));
      if (request === generation) {
        result = validateProfileRunResult(preview, source);
        runInput = $state.snapshot(input);
      }
    } catch (cause) {
      if (request === generation) {
        error = `Profile preview failed; no stored rules, counts or filters changed: ${formatError(cause)}`;
      }
    } finally {
      if (request === generation) {
        reading = false;
        running = false;
        onbusy(false);
      }
    }
  }

  function cancelRun() {
    generation++;
    reads.cancelAll();
    running = false;
    reading = false;
    result = null;
    onbusy(false);
    presenceResult = null;
    error = 'Profile preview cancelled; reviewed inputs retained. No stored rules, counts or filters changed.';
  }

  async function runPresence() {
    if (!allowPresence || busy || blocked || !review || subvarieties) return;
    if (!client) return;
    const request = ++generation;
    const expected = { contextId, project: review.project, table: review.table, su: activeSU };
    result = null;
    runInput = null;
    presenceResult = null;
    error = null;
    success = null;
    reading = true;
    running = true;
    onbusy(true);
    try {
      const input = $state.snapshot({ originalRules: review.rules, projectLump: lump, subvarieties: false });
      const wire = await reads.track(client.PreviewProjectProfileSpeciesPresence(input));
      if (request !== generation) return;
      const validated = await validateSpeciesPresencePreview(wire, expected);
      if (request === generation) presenceResult = validated;
    } catch (cause) {
      if (request === generation) {
        error = `Species-only preview failed; no rules, counts, navigation or SU changed: ${formatError(cause)}`;
      }
    } finally {
      if (request === generation) {
        reading = false;
        running = false;
        onbusy(false);
      }
    }
  }
</script>

<section
  class="vpro-prof-panel rounded-lg"
  class:vpro-prof-standalone={standalone}
  class:m-3={!standalone}
  class:p-3={!standalone}
  data-profile-workspace={standalone ? 'standalone' : 'embedded'}
  aria-label="Project-local plot profile review"
>
  <ProjectPlotProfileHeader
    allowEditing={effectiveAllowEditing}
    {allowRun}
    {allowPresence}
    {noProfileSelected}
    {standalone}
    {busy}
    {blocked}
    {dirty}
    hasCreationOrDeletion={creation !== null || deletion !== null}
    hasReview={review !== null}
    {running}
    {reading}
    {subvarieties}
    {success}
    onreload={() => void reload()}
    onrun={() => void run()}
    oncancelrun={cancelRun}
    onrunpresence={() => void runPresence()}
    onclose={!standalone && closeHandler ? close : undefined}
  />

  {#if profileSelection}
    <PlotProfileSelectionSection selection={profileSelection} openByDefault={noProfileSelected || profileUnavailable} />
  {/if}

  {#if noProfileSelected && !review}
    <p role="status" class="mt-3 text-sm text-vpro-ink-secondary" data-profile-none-notice>
      No plot profile is currently selected. Inspect and select a saved plot profile or create a new blank profile above
      to review rules and filter plots.
    </p>
  {/if}

  {#if error}<p role="alert" class="vpro-prof-alert mt-3">{error.replace(/(?:RuntimeError|Error):\s*/gi, '')}</p>{/if}

  {#if (allowRun || allowEditing || allowPresence) && review}
    <div class="flex flex-wrap gap-3 items-center mt-3">
      {#if lumpChoices.length > 0}
        <label class="flex gap-2 items-center text-sm">
          <span>Lump Table</span>
          <select
            class="vpro-prof-select px-2 py-1 rounded"
            disabled={busy || blocked}
            bind:value={selectedLumpLocation}
            onchange={() => {
              lump = null;
              result = null;
              presenceResult = null;
              error = null;
            }}
          >
            {#each lumpChoices as ch (`${ch.role}::${ch.location}`)}
              <option value={ch.location}>
                {ch.location === 'None' ? 'None (no lump table)' : `${ch.role}.${ch.table} (${ch.rowCount})`}
              </option>
            {/each}
          </select>
        </label>
      {/if}
      <button
        type="button"
        class="vpro-prof-btn px-3 py-2 rounded disabled:opacity-50"
        disabled={busy || selectedLumpLocation === 'None'}
        onclick={() => void reviewLump()}
      >
        Review and select project lump table
      </button>
      {#if lump}
        <span>
          {selectedLumpLocation && selectedLumpLocation !== 'None' ? selectedLumpLocation : `${review.project}_Lump`}
          explicitly selected: {lump.rows.length} physical definitions.
        </span>
        <button
          type="button"
          class="vpro-prof-btn px-3 py-2 rounded disabled:opacity-50"
          disabled={busy || blocked}
          onclick={() => {
            lump = null;
            subvarieties = false;
            result = null;
            error = null;
            presenceResult = null;
          }}
        >
          Clear lump selection
        </button>
      {/if}
      {#if allowRun}
        <label class="flex gap-2 items-center">
          <input
            type="checkbox"
            disabled={busy || blocked || (!lump && selectedLumpLocation !== 'None')}
            checked={subvarieties}
            onchange={(event) => {
              subvarieties = event.currentTarget.checked;
              result = null;
              presenceResult = null;
              error = null;
            }}
          />
          Combine source subvarieties
        </label>
        <label class="flex gap-2 items-center">
          <input
            type="checkbox"
            disabled={busy || blocked}
            bind:checked={startWithAllPlots}
            onchange={() => {
              result = null;
              error = null;
            }}
          />
          Start with all plots
        </label>
      {/if}
    </div>
  {/if}

  {#if client}
    <ProjectPlotProfileRulesSection
      {client}
      allowEditing={effectiveAllowEditing}
      allowCreation={effectiveAllowCreation}
      allowDeletion={effectiveAllowDeletion}
      {authorityBlocked}
      {busy}
      {blocked}
      {dirty}
      {errors}
      {choices}
      bind:review
      bind:draft
      bind:creation
      bind:deletion
      bind:lump
      bind:subvarieties
      bind:result
      bind:presenceResult
      bind:saving
      bind:committedFailure
      bind:error
      bind:success
      {onbusy}
      onundo={undo}
    />
  {/if}

  <ProjectPlotProfilePreviewSection
    {allowRun}
    allowEditing={effectiveAllowEditing}
    {allowPresence}
    allowSaveSU={effectiveAllowSaveSU}
    {allowFiltering}
    {busy}
    {blocked}
    {review}
    {lump}
    {result}
    {runInput}
    {presenceResult}
    bind:error
    {onapply}
    {onsureview}
  />
</section>

<style>
  .vpro-prof-panel {
    background: var(--vpro-canvas);
    border: 1px solid var(--vpro-border);
    border-top: 4px solid var(--vpro-navy);
    color: var(--vpro-ink);
  }
  .vpro-prof-standalone {
    border-top: 0;
    border-radius: 0;
    padding: 1rem;
    min-width: 0;
  }
  .vpro-prof-btn {
    background: var(--vpro-surface);
    color: var(--vpro-navy);
    border: 1px solid var(--vpro-navy);
  }
  .vpro-prof-select {
    background: var(--vpro-surface);
    color: var(--vpro-ink);
    border: 1px solid var(--vpro-border);
  }
  .vpro-prof-alert {
    color: var(--vpro-error);
    font-weight: 600;
  }
</style>
