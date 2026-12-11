<script lang="ts">
  import { onDestroy, untrack } from 'svelte';
  import {
    Bug,
    Camera,
    CheckCircle2,
    Copy,
    Download,
    ExternalLink,
    Lightbulb,
    MessageSquarePlus,
    Mic,
    MicOff,
    ShieldCheck,
    Trash2,
    X,
  } from '@lucide/svelte';
  import ModalDialogTrap from './ModalDialogTrap.svelte';
  import { openExternalUrl } from './externalUrl';
  import {
    buildFeedbackPayload,
    FEATURE_PERSONA_OPTIONS,
    type FeaturePersonaOption,
    type FeedbackContextInput,
    type FeedbackKind,
  } from './feedbackLink';
  import {
    captureAppScreenshot,
    copyPlainTextToClipboard,
    copyScreenshotToClipboard,
    downloadScreenshotPng,
    formatScreenshotBytes,
    isVoiceDictationSupported,
    readScreenshotFromClipboardEvent,
    startVoiceDictation,
    type CapturedScreenshot,
    type ScreenshotCaptureResult,
    type VoiceDictationSession,
  } from './feedbackScreenshot';

  let {
    open = false,
    onclose,
    context = {},
    initialMode = 'bug',
    onOpenUrl,
    onCaptureScreenshot,
  }: {
    open?: boolean;
    onclose: () => void;
    context?: FeedbackContextInput;
    initialMode?: FeedbackKind;
    onOpenUrl?: (url: string) => Promise<boolean> | boolean;
    onCaptureScreenshot?: () => Promise<ScreenshotCaptureResult>;
  } = $props();

  let mode = $state<FeedbackKind>(untrack(() => initialMode));
  let title = $state('');
  let description = $state('');
  let persona = $state<FeaturePersonaOption>('BEC Regional Ecologist / Project Lead');
  let screenshot = $state.raw<CapturedScreenshot | null>(null);
  let capturing = $state(false);
  let screenshotStatus = $state('');
  let screenshotError = $state('');
  let listening = $state(false);
  let voiceStatus = $state('');
  let actionStatus = $state('');
  let actionError = $state('');
  let dictationSession: VoiceDictationSession | null = null;
  let wasOpen = false;

  const voiceSupported = $derived(typeof window !== 'undefined' && isVoiceDictationSupported());

  const resolvedContext = $derived.by<FeedbackContextInput>(() => {
    const base = context ?? {};
    const hasWin = typeof window !== 'undefined';
    const hasNav = typeof navigator !== 'undefined';
    return {
      ...base,
      viewportWidth: base.viewportWidth ?? (hasWin ? window.innerWidth : undefined),
      viewportHeight: base.viewportHeight ?? (hasWin ? window.innerHeight : undefined),
      userAgent: base.userAgent ?? (hasNav ? navigator.userAgent : undefined),
      platformHint: base.platformHint ?? (hasNav ? navigator.platform : undefined),
    };
  });

  const payload = $derived(
    buildFeedbackPayload({
      kind: mode,
      title,
      description,
      persona,
      hasScreenshot: Boolean(screenshot),
      context: resolvedContext,
    })
  );

  const diagnosticRows = $derived.by(() => {
    const d = payload.diagnostics;
    const rows: Array<{ label: string; value: string; mono?: boolean; wide?: boolean }> = [
      { label: 'App Stamp', value: d.versionStamp, mono: true },
      { label: 'Platform', value: d.osLabel, mono: true },
      { label: 'Active Screen', value: d.activeViewLabel },
      { label: 'Recent Error Notifications', value: String(d.recentErrorCount), mono: true },
    ];
    const buildBits = [d.buildMode, d.gitCommit, d.releaseChannel].filter(Boolean).join(' · ');
    if (buildBits) rows.push({ label: 'Build & Commit', value: buildBits, mono: true });
    const snapBits = [d.snapshotId, d.publishedDate].filter(Boolean).join(' · ');
    if (snapBits) rows.push({ label: 'Published Snapshot', value: snapBits, mono: true });
    if (d.viewport) rows.push({ label: 'Window Size', value: d.viewport, mono: true });
    const stdBits = [d.becVersion, d.taxonomyVersion, d.lmh25Edition].filter(Boolean).join(' · ');
    if (stdBits) rows.push({ label: 'Reference Standards', value: stdBits, mono: true, wide: true });
    return rows;
  });

  $effect(() => {
    if (open && !wasOpen) {
      wasOpen = true;
      untrack(() => {
        mode = initialMode;
        actionStatus = '';
        actionError = '';
        screenshotStatus = '';
        screenshotError = '';
        voiceStatus = '';
      });
    } else if (!open && wasOpen) {
      wasOpen = false;
      untrack(() => stopDictation());
    }
  });

  function stopDictation() {
    dictationSession?.stop();
    dictationSession = null;
    listening = false;
  }

  function toggleDictation() {
    if (listening) {
      stopDictation();
      voiceStatus = 'Voice dictation stopped.';
      return;
    }
    const session = startVoiceDictation({
      onTranscript: (addition) => {
        description = description.trim() ? `${description.trimEnd()} ${addition}` : addition;
        voiceStatus = 'Added dictated note to description.';
      },
      onError: (msg) => {
        stopDictation();
        voiceStatus = msg;
      },
      onEnd: () => {
        dictationSession = null;
        listening = false;
      },
    });
    if (!session) {
      voiceStatus = 'Voice dictation is unavailable in this browser.';
      return;
    }
    dictationSession = session;
    listening = true;
    voiceStatus = 'Listening... speak to dictate into the description.';
  }

  async function handleCaptureScreenshot() {
    if (capturing) return;
    capturing = true;
    screenshotError = '';
    screenshotStatus = '';
    try {
      if (typeof requestAnimationFrame === 'function') {
        await new Promise<void>((r) => requestAnimationFrame(() => requestAnimationFrame(() => r())));
      }
      const result = onCaptureScreenshot ? await onCaptureScreenshot() : await captureAppScreenshot();
      if (result.ok) {
        screenshot = result.screenshot;
        screenshotStatus = 'Screenshot captured. Copy or download it, then press Ctrl+V in GitHub Issues.';
      } else {
        screenshotError = result.error;
      }
    } catch {
      screenshotError =
        'Could not capture screenshot automatically. Use Win+Shift+S or Cmd+Shift+4, then press Ctrl+V here.';
    } finally {
      capturing = false;
    }
  }

  async function handleModalPaste(event: ClipboardEvent) {
    const pasted = await readScreenshotFromClipboardEvent(event);
    if (!pasted) return;
    event.preventDefault();
    screenshotError = '';
    if (pasted.ok) {
      screenshot = pasted.screenshot;
      screenshotStatus = 'Pasted screenshot attached to preview.';
    } else {
      screenshotError = pasted.error;
    }
  }

  async function handleCopyScreenshot() {
    if (!screenshot) return;
    screenshotError = '';
    const copied = await copyScreenshotToClipboard(screenshot);
    if (copied) {
      screenshotStatus = 'Screenshot copied to clipboard. Press Ctrl+V in GitHub Issues to attach it.';
    } else {
      screenshotError = 'Clipboard image copy is unavailable here. Use Download PNG instead.';
    }
  }

  function handleDownloadScreenshot() {
    if (!screenshot) return;
    screenshotError = '';
    if (downloadScreenshotPng(screenshot)) {
      screenshotStatus = `Downloaded ${screenshot.filename}. Drag or attach it to your GitHub issue or email.`;
    } else {
      screenshotError = 'Could not start PNG download in this window.';
    }
  }

  async function handleOpenGitHub() {
    actionStatus = '';
    actionError = '';
    const opened = onOpenUrl ? await onOpenUrl(payload.url) : await openExternalUrl(payload.url);
    if (opened) {
      actionStatus = screenshot
        ? 'Opened GitHub Issues in your browser. Press Ctrl+V there to paste your screenshot.'
        : 'Opened pre-filled GitHub Issue form in your browser.';
    } else {
      actionError = 'Could not open your browser automatically. Use Copy Report (Offline / Email) instead.';
    }
  }

  async function handleCopyOfflineReport() {
    actionStatus = '';
    actionError = '';
    if (await copyPlainTextToClipboard(payload.offlineMarkdown)) {
      actionStatus = 'Copied sanitized report to clipboard for email or offline notes.';
    } else {
      actionError = 'Could not copy report to clipboard in this window.';
    }
  }

  function handleClose() {
    stopDictation();
    onclose();
  }

  onDestroy(() => stopDictation());
