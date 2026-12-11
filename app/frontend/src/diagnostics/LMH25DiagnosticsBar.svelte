<script lang="ts">
  import { onDestroy } from 'svelte';
  import { ContextService } from '../../bindings/github.com/boostao/vpro/app';
  import { formatError } from '../shared/readRequests';
  import { notifications } from '../shell/notificationService.svelte';
  import LMH25ReviewDrawer, { type BatchPlotReviewEntry } from './LMH25ReviewDrawer.svelte';
  import { readLivePlotDiagnosticsSnapshot } from './lmh25DraftBridge';
  import {
    countDiagnosticsBySeverity,
    defaultLMH25DiagnosticsPort,
    formatHumusComparison,
    normalizeDiagnosticsWire,
    substrateProgressPercent,
    substrateStatusLabel,
    type LMH25DiagnosticsPort,
    type PlotDiagnosticsResult,
  } from './lmh25Diagnostics';

  let {
    contextId = '',
    plotNumber = '',
    header = null,
    humus = [],
    mineral = [],
    waitForDraft = false,
    port = defaultLMH25DiagnosticsPort,
    onApplyHumusThickness,
    onApplyKeyedSMR,
    onApplyKeyedSNR,
  }: {
    contextId?: string;
    plotNumber?: string;
    header?: Record<string, unknown> | null;
    humus?: Record<string, unknown>[];
    mineral?: Record<string, unknown>[];
    waitForDraft?: boolean;
    port?: LMH25DiagnosticsPort;
    onApplyHumusThickness?: (value: number) => void;
    onApplyKeyedSMR?: (smrCode: string) => void;
    onApplyKeyedSNR?: (snrCode: string) => void;
  } = $props();

  let busy = $state(false);
  let batchBusy = $state(false);
  let error = $state('');
  let diagnostics = $state.raw<PlotDiagnosticsResult | null>(null);
  let batchEntries = $state.raw<BatchPlotReviewEntry[]>([]);
  let batchTotal = $state(0);
  let detailsOpen = $state(false);
  let generation = 0;
  let lastOwnerKey = '';
  let lastNotifiedSignature = '';

  function cancel() {
    generation++;
    busy = false;
    batchBusy = false;
  }

  // Clear stale review results when switching plot or project context — NEVER auto-run RPCs on keystrokes!
  $effect(() => {
    const ownerKey = `${contextId}\u0000${plotNumber}`;
    if (ownerKey !== lastOwnerKey) {
      lastOwnerKey = ownerKey;
      generation++;
      busy = false;
      batchBusy = false;
      error = '';
      diagnostics = null;
      batchEntries = [];
      batchTotal = 0;
      detailsOpen = false;
      lastNotifiedSignature = '';
    }
  });

  const counts = $derived.by(() => countDiagnosticsBySeverity(diagnostics?.issues));
  const substratePct = $derived.by(() => substrateProgressPercent(diagnostics?.substrateSum ?? null));
  const substrateLabel = $derived.by(() => substrateStatusLabel(diagnostics));
  const humusSummary = $derived.by(() => formatHumusComparison(diagnostics));
  const allVerified = $derived.by(
    () =>
      !!diagnostics &&
      counts.errors === 0 &&
      counts.warnings === 0 &&
      !diagnostics.smrDivergent &&
      !diagnostics.snrDivergent &&
      (diagnostics.substratePopulated === 0 || diagnostics.substrateValid)
  );

  const matchingHeader = $derived.by(() => {
    if (!header) return null;
    if (waitForDraft && plotNumber) {
      const headerPlot = typeof header.plotNumber === 'string' ? header.plotNumber : '';
      if (headerPlot !== plotNumber) return null;
    }
    return header;
  });

  const canReviewCurrent = $derived(!busy && !batchBusy && Boolean((contextId && plotNumber) || matchingHeader));

  const canReviewBatch = $derived(
    !busy && !batchBusy && Boolean(contextId) && typeof ContextService?.ListPlots === 'function'
  );

  const hasDrawerContent = $derived(Boolean(diagnostics || batchEntries.length > 0 || batchBusy));

  export async function evaluateCurrent() {
    const reqGen = ++generation;
    const owner = contextId;
    const targetPlot = plotNumber;
    error = '';
    busy = true;
    try {
      let raw: PlotDiagnosticsResult;
      const liveSnapshot = readLivePlotDiagnosticsSnapshot(owner, targetPlot);
      if (liveSnapshot) {
        raw = await port.evaluatePlotDiagnostics(liveSnapshot.header, liveSnapshot.humus, liveSnapshot.mineral);
      } else if (matchingHeader && Object.keys(matchingHeader).length > 1) {
        const headerSnap = $state.snapshot(matchingHeader);
        const humusSnap = $state.snapshot(humus);
        const mineralSnap = $state.snapshot(mineral);
        raw = await port.evaluatePlotDiagnostics(headerSnap, humusSnap, mineralSnap);
      } else if (owner && targetPlot) {
        raw = await port.evaluateStoredPlotDiagnostics(owner, targetPlot);
      } else if (matchingHeader) {
        const headerSnap = $state.snapshot(matchingHeader);
        raw = await port.evaluatePlotDiagnostics(headerSnap, $state.snapshot(humus), $state.snapshot(mineral));
      } else {
        busy = false;
        return;
      }
      if (reqGen !== generation || owner !== contextId || targetPlot !== plotNumber) return;
      const validated = normalizeDiagnosticsWire(raw);
      if (reqGen !== generation || owner !== contextId || targetPlot !== plotNumber) return;
      diagnostics = validated;
      if (validated.issues.length > 0 || validated.smrDivergent || validated.snrDivergent) {
        detailsOpen = true;
      }
      if (
        validated.smrDivergent ||
        validated.snrDivergent ||
        validated.issues.some((i) => i.severity === 'error' || i.severity === 'warning')
      ) {
        const sig = [
          validated.plotNumber,
          validated.smrDivergent ? `${validated.keyedSmr}:${validated.fieldSmr}` : '',
          validated.snrDivergent ? `${validated.keyedSnr}:${validated.fieldSnr}` : '',
          validated.issues.map((i) => i.code).join(','),
        ].join('|');
        if (sig !== lastNotifiedSignature) {
          lastNotifiedSignature = sig;
          const parts: string[] = [];
          if (validated.smrDivergent) {
            parts.push(`Keyed rSMR ${validated.keyedSmr} vs Field ${validated.fieldSmr || 'blank'}`);
          }
          if (validated.snrDivergent) {
            parts.push(`Keyed rSNR ${validated.keyedSnr} vs Field ${validated.fieldSnr || 'blank'}`);
          }
          if (validated.issues.length > 0) {
            parts.push(`${validated.issues.length} pedon/substrate finding(s)`);
          }
          notifications.push({
            severity: validated.issues.some((i) => i.severity === 'error') ? 'error' : 'warning',
            category: 'lmh25',
            source: `LMH25 · Plot ${validated.plotNumber}`,
            title: `LMH25 review notes for Plot ${validated.plotNumber}`,
            message: parts.join(' · '),
            toast: false,
          });
        }
      }
    } catch (cause) {
      if (reqGen === generation) error = formatError(cause);
    } finally {
      if (reqGen === generation) busy = false;
    }
  }

  async function evaluateProjectBatch() {
    if (!contextId || typeof ContextService?.ListPlots !== 'function') return;
    const reqGen = ++generation;
    const owner = contextId;
    error = '';
    batchBusy = true;
    batchEntries = [];
    batchTotal = 0;
    detailsOpen = true;
    try {
      const page = await ContextService.ListPlots(0, 200);
      if (reqGen !== generation || owner !== contextId) return;
      const plots = (page?.plots ?? []).map((p) => p.plotNumber).filter(Boolean);
      batchTotal = plots.length;
      if (plots.length === 0) {
        batchBusy = false;
        return;
      }
      const collected: BatchPlotReviewEntry[] = [];
      for (const pNum of plots) {
        if (reqGen !== generation || owner !== contextId) return;
        try {
          const live = readLivePlotDiagnosticsSnapshot(owner, pNum);
          const raw = live
            ? await port.evaluatePlotDiagnostics(live.header, live.humus, live.mineral)
            : await port.evaluateStoredPlotDiagnostics(owner, pNum);
          if (reqGen !== generation || owner !== contextId) return;
          collected.push({ plotNumber: pNum, result: normalizeDiagnosticsWire(raw), error: null });
        } catch (cause) {
          if (reqGen !== generation || owner !== contextId) return;
          collected.push({ plotNumber: pNum, result: null, error: formatError(cause) });
        }
        batchEntries = collected.slice();
      }
    } catch (cause) {
      if (reqGen === generation) error = formatError(cause);
    } finally {
      if (reqGen === generation) batchBusy = false;
    }
  }

  onDestroy(cancel);
