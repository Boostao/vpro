<script lang="ts">
  import { untrack } from 'svelte';
  import { Check, ChevronUp, Copy, Download, ExternalLink, Scale, X } from '@lucide/svelte';
  import {
    BECMASTER_DOWNLOAD_FORMATS,
    BECMasterHttpError,
    downloadBECMasterSubset,
    formatByteSize,
    type BECMasterDownloadFormat,
    type BECMasterDownloadResponse,
  } from './webBECMasterFilter';
  import {
    DEFAULT_BECMASTER_CITATION,
    DEFAULT_LICENCE_NAME,
    DEFAULT_LICENCE_URL,
    formatWebDownloadFeedback,
    type WebMetaResponse,
  } from './webMeta';

  let {
    contextId,
    matchedCount,
    totalPlots,
    plotNumbers,
    meta,
    initialLicenceOpen = false,
  }: {
    contextId: string;
    matchedCount: number;
    totalPlots: number;
    plotNumbers: readonly string[];
    meta: WebMetaResponse | null;
    initialLicenceOpen?: boolean;
  } = $props();

  let dockEl = $state<HTMLElement | undefined>(undefined);
  let selectedFormat = $state<BECMasterDownloadFormat>('vpro64');
  let downloading = $state(false);
  let errorMsg = $state('');
  let busyNotice = $state('');
  let lastDownload = $state<BECMasterDownloadResponse | null>(null);
  let licenceOpen = $state(untrack(() => initialLicenceOpen));
  let citationCopied = $state(false);

  const selectedFormatInfo = $derived(
    BECMASTER_DOWNLOAD_FORMATS.find((f) => f.id === selectedFormat) ?? BECMASTER_DOWNLOAD_FORMATS[0]
  );

  const licenceName = $derived(meta?.licenceName || DEFAULT_LICENCE_NAME);
  const licenceUrl = $derived(meta?.licenceUrl || DEFAULT_LICENCE_URL);
  const citation = $derived(meta?.citation || DEFAULT_BECMASTER_CITATION);

  async function handleDownload() {
    if (downloading || matchedCount <= 0 || plotNumbers.length === 0) return;
    downloading = true;
    errorMsg = '';
    busyNotice = '';
    lastDownload = null;
    try {
      const resp = await downloadBECMasterSubset({
        contextId,
        format: selectedFormat,
        plotNumbers: [...plotNumbers],
      });
      lastDownload = resp;
    } catch (cause) {
      const fallback =
        cause instanceof Error && cause.message
          ? `Could not prepare download: ${cause.message}`
          : 'Could not prepare download. Please try again.';
      const msg = formatWebDownloadFeedback(cause, fallback);
      if (cause instanceof BECMasterHttpError && cause.isBusy) {
        busyNotice = msg;
      } else {
        errorMsg = msg;
      }
    } finally {
      downloading = false;
    }
  }

  function dismissToast() {
    busyNotice = '';
    errorMsg = '';
    lastDownload = null;
  }

  async function copyCitation() {
    if (typeof navigator === 'undefined' || !navigator.clipboard?.writeText) return;
    try {
      await navigator.clipboard.writeText(citation);
      citationCopied = true;
      setTimeout(() => {
        citationCopied = false;
      }, 2000);
    } catch {
      // Clipboard API unavailable in restricted context
    }
  }

  function handleWindowPointerDown(event: MouseEvent) {
    if (!licenceOpen || !dockEl) return;
    const target = event.target as Node | null;
    if (target && !dockEl.contains(target)) {
      licenceOpen = false;
    }
  }

  function handleWindowKeydown(event: KeyboardEvent) {
    if (licenceOpen && event.key === 'Escape' && !event.defaultPrevented) {
      event.preventDefault();
      licenceOpen = false;
    }
  }
</script>

<svelte:window onmousedown={handleWindowPointerDown} onkeydown={handleWindowKeydown} />

