<script lang="ts">
  import { countDiagnosticsBySeverity, type PlotDiagnosticsResult } from './lmh25Diagnostics';

  export interface BatchPlotReviewEntry {
    plotNumber: string;
    result: PlotDiagnosticsResult | null;
    error: string | null;
  }

  let {
    diagnostics = null,
    batchEntries = [],
    batchTotal = 0,
    batchRunning = false,
  }: {
    diagnostics?: PlotDiagnosticsResult | null;
    batchEntries?: readonly BatchPlotReviewEntry[];
    batchTotal?: number;
    batchRunning?: boolean;
  } = $props();

  const batchSummary = $derived.by(() => {
    let withErrors = 0;
    let withWarningsOnly = 0;
    let verified = 0;
    let failed = 0;
    for (const item of batchEntries) {
      if (item.error || !item.result) {
        failed += 1;
        continue;
      }
      const c = countDiagnosticsBySeverity(item.result.issues);
      if (c.errors > 0) withErrors += 1;
      else if (c.warnings > 0 || item.result.smrDivergent || item.result.snrDivergent) withWarningsOnly += 1;
      else verified += 1;
    }
    return { withErrors, withWarningsOnly, verified, failed };
  });

  const flaggedBatchEntries = $derived(
    batchEntries.filter((item) => {
      if (item.error || !item.result) return true;
      const c = countDiagnosticsBySeverity(item.result.issues);
      return c.errors > 0 || c.warnings > 0 || item.result.smrDivergent || item.result.snrDivergent;
    })
  );
</script>