</script>

{#if open}
  <div
    class="fixed inset-0 z-[130] flex items-center justify-center bg-vpro-ink/50 p-4"
    class:opacity-0={capturing}
    class:pointer-events-none={capturing}
    data-feedback-modal
    onpaste={(event) => void handleModalPaste(event)}
  >
    <div
      role="dialog"
      aria-modal="true"
      aria-labelledby="vpro-feedback-modal-title"
      class="flex max-h-[90vh] w-full max-w-2xl flex-col overflow-hidden rounded border border-vpro-border bg-white text-vpro-ink shadow-2xl"
    >
      <ModalDialogTrap onEscape={handleClose} initialFocusSelector="[data-feedback-title-input]" />

      <header
        class="flex items-center justify-between gap-3 border-b-[3px] border-b-vpro-gold bg-vpro-navy px-5 py-3.5 text-white"
      >
        <div class="flex items-center gap-2.5">
          <MessageSquarePlus size={18} class="text-vpro-gold" aria-hidden="true" />
          <div>
            <div class="font-mono text-[11px] uppercase tracking-wider text-vpro-gold">
              VPro Evaluation &amp; Support
            </div>
            <h2 id="vpro-feedback-modal-title" class="text-base font-semibold text-white">Send Feedback</h2>
          </div>
        </div>
        <button
          type="button"
          aria-label="Close Send Feedback"
          data-feedback-close
          class="rounded border border-white/30 bg-white/10 p-1.5 text-white hover:bg-white/20"
          onclick={handleClose}
        >
          <X size={16} aria-hidden="true" />
        </button>
      </header>

      <div class="space-y-4 overflow-y-auto p-5 text-xs">
        <div class="grid grid-cols-2 gap-2" role="group" aria-label="Feedback type">
          <button
            type="button"
            class="flex items-center justify-center gap-2 rounded border px-3 py-2 text-xs font-semibold transition-colors {mode ===
            'bug'
              ? 'border-vpro-navy bg-vpro-navy text-white'
              : 'border-vpro-border bg-vpro-canvas text-vpro-ink hover:border-vpro-navy'}"
            aria-pressed={mode === 'bug'}
            data-feedback-mode="bug"
            onclick={() => (mode = 'bug')}
          >
            <Bug size={14} aria-hidden="true" />
            <span>Report a Bug</span>
          </button>
          <button
            type="button"
            class="flex items-center justify-center gap-2 rounded border px-3 py-2 text-xs font-semibold transition-colors {mode ===
            'feature'
              ? 'border-vpro-navy bg-vpro-navy text-white'
              : 'border-vpro-border bg-vpro-canvas text-vpro-ink hover:border-vpro-navy'}"
            aria-pressed={mode === 'feature'}
            data-feedback-mode="feature"
            onclick={() => (mode = 'feature')}
          >
            <Lightbulb size={14} aria-hidden="true" />
            <span>Suggest an Improvement</span>
          </button>
        </div>

        {#if mode === 'feature'}
          <label class="block space-y-1">
            <span class="font-semibold text-vpro-navy">Your Role</span>
            <select
              bind:value={persona}
              data-feedback-persona-select
              class="w-full rounded border border-vpro-border bg-white px-2.5 py-1.5 text-xs text-vpro-ink focus:border-vpro-navy focus:outline-none"
            >
              {#each FEATURE_PERSONA_OPTIONS as roleOption (roleOption)}
                <option value={roleOption}>{roleOption}</option>
              {/each}
            </select>
          </label>
        {/if}

        <label class="block space-y-1">
          <span class="font-semibold text-vpro-navy">Short Summary</span>
          <input
            type="text"
            maxlength="140"
            bind:value={title}
            data-feedback-title-input
            placeholder={mode === 'bug'
              ? 'e.g., BGC labels overlap when roads layer is enabled'
              : 'e.g., Allow copying two-column Site Unit assignments from Excel'}
            class="w-full rounded border border-vpro-border bg-white px-2.5 py-1.5 text-xs text-vpro-ink focus:border-vpro-navy focus:outline-none"
          />
        </label>

        <div class="space-y-1">
          <div class="flex flex-wrap items-center justify-between gap-2">
            <label for="vpro-feedback-description" class="font-semibold text-vpro-navy">
              {mode === 'bug' ? 'What Happened vs. What You Expected' : 'Workflow Need & Suggested Behaviour'}
            </label>
            {#if voiceSupported}
              <button
                type="button"
                class="inline-flex items-center gap-1.5 rounded border px-2 py-1 text-[11px] font-semibold {listening
                  ? 'border-vpro-error bg-vpro-error-bg text-vpro-error-ink'
                  : 'border-vpro-border bg-vpro-canvas text-vpro-navy hover:border-vpro-navy'}"
                aria-pressed={listening}
                data-feedback-voice-btn
                onclick={toggleDictation}
              >
                {#if listening}
                  <MicOff size={12} aria-hidden="true" />
                  <span>Stop Dictation</span>
                {:else}
                  <Mic size={12} aria-hidden="true" />
                  <span>Dictate Note</span>
                {/if}
              </button>
            {:else}
              <span
                class="inline-flex items-center gap-1 text-[11px] text-vpro-ink-muted"
                data-feedback-voice-unsupported
              >
                <MicOff size={12} aria-hidden="true" />
                <span>Voice dictation unavailable in this browser</span>
              </span>
            {/if}
          </div>

          <textarea
            id="vpro-feedback-description"
            rows="4"
            bind:value={description}
            data-feedback-description-input
            placeholder={mode === 'bug'
              ? 'Describe the steps you took, what appeared on screen, and what you expected. Avoid private coordinates or sensitive rare-plant locations.'
              : 'Describe the ecological or field workflow you want to improve and how it should work.'}
            class="w-full resize-y rounded border border-vpro-border bg-white px-2.5 py-2 text-xs leading-relaxed text-vpro-ink focus:border-vpro-navy focus:outline-none"
          ></textarea>
          {#if voiceStatus}
            <p role="status" class="text-[11px] text-vpro-ink-secondary" data-feedback-voice-status>{voiceStatus}</p>
          {/if}
        </div>

        <section
          class="space-y-2 rounded border border-vpro-border bg-vpro-canvas p-3"
          data-feedback-screenshot-section
        >
          <div class="flex flex-wrap items-center justify-between gap-2">
            <div>
              <div class="font-semibold text-vpro-navy">App Screenshot (Optional)</div>
              <div class="text-[11px] text-vpro-ink-secondary">
                Capture the current view or press <kbd
                  class="rounded border border-vpro-border bg-white px-1 font-mono"
                >
                  Ctrl+V
                </kbd> to attach a snip, then paste into GitHub Issues.
              </div>
            </div>
            <button
              type="button"
              disabled={capturing}
              data-feedback-capture-btn
              class="inline-flex items-center gap-1.5 rounded border border-vpro-navy bg-white px-2.5 py-1.5 text-[11px] font-semibold text-vpro-navy hover:bg-vpro-navy-tint disabled:opacity-60"
              onclick={() => void handleCaptureScreenshot()}
            >
              <Camera size={13} aria-hidden="true" />
              <span>{capturing ? 'Capturing...' : 'Capture App Screenshot'}</span>
            </button>
          </div>

          {#if screenshot}
            <div
              class="flex items-start gap-3 rounded border border-vpro-border bg-white p-2.5"
              data-feedback-screenshot-preview
            >
              <img
                src={screenshot.dataUrl}
                alt="Captured VPro screen preview"
                class="h-24 w-36 shrink-0 rounded border border-vpro-border bg-vpro-canvas object-contain"
              />
              <div class="min-w-0 flex-1 space-y-2">
                <div class="font-mono text-[11px] text-vpro-ink-secondary">
                  {screenshot.width} x {screenshot.height} px · {formatScreenshotBytes(screenshot.byteLength)}
                </div>
                <div class="flex flex-wrap items-center gap-1.5">
                  <button
                    type="button"
                    data-feedback-copy-screenshot-btn
                    class="inline-flex items-center gap-1 rounded border border-vpro-navy bg-vpro-navy px-2 py-1 text-[11px] font-semibold text-white hover:bg-vpro-navy-hover"
                    onclick={() => void handleCopyScreenshot()}
                  >
                    <Copy size={11} aria-hidden="true" />
                    <span>Copy Screenshot to Clipboard</span>
                  </button>
                  <button
                    type="button"
                    data-feedback-download-screenshot-btn
                    class="inline-flex items-center gap-1 rounded border border-vpro-border bg-white px-2 py-1 text-[11px] font-semibold text-vpro-navy hover:bg-vpro-canvas"
                    onclick={handleDownloadScreenshot}
                  >
                    <Download size={11} aria-hidden="true" />
                    <span>Download PNG</span>
                  </button>
                  <button
                    type="button"
                    data-feedback-remove-screenshot-btn
                    class="inline-flex items-center gap-1 rounded border border-vpro-border bg-white px-2 py-1 text-[11px] font-semibold text-vpro-ink-secondary hover:border-vpro-error hover:text-vpro-error-ink"
                    onclick={() => {
                      screenshot = null;
                      screenshotStatus = '';
                      screenshotError = '';
                    }}
                  >
                    <Trash2 size={11} aria-hidden="true" />
                    <span>Remove</span>
                  </button>
                </div>
              </div>
            </div>
          {/if}

          {#if screenshotStatus}
            <p role="status" class="text-[11px] text-vpro-success-ink" data-feedback-screenshot-status>
              {screenshotStatus}
            </p>
          {/if}
          {#if screenshotError}
            <p role="alert" class="text-[11px] text-vpro-warning-ink" data-feedback-screenshot-error>
              {screenshotError}
            </p>
          {/if}
        </section>

        <details class="rounded border border-vpro-border bg-white p-3" data-feedback-diagnostics>
          <summary
            class="flex cursor-pointer flex-wrap items-center justify-between gap-2 text-xs font-bold text-vpro-navy"
          >
            <span class="inline-flex items-center gap-1.5">
              <ShieldCheck size={14} class="text-vpro-forest" aria-hidden="true" />
              <span>Sanitized Diagnostics Preview</span>
            </span>
            <span class="rounded bg-vpro-forest-surface px-2 py-0.5 text-[10.5px] font-semibold text-vpro-forest">
              No plot data, coordinates, file paths, or emails included
            </span>
          </summary>
          <dl
            class="mt-2.5 grid grid-cols-1 gap-x-4 gap-y-1.5 border-t border-vpro-border pt-2.5 text-[11px] sm:grid-cols-2"
          >
            {#each diagnosticRows as row (row.label)}
              <div class={row.wide ? 'sm:col-span-2' : ''}>
                <dt class="font-semibold text-vpro-ink-secondary">{row.label}</dt>
                <dd class={row.mono ? 'font-mono text-vpro-ink' : 'text-vpro-ink'}>{row.value}</dd>
              </div>
            {/each}
          </dl>
        </details>

        {#if payload.redactedMatches > 0}
          <p
            role="status"
            data-feedback-redaction-notice
            class="rounded border border-vpro-info-border bg-vpro-info-bg px-3 py-2 text-[11px] text-vpro-navy"
          >
            Privacy guard removed {payload.redactedMatches} sensitive item{payload.redactedMatches === 1 ? '' : 's'}
            (such as plot numbers, file paths, email addresses, or coordinates) from the outgoing report.
          </p>
        {/if}
        {#if payload.truncated}
          <p
            role="status"
            data-feedback-truncated-notice
            class="rounded border border-vpro-warning-border bg-vpro-warning-bg px-3 py-2 text-[11px] text-vpro-warning-ink"
          >
            This description exceeds the browser link length limit and will be trimmed in the GitHub link. Use
            <strong>Copy Report (Offline / Email)</strong> to copy the complete text.
          </p>
        {/if}
        {#if actionStatus}
          <p
            role="status"
            data-feedback-action-status
            class="flex items-center gap-1.5 rounded border border-vpro-success-border bg-vpro-success-bg px-3 py-2 text-[11px] font-semibold text-vpro-success-ink"
          >
            <CheckCircle2 size={13} aria-hidden="true" />
            <span>{actionStatus}</span>
          </p>
        {/if}
        {#if actionError}
          <p
            role="alert"
            data-feedback-action-error
            class="rounded border border-vpro-error-border bg-vpro-error-bg px-3 py-2 text-[11px] font-semibold text-vpro-error-ink"
          >
            {actionError}
          </p>
        {/if}
      </div>

      <footer
        class="flex flex-wrap items-center justify-between gap-2 border-t border-vpro-border bg-vpro-canvas px-5 py-3"
      >
        <button
          type="button"
          data-feedback-copy-report-btn
          class="inline-flex items-center gap-1.5 rounded border border-vpro-border-strong bg-white px-3 py-2 text-xs font-semibold text-vpro-navy hover:bg-vpro-navy-tint"
          onclick={() => void handleCopyOfflineReport()}
        >
          <Copy size={13} aria-hidden="true" />
          <span>Copy Report (Offline / Email)</span>
        </button>

        <div class="flex items-center gap-2">
          <button
            type="button"
            class="rounded border border-vpro-border bg-white px-3 py-2 text-xs font-semibold text-vpro-ink-secondary hover:bg-vpro-surface-subtle"
            onclick={handleClose}
          >
            Cancel
          </button>
          <button
            type="button"
            data-feedback-open-github-btn
            class="inline-flex items-center gap-1.5 rounded border border-vpro-navy bg-vpro-navy px-3.5 py-2 text-xs font-semibold text-white hover:bg-vpro-navy-hover"
            onclick={() => void handleOpenGitHub()}
          >
            <ExternalLink size={13} aria-hidden="true" />
            <span>Open in GitHub Issues</span>
          </button>
        </div>
      </footer>
    </div>
  </div>
{/if}