</script>

<aside class="lmh25-bar" data-lmh25-diagnostics aria-label="LMH25 (2023) On-Demand Plot Review">
  <div class="lmh25-summary-row">
    <div class="lmh25-brand">
      <span class="lmh25-tag">LMH25 (2023)</span>
      <strong>Plot Review</strong>
      {#if !diagnostics && !batchBusy && batchEntries.length === 0}
        <span class="lmh25-idle-hint">On-demand check — save incomplete plots anytime.</span>
      {/if}
    </div>

    {#if diagnostics}
      <div class="lmh25-chips">
        <span
          class="chip"
          class:verified={allVerified}
          class:divergent={!allVerified && (counts.errors > 0 || counts.warnings > 0)}
          data-lmh25-status-badge
        >
          {#if allVerified}
            <strong class="verified-flag" data-lmh25-verified-badge>LMH25 Verified</strong>
          {:else}
            <strong class="error-flag" data-lmh25-alert-badge>
              {counts.errors} Errors / {counts.warnings} Warnings
            </strong>
          {/if}
        </span>

        <span class="chip" class:divergent={diagnostics.smrDivergent} data-smr-badge>
          Keyed rSMR: <strong>{diagnostics.keyedSmr || 'N/A'}</strong>
          {#if diagnostics.fieldSmr}
            (Field: {diagnostics.fieldSmr})
          {/if}
          {#if diagnostics.smrDivergent}
            <strong class="alert-flag">Diverges &gt;=2</strong>
          {/if}
          {#if onApplyKeyedSMR && diagnostics.keyedSmrClass !== null}
            <button
              type="button"
              class="chip-action"
              onclick={() => onApplyKeyedSMR!(String(diagnostics!.keyedSmrClass))}
            >
              Apply {diagnostics.keyedSmrClass}
            </button>
          {/if}
        </span>

        <span class="chip" class:divergent={diagnostics.snrDivergent} data-snr-badge>
          Keyed rSNR: <strong>{diagnostics.keyedSnr || 'N/A'}</strong>
          {#if diagnostics.fieldSnr}
            (Field: {diagnostics.fieldSnr})
          {/if}
          {#if diagnostics.snrDivergent}
            <strong class="alert-flag">Diverges &gt;=2</strong>
          {/if}
          {#if onApplyKeyedSNR && diagnostics.keyedSnr}
            <button
              type="button"
              class="chip-action"
              onclick={() => onApplyKeyedSNR!(diagnostics!.keyedSnr.slice(0, 1))}
            >
              Apply {diagnostics.keyedSnr.slice(0, 1)}
            </button>
          {/if}
        </span>

        <span class="chip" data-humus-badge>
          Humus: <strong>{humusSummary}</strong>
          {#if onApplyHumusThickness && diagnostics.derivedHumusThickness !== null && (diagnostics.headerHumusThickness === null || (diagnostics.humusThicknessDiff !== null && Math.abs(diagnostics.humusThicknessDiff) > 0.05))}
            <button
              type="button"
              class="chip-action"
              onclick={() => onApplyHumusThickness!(diagnostics!.derivedHumusThickness!)}
            >
              Use {diagnostics.derivedHumusThickness} cm
            </button>
          {/if}
        </span>

        <span
          class="chip"
          class:divergent={!diagnostics.substrateValid && diagnostics.substratePopulated > 0}
          data-substrate-badge
        >
          Substrates: <strong>{substrateLabel}</strong>
          <span
            class="substrate-meter"
            role="progressbar"
            aria-valuemin={0}
            aria-valuemax={100}
            aria-valuenow={substratePct}
          >
            <span class="substrate-fill" class:invalid={!diagnostics.substrateValid} style={`width: ${substratePct}%`}
            ></span>
          </span>
        </span>
      </div>
    {/if}

    <div class="lmh25-controls">
      <button
        type="button"
        class="bcgov-btn"
        data-lmh25-review-plot
        disabled={!canReviewCurrent}
        onclick={() => void evaluateCurrent()}
      >
        {busy ? 'Reviewing Plot...' : 'Review Plot'}
      </button>
      {#if batchBusy}
        <button type="button" class="bcgov-btn-outline" data-lmh25-cancel-batch onclick={cancel}>
          Stop Review ({batchEntries.length}/{batchTotal || '…'})
        </button>
      {:else if canReviewBatch}
        <button
          type="button"
          class="bcgov-btn-outline"
          data-lmh25-review-batch
          onclick={() => void evaluateProjectBatch()}
        >
          Review Plots
        </button>
      {/if}
      {#if hasDrawerContent}
        <button
          type="button"
          class="bcgov-btn-outline"
          data-lmh25-toggle-drawer
          aria-expanded={detailsOpen}
          onclick={() => (detailsOpen = !detailsOpen)}
        >
          {detailsOpen
            ? 'Hide Review'
            : diagnostics
              ? `Issues (${counts.errors + counts.warnings}) & Key Trace`
              : `Show Review (${batchEntries.length})`}
        </button>
      {/if}
    </div>
  </div>

  {#if error}
    <p class="error" role="alert">{error}</p>
  {/if}

  {#if hasDrawerContent && detailsOpen}
    <LMH25ReviewDrawer {diagnostics} {batchEntries} {batchTotal} batchRunning={batchBusy} />
  {/if}
</aside>

<style>
  .lmh25-bar {
    background: var(--vpro-surface-subtle);
    border: 1px solid var(--vpro-border);
    border-left: 5px solid var(--vpro-navy);
    border-radius: 4px;
    padding: 0.55rem 0.85rem;
    margin-bottom: 0.65rem;
    color: var(--vpro-ink);
    min-width: 0;
  }
  .lmh25-summary-row {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    justify-content: space-between;
    gap: 0.6rem;
  }
  .lmh25-brand {
    display: inline-flex;
    align-items: center;
    flex-wrap: wrap;
    gap: 0.45rem;
    color: var(--vpro-navy);
    font-size: 0.84rem;
  }
  .lmh25-idle-hint {
    color: var(--vpro-ink-muted);
    font-size: 0.76rem;
    font-weight: 400;
  }
  .lmh25-tag {
    background: var(--vpro-navy);
    color: var(--vpro-gold);
    padding: 0.14rem 0.42rem;
    border-radius: 3px;
    font-size: 0.7rem;
    font-weight: 700;
    letter-spacing: 0.04em;
  }
  .lmh25-chips {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(min(100%, 170px), auto));
    gap: 0.4rem;
    align-items: center;
    min-width: 0;
    font-variant-numeric: tabular-nums;
  }
  .chip {
    display: inline-flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 0.35rem;
    background: var(--vpro-surface);
    border: 1px solid var(--vpro-border);
    border-radius: 4px;
    padding: 0.22rem 0.5rem;
    font-size: 0.78rem;
    color: var(--vpro-ink);
    max-width: 100%;
  }
  .chip.verified {
    border-color: var(--vpro-success);
    background: var(--vpro-surface);
    color: var(--vpro-forest);
  }
  .chip.divergent {
    background: var(--vpro-warning-bg);
    border-color: var(--vpro-warning-border);
    color: var(--vpro-warning-ink);
    border-left: 3px solid var(--vpro-error);
  }
  .alert-flag {
    background: var(--vpro-gold);
    color: var(--vpro-navy);
    padding: 0.05rem 0.35rem;
    border-radius: 3px;
    font-size: 0.7rem;
  }
  .error-flag {
    background: var(--vpro-error);
    color: var(--vpro-surface);
    padding: 0.05rem 0.35rem;
    border-radius: 3px;
    font-size: 0.7rem;
  }
  .verified-flag {
    background: var(--vpro-success);
    color: var(--vpro-surface);
    padding: 0.05rem 0.35rem;
    border-radius: 3px;
    font-size: 0.7rem;
  }
  .chip-action {
    background: var(--vpro-navy);
    color: var(--vpro-surface);
    border: 0;
    border-radius: 3px;
    padding: 0.14rem 0.42rem;
    font-size: 0.72rem;
    font-weight: 600;
    cursor: pointer;
  }
  .chip-action:hover {
    background: var(--vpro-navy-dark);
  }
  .substrate-meter {
    width: 52px;
    height: 8px;
    background: var(--vpro-border);
    border-radius: 4px;
    overflow: hidden;
    display: inline-block;
  }
  .substrate-fill {
    display: block;
    height: 100%;
    background: var(--vpro-forest);
  }
  .substrate-fill.invalid {
    background: var(--vpro-error);
  }
  .lmh25-controls {
    display: flex;
    flex-wrap: wrap;
    gap: 0.4rem;
  }
  .bcgov-btn {
    min-height: 2.1rem;
    background: var(--vpro-navy);
    color: var(--vpro-surface);
    border: 1px solid var(--vpro-navy);
    border-radius: 4px;
    padding: 0.3rem 0.68rem;
    font-size: 0.78rem;
    font-weight: 600;
    cursor: pointer;
  }
  .bcgov-btn:hover:not(:disabled) {
    background: var(--vpro-navy-dark);
    border-color: var(--vpro-navy-dark);
  }
  .bcgov-btn:disabled {
    opacity: 0.5;
    cursor: not-allowed;
  }
  .bcgov-btn-outline {
    min-height: 2.1rem;
    background: var(--vpro-surface);
    color: var(--vpro-navy);
    border: 1px solid var(--vpro-navy);
    border-radius: 4px;
    padding: 0.3rem 0.68rem;
    font-size: 0.78rem;
    font-weight: 600;
    cursor: pointer;
  }
  .bcgov-btn-outline:hover:not(:disabled) {
    background: var(--vpro-canvas);
  }
  .error {
    color: var(--vpro-error-ink);
    font-weight: 600;
    margin: 0.45rem 0 0;
    font-size: 0.8rem;
  }
  @media (pointer: coarse) {
    .bcgov-btn,
    .bcgov-btn-outline,
    .chip-action {
      min-height: 44px;
    }
  }
</style>