<section bind:this={dockEl} class="web-download-dock-wrap" aria-label="Download Selected Data" data-web-download-card>
  {#if licenceOpen}
    <div
      id="web-dl-licence-popover"
      class="web-dl-popover"
      role="dialog"
      aria-label="Open Government Licence and Suggested Citation"
      data-web-licence-block
    >
      <div class="web-dl-popover-head">
        <div class="web-dl-popover-title">
          <Scale size={14} aria-hidden="true" />
          <span>Data Licence &amp; Citation</span>
        </div>
        <button
          type="button"
          class="web-dl-icon-btn"
          aria-label="Close licence and citation details"
          onclick={() => (licenceOpen = false)}
        >
          <X size={14} aria-hidden="true" />
        </button>
      </div>

      <div class="web-dl-popover-body">
        <div class="web-dl-popover-row">
          <span class="web-dl-popover-label">Data Licence</span>
          <a
            href={licenceUrl}
            target="_blank"
            rel="noopener noreferrer"
            class="web-dl-licence-link"
            data-web-licence-link
          >
            <span>{licenceName}</span>
            <ExternalLink size={12} aria-hidden="true" />
          </a>
        </div>

        <div class="web-dl-popover-row">
          <div class="web-dl-citation-head">
            <span class="web-dl-popover-label">Suggested Citation</span>
            <button
              type="button"
              class="web-dl-copy-btn"
              onclick={copyCitation}
              title="Copy formal BECMaster citation"
              data-copy-citation-btn
            >
              {#if citationCopied}
                <Check size={12} aria-hidden="true" />
                <span>Copied</span>
              {:else}
                <Copy size={12} aria-hidden="true" />
                <span>Copy Citation</span>
              {/if}
            </button>
          </div>
          <p class="web-dl-citation" data-web-citation-text>{citation}</p>
        </div>

        <p class="web-dl-format-note">
          <strong>{selectedFormatInfo.label}:</strong>
          {selectedFormatInfo.description}
        </p>
      </div>
    </div>
  {/if}

  {#if busyNotice}
    <div class="web-dl-toast web-dl-busy" role="status" data-web-download-busy>
      <span>{busyNotice}</span>
      <button type="button" class="web-dl-toast-close" aria-label="Dismiss notice" onclick={dismissToast}>
        <X size={13} aria-hidden="true" />
      </button>
    </div>
  {:else if errorMsg}
    <div class="web-dl-toast web-dl-error" role="alert" data-web-download-error>
      <span>{errorMsg}</span>
      <button type="button" class="web-dl-toast-close" aria-label="Dismiss error" onclick={dismissToast}>
        <X size={13} aria-hidden="true" />
      </button>
    </div>
  {:else if lastDownload}
    <div class="web-dl-toast web-dl-success" role="status" data-web-download-success>
      <span>
        Ready: <strong class="web-dl-mono">{lastDownload.filename}</strong> ({lastDownload.plotCount.toLocaleString()}
        plots, {formatByteSize(lastDownload.bytes)}).
      </span>
      <button type="button" class="web-dl-toast-close" aria-label="Dismiss message" onclick={dismissToast}>
        <X size={13} aria-hidden="true" />
      </button>
    </div>
  {/if}

  <div class="web-download-dock">
    <div class="web-dl-count tabular-nums" data-web-selected-count>
      <strong>{matchedCount.toLocaleString()}</strong> of {totalPlots.toLocaleString()} plots selected
    </div>

    <span class="web-dl-sep" aria-hidden="true"></span>

    <label class="web-dl-format-field">
      <span class="sr-only">Download format</span>
      <select
        class="web-dl-select"
        bind:value={selectedFormat}
        disabled={downloading}
        title={selectedFormatInfo.description}
        data-web-download-format
      >
        {#each BECMASTER_DOWNLOAD_FORMATS as fmt (fmt.id)}
          <option value={fmt.id}>{fmt.label}</option>
        {/each}
      </select>
    </label>

    <button
      type="button"
      class="web-dl-btn"
      disabled={downloading || matchedCount === 0 || plotNumbers.length === 0}
      onclick={handleDownload}
      data-web-download-btn
    >
      <Download size={14} aria-hidden="true" />
      <span>{downloading ? 'Preparing...' : 'Download'}</span>
    </button>

    <button
      type="button"
      class="web-dl-licence-toggle"
      class:is-open={licenceOpen}
      aria-expanded={licenceOpen}
      aria-controls="web-dl-licence-popover"
      onclick={() => (licenceOpen = !licenceOpen)}
      title="View Open Government Licence – BC and Suggested Citation"
      data-web-licence-toggle
    >
      <Scale size={13} aria-hidden="true" />
      <span>Licence &amp; Citation</span>
      <ChevronUp size={13} class={licenceOpen ? 'web-dl-chev-open' : ''} aria-hidden="true" />
    </button>
  </div>
</section>

<style>
  .web-download-dock-wrap {
    position: relative;
    display: flex;
    flex-direction: column;
    align-items: flex-end;
    gap: 6px;
    max-width: 100%;
    font-family: var(--vpro-font-sans);
    color: var(--vpro-ink);
  }

  .web-download-dock {
    display: inline-flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 8px;
    padding: 6px 10px;
    background: var(--vpro-surface);
    border: 1px solid var(--vpro-border-strong);
    border-left: 4px solid var(--vpro-gold);
    border-radius: var(--vpro-radius-md);
    box-shadow: var(--vpro-shadow-lg);
    max-width: 100%;
  }

  .web-dl-count {
    font-size: 12.5px;
    color: var(--vpro-navy);
    white-space: nowrap;
  }

  .web-dl-sep {
    width: 1px;
    height: 18px;
    background: var(--vpro-border);
    flex-shrink: 0;
  }

  .web-dl-format-field {
    display: inline-flex;
    align-items: center;
  }

  .web-dl-select {
    height: 30px;
    padding: 0 8px;
    border-radius: var(--vpro-radius-sm);
    border: 1px solid var(--vpro-border-strong);
    background: var(--vpro-surface);
    font-family: var(--vpro-font-sans);
    font-size: 12px;
    font-weight: 600;
    color: var(--vpro-ink);
    cursor: pointer;
  }

  .web-dl-btn {
    display: inline-flex;
    align-items: center;
    gap: 5px;
    height: 30px;
    padding: 0 11px;
    border-radius: var(--vpro-radius-sm);
    border: 1px solid var(--vpro-navy);
    background: var(--vpro-navy);
    color: var(--vpro-surface);
    font-family: var(--vpro-font-sans);
    font-size: 12px;
    font-weight: 700;
    cursor: pointer;
    white-space: nowrap;
  }

  .web-dl-btn:hover:not(:disabled) {
    background: var(--vpro-navy-hover);
  }

  .web-dl-btn:disabled {
    opacity: 0.5;
    cursor: not-allowed;
  }

  .web-dl-licence-toggle {
    display: inline-flex;
    align-items: center;
    gap: 4px;
    height: 30px;
    padding: 0 8px;
    border-radius: var(--vpro-radius-sm);
    border: 1px solid var(--vpro-border);
    background: var(--vpro-canvas);
    color: var(--vpro-navy);
    font-family: var(--vpro-font-sans);
    font-size: 11.5px;
    font-weight: 700;
    cursor: pointer;
    white-space: nowrap;
  }

  .web-dl-licence-toggle:hover {
    background: var(--vpro-navy-tint);
    border-color: var(--vpro-navy);
  }

  .web-dl-licence-toggle.is-open {
    background: var(--vpro-navy);
    border-color: var(--vpro-navy);
    color: var(--vpro-surface);
  }

  :global(.web-dl-chev-open) {
    transform: rotate(180deg);
  }

  .web-dl-select:focus-visible,
  .web-dl-btn:focus-visible,
  .web-dl-licence-toggle:focus-visible,
  .web-dl-copy-btn:focus-visible,
  .web-dl-icon-btn:focus-visible,
  .web-dl-toast-close:focus-visible {
    outline: 2px solid var(--vpro-focus-ring);
    outline-offset: 1px;
  }

  .web-dl-toast {
    display: inline-flex;
    align-items: center;
    gap: 8px;
    max-width: min(520px, calc(100vw - 24px));
    padding: 6px 9px;
    border-radius: var(--vpro-radius-sm);
    font-size: 12px;
    font-weight: 600;
    box-shadow: var(--vpro-shadow-md);
  }

  .web-dl-mono {
    font-family: var(--vpro-font-mono);
  }

  .web-dl-busy {
    background: var(--vpro-warning-bg);
    border: 1px solid var(--vpro-warning-border);
    color: var(--vpro-warning-ink);
  }

  .web-dl-error {
    background: var(--vpro-error-bg);
    border: 1px solid var(--vpro-error-border);
    color: var(--vpro-error-ink);
  }

  .web-dl-success {
    background: var(--vpro-success-bg);
    border: 1px solid var(--vpro-success-border);
    color: var(--vpro-success-ink);
  }

  .web-dl-toast-close {
    display: inline-flex;
    align-items: center;
    justify-content: center;
    width: 20px;
    height: 20px;
    padding: 0;
    border: none;
    border-radius: var(--vpro-radius-xs);
    background: transparent;
    color: inherit;
    cursor: pointer;
    flex-shrink: 0;
  }

  .web-dl-popover {
    position: absolute;
    bottom: calc(100% + 8px);
    right: 0;
    z-index: 34;
    width: min(440px, calc(100vw - 24px));
    background: var(--vpro-surface);
    border: 1px solid var(--vpro-border-strong);
    border-top: 3px solid var(--vpro-navy);
    border-radius: var(--vpro-radius-md);
    box-shadow: var(--vpro-shadow-lg);
    overflow: hidden;
  }

  .web-dl-popover-head {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 8px;
    padding: 8px 11px;
    background: var(--vpro-canvas);
    border-bottom: 1px solid var(--vpro-border);
  }

  .web-dl-popover-title {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    font-size: 12.5px;
    font-weight: 700;
    color: var(--vpro-navy);
  }

  .web-dl-icon-btn {
    display: inline-flex;
    align-items: center;
    justify-content: center;
    width: 24px;
    height: 24px;
    padding: 0;
    border: none;
    border-radius: var(--vpro-radius-sm);
    background: transparent;
    color: var(--vpro-ink-secondary);
    cursor: pointer;
  }

  .web-dl-icon-btn:hover {
    background: var(--vpro-navy-tint);
    color: var(--vpro-navy);
  }

  .web-dl-popover-body {
    padding: 10px 12px;
    display: flex;
    flex-direction: column;
    gap: 9px;
  }

  .web-dl-popover-row {
    display: flex;
    flex-direction: column;
    gap: 4px;
  }

  .web-dl-popover-label {
    font-size: 10.5px;
    font-weight: 700;
    text-transform: uppercase;
    letter-spacing: 0.04em;
    color: var(--vpro-ink-secondary);
  }

  .web-dl-licence-link {
    display: inline-flex;
    align-items: center;
    gap: 4px;
    color: var(--vpro-navy);
    text-decoration: underline;
    font-size: 12.5px;
    font-weight: 700;
    width: fit-content;
  }

  .web-dl-licence-link:hover {
    color: var(--vpro-navy-hover);
  }

  .web-dl-citation-head {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 8px;
  }

  .web-dl-copy-btn {
    display: inline-flex;
    align-items: center;
    gap: 4px;
    padding: 3px 8px;
    border-radius: var(--vpro-radius-sm);
    border: 1px solid var(--vpro-border-strong);
    background: var(--vpro-canvas);
    color: var(--vpro-navy);
    font-family: var(--vpro-font-sans);
    font-size: 11px;
    font-weight: 700;
    cursor: pointer;
  }

  .web-dl-copy-btn:hover {
    background: var(--vpro-navy-tint);
    border-color: var(--vpro-navy);
  }

  .web-dl-citation {
    margin: 0;
    padding: 7px 8px;
    border-radius: var(--vpro-radius-sm);
    background: var(--vpro-surface-subtle);
    border: 1px solid var(--vpro-border);
    font-size: 11.5px;
    line-height: 1.45;
    color: var(--vpro-ink);
  }

  .web-dl-format-note {
    margin: 0;
    padding-top: 6px;
    border-top: 1px solid var(--vpro-border);
    font-size: 11px;
    line-height: 1.4;
    color: var(--vpro-ink-secondary);
  }

  @media (max-width: 720px) {
    .web-dl-sep {
      display: none;
    }
  }
</style>