<div class="lmh25-drawer" data-lmh25-review-drawer>
  {#if diagnostics}
    <div class="drawer-col">
      <h4>Plot {diagnostics.plotNumber} — Pedon, Horizon &amp; Substrate Findings ({diagnostics.issues.length})</h4>
      {#if diagnostics.issues.length === 0}
        <p class="ok-note">
          All upland/wetland horizon depth signs, contiguity, von Post Table 2.23 bounds, and substrates pass LMH25
          checks.
        </p>
      {:else}
        <ul class="issue-list">
          {#each diagnostics.issues as iss, idx (iss.code + ':' + idx)}
            <li class={`sev-${iss.severity}`}>
              <strong>[{iss.severity.toUpperCase()}] {iss.code}</strong>: {iss.message}
              <span class="ref-cite">({iss.lmh25Ref})</span>
            </li>
          {/each}
        </ul>
      {/if}
    </div>

    <div class="drawer-col">
      <h4>Keys 9.3, 9.4 (rSMR) &amp; 9.6 (rSNR) Decision Trace</h4>
      {#if diagnostics.smrTrace.length === 0 && diagnostics.snrTrace.length === 0}
        <p class="muted-note">No key trace steps returned for this plot.</p>
      {:else}
        <ul class="trace-list">
          {#each [...diagnostics.smrTrace, ...diagnostics.snrTrace] as step, idx (step.key + ':' + idx)}
            <li>
              <span class="trace-key">Key {step.key}</span>
              <strong>{step.step}:</strong>
              {step.condition} -&gt; <strong>{step.outcome}</strong>
            </li>
          {/each}
        </ul>
      {/if}
    </div>
  {/if}

  {#if batchEntries.length > 0 || batchRunning}
    <div class="drawer-col drawer-col-full" data-lmh25-batch-results>
      <h4>
        Project Plot Review ({batchEntries.length}{batchTotal > 0 ? ` / ${batchTotal}` : ''} checked{batchRunning
          ? ' — running...'
          : ''})
      </h4>
      <div class="batch-summary-strip">
        <span class="batch-pill batch-pill-ok">Verified: {batchSummary.verified}</span>
        <span class="batch-pill batch-pill-warn">Warnings / Divergent: {batchSummary.withWarningsOnly}</span>
        <span class="batch-pill batch-pill-err">Errors: {batchSummary.withErrors}</span>
        {#if batchSummary.failed > 0}
          <span class="batch-pill batch-pill-err">Read Errors: {batchSummary.failed}</span>
        {/if}
      </div>
      {#if flaggedBatchEntries.length === 0 && !batchRunning}
        <p class="ok-note">No LMH25 issues or edatopic divergences found across reviewed plots.</p>
      {:else if flaggedBatchEntries.length > 0}
        <ul class="batch-list">
          {#each flaggedBatchEntries as entry (entry.plotNumber)}
            <li class="batch-item">
              <div class="batch-item-head">
                <strong class="batch-plot-code">Plot {entry.plotNumber}</strong>
                {#if entry.error}
                  <span class="sev-error">{entry.error}</span>
                {:else if entry.result}
                  {@const c = countDiagnosticsBySeverity(entry.result.issues)}
                  <span class="batch-counts">
                    {c.errors} error(s), {c.warnings} warning(s)
                    {#if entry.result.smrDivergent}
                      · Keyed rSMR {entry.result.keyedSmr} vs {entry.result.fieldSmr || 'blank'}
                    {/if}
                    {#if entry.result.snrDivergent}
                      · Keyed rSNR {entry.result.keyedSnr} vs {entry.result.fieldSnr || 'blank'}
                    {/if}
                  </span>
                {/if}
              </div>
              {#if entry.result && entry.result.issues.length > 0}
                <ul class="issue-list">
                  {#each entry.result.issues as iss, idx (`${entry.plotNumber}:${iss.code}:${idx}`)}
                    <li class={`sev-${iss.severity}`}>
                      <strong>[{iss.severity.toUpperCase()}] {iss.code}</strong>: {iss.message}
                      <span class="ref-cite">({iss.lmh25Ref})</span>
                    </li>
                  {/each}
                </ul>
              {/if}
            </li>
          {/each}
        </ul>
      {/if}
    </div>
  {/if}
</div>

<style>
  .lmh25-drawer {
    margin-top: 0.65rem;
    padding-top: 0.65rem;
    border-top: 1px solid var(--vpro-border);
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(min(100%, 280px), 1fr));
    gap: 0.9rem;
    font-size: 0.8rem;
    min-width: 0;
  }
  .drawer-col {
    min-width: 0;
  }
  .drawer-col-full {
    grid-column: 1 / -1;
  }
  .lmh25-drawer h4 {
    margin: 0 0 0.4rem;
    color: var(--vpro-navy);
    font-size: 0.83rem;
  }
  .issue-list,
  .trace-list {
    margin: 0;
    padding-left: 1.1rem;
    display: grid;
    gap: 0.25rem;
  }
  .sev-error {
    color: var(--vpro-error-ink);
    font-weight: 600;
  }
  .sev-warning {
    color: var(--vpro-warning-ink);
  }
  .sev-info {
    color: var(--vpro-info);
  }
  .ref-cite {
    color: var(--vpro-ink-muted);
    font-size: 0.74rem;
  }
  .trace-key {
    background: var(--vpro-navy-tint);
    border: 1px solid var(--vpro-info);
    color: var(--vpro-navy);
    padding: 0.05rem 0.32rem;
    border-radius: 3px;
    font-weight: 600;
    margin-right: 0.25rem;
  }
  .ok-note {
    color: var(--vpro-success-ink);
    margin: 0;
    font-weight: 600;
  }
  .muted-note {
    color: var(--vpro-ink-muted);
    margin: 0;
  }
  .batch-summary-strip {
    display: flex;
    flex-wrap: wrap;
    gap: 0.4rem;
    margin-bottom: 0.5rem;
  }
  .batch-pill {
    padding: 0.12rem 0.45rem;
    border-radius: 3px;
    font-size: 0.74rem;
    font-weight: 600;
    border: 1px solid var(--vpro-border);
    background: var(--vpro-surface);
  }
  .batch-pill-ok {
    border-color: var(--vpro-success);
    color: var(--vpro-success-ink);
  }
  .batch-pill-warn {
    border-color: var(--vpro-warning-border);
    background: var(--vpro-warning-bg);
    color: var(--vpro-warning-ink);
  }
  .batch-pill-err {
    border-color: var(--vpro-error-border);
    background: var(--vpro-error-bg);
    color: var(--vpro-error-ink);
  }
  .batch-list {
    list-style: none;
    margin: 0;
    padding: 0;
    display: grid;
    gap: 0.45rem;
    max-height: 240px;
    overflow-y: auto;
  }
  .batch-item {
    border: 1px solid var(--vpro-border);
    border-radius: 4px;
    background: var(--vpro-surface);
    padding: 0.4rem 0.55rem;
  }
  .batch-item-head {
    display: flex;
    flex-wrap: wrap;
    align-items: baseline;
    gap: 0.45rem;
    margin-bottom: 0.2rem;
  }
  .batch-plot-code {
    font-family: var(--vpro-font-mono, monospace);
    color: var(--vpro-navy);
  }
  .batch-counts {
    font-size: 0.74rem;
    color: var(--vpro-ink-secondary);
  }
</style>
