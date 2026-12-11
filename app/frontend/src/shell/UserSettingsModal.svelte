<script lang="ts">
  import { onDestroy, untrack } from 'svelte';
  import {
    AlertTriangle,
    CheckCircle2,
    FolderOpen,
    Play,
    RefreshCw,
    RotateCcw,
    Save,
    Settings,
    X,
  } from '@lucide/svelte';
  import { LifecycleService } from '../../bindings/github.com/boostao/vpro/app';
  import type { UserSettings } from '../../bindings/github.com/boostao/vpro/app/internal/lifecycle/models';
  import type { RscriptTestResult } from '../../bindings/github.com/boostao/vpro/app/internal/rsidecar/models';
  import ModalDialogTrap from '../shared/ModalDialogTrap.svelte';
  import { formatError, ReadRequests, trackIfCancellable } from '../shared/readRequests';
  import { notifications } from './notificationService.svelte';

  export interface UserSettingsPort {
    getUserSettings: () => Promise<UserSettings | null>;
    saveUserSettings: (dataDir: string, rscriptPath: string) => Promise<UserSettings | null>;
    detectRscriptPath: () => Promise<string>;
    testRscriptPath: (path: string) => Promise<RscriptTestResult | null>;
    chooseDirectory: (title: string, initialDir: string) => Promise<string>;
  }

  const defaultUserSettingsPort: UserSettingsPort = {
    getUserSettings: () => LifecycleService.GetUserSettings(),
    saveUserSettings: (dataDir, rscriptPath) => LifecycleService.SaveUserSettings(dataDir, rscriptPath),
    detectRscriptPath: () => LifecycleService.DetectRscriptPath(),
    testRscriptPath: (path) => LifecycleService.TestRscriptPath(path),
    chooseDirectory: (title, initialDir) => LifecycleService.ChooseDirectory(title, initialDir),
  };

  let {
    open = false,
    port = defaultUserSettingsPort,
    onSaved,
    onclose,
  }: {
    open?: boolean;
    port?: UserSettingsPort;
    onSaved?: (settings: UserSettings) => void | Promise<void>;
    onclose: () => void;
  } = $props();

  let settings = $state.raw<UserSettings | null>(null);
  let draftDataDir = $state('');
  let draftRscriptPath = $state('');
  let detectedRPath = $state('');
  let loading = $state(false);
  let saving = $state(false);
  let browsing = $state(false);
  let detectingR = $state(false);
  let testingR = $state(false);
  let error = $state('');
  let savedNotice = $state('');
  let rTestResult = $state.raw<RscriptTestResult | null>(null);
  let loadGen = 0;
  const reads = new ReadRequests();

  const busy = $derived(loading || saving || browsing || detectingR || testingR);
  const dataDirChanged = $derived(settings !== null && draftDataDir.trim() !== (settings.dataDir ?? '').trim());
  const hasUnsavedChanges = $derived(
    settings !== null &&
      (draftDataDir.trim() !== (settings.dataDir ?? '').trim() ||
        draftRscriptPath.trim() !== (settings.rscriptPath ?? '').trim())
  );

  function applySettings(next: UserSettings | null) {
    settings = next;
    draftDataDir = next?.dataDir ?? '';
    draftRscriptPath = next?.rscriptPath ?? '';
    detectedRPath = next?.detectedRscriptPath ?? '';
  }

  $effect(() => {
    if (!open) return;
    untrack(() => {
      void loadSettings();
    });
  });

  async function loadSettings() {
    const gen = ++loadGen;
    reads.cancelAll();
    loading = true;
    error = '';
    savedNotice = '';
    rTestResult = null;
    try {
      const current = await trackIfCancellable(reads, port.getUserSettings());
      if (gen !== loadGen) return;
      applySettings(current);
      if (!current?.detectedRscriptPath && typeof port.detectRscriptPath === 'function') {
        try {
          const detected = await trackIfCancellable(reads, port.detectRscriptPath());
          if (gen === loadGen && detected) detectedRPath = detected;
        } catch {
          // Non-fatal if auto-detection cannot find an R installation.
        }
      }
    } catch (cause) {
      if (gen === loadGen) {
        error = `Could not load user settings: ${formatError(cause)}`;
      }
    } finally {
      if (gen === loadGen) {
        loading = false;
      }
    }
  }

  async function handleBrowseDataDir() {
    if (busy) return;
    browsing = true;
    error = '';
    try {
      const initial = draftDataDir.trim() || settings?.effectiveDataDir || settings?.defaultDataDir || '';
      const chosen = await port.chooseDirectory('Choose Default VPro Data Folder', initial);
      if (chosen && chosen.trim()) {
        draftDataDir = chosen.trim();
        savedNotice = '';
      }
    } catch (cause) {
      error = `Could not open folder picker: ${formatError(cause)}`;
    } finally {
      browsing = false;
    }
  }

  function handleResetDataDir() {
    draftDataDir = '';
    savedNotice = '';
    error = '';
  }

  async function handleDetectRscript() {
    if (busy) return;
    detectingR = true;
    error = '';
    rTestResult = null;
    try {
      const detected = await port.detectRscriptPath();
      detectedRPath = (detected ?? '').trim();
      if (detectedRPath) {
        draftRscriptPath = detectedRPath;
      } else {
        error = 'No R installation was found automatically. Enter the full path to Rscript manually.';
      }
    } catch (cause) {
      error = `Could not detect R automatically: ${formatError(cause)}`;
    } finally {
      detectingR = false;
    }
  }

  async function handleTestRscript() {
    if (busy) return;
    testingR = true;
    error = '';
    rTestResult = null;
    try {
      const result = await port.testRscriptPath(draftRscriptPath.trim());
      rTestResult = result;
      if (result?.ok && result.resolvedPath && !detectedRPath) {
        detectedRPath = result.resolvedPath;
      }
    } catch (cause) {
      rTestResult = {
        ok: false,
        resolvedPath: draftRscriptPath.trim(),
        version: '',
        message: formatError(cause),
      };
    } finally {
      testingR = false;
    }
  }

  async function handleSave(event: SubmitEvent) {
    event.preventDefault();
    if (busy) return;
    const gen = ++loadGen;
    saving = true;
    error = '';
    savedNotice = '';
    try {
      const updated = await port.saveUserSettings(draftDataDir.trim(), draftRscriptPath.trim());
      if (gen !== loadGen) return;
      applySettings(updated);
      const needsRestart = Boolean(updated?.restartRequired);
      savedNotice = needsRestart
        ? 'Settings saved. Restart VPro to apply the new default data folder.'
        : 'Settings saved.';
      notifications.success(
        'Settings saved',
        needsRestart
          ? 'Default data folder updated. Restart VPro to switch workspaces.'
          : 'Workstation preferences were updated.',
        { category: 'general', source: 'Settings', toast: true }
      );
      if (updated) await onSaved?.(updated);
    } catch (cause) {
      if (gen === loadGen) {
        error = `Could not save settings: ${formatError(cause)}`;
      }
    } finally {
      if (gen === loadGen) {
        saving = false;
      }
    }
  }

  onDestroy(() => {
    loadGen++;
    reads.cancelAll();
  });
</script>

{#if open}
  <div class="fixed inset-0 z-50 flex items-center justify-center bg-vpro-ink/50 p-3 sm:p-4" data-user-settings-modal>
    <div
      role="dialog"
      aria-modal="true"
      aria-labelledby="user-settings-title"
      class="flex max-h-[90vh] w-full max-w-2xl flex-col overflow-hidden rounded border border-vpro-border bg-white text-vpro-ink shadow-2xl"
    >
      <ModalDialogTrap
        onEscape={onclose}
        escapeDisabled={saving || browsing}
        initialFocusSelector="[data-settings-datadir-input]"
      />

      <header
        class="flex items-center justify-between gap-3 border-b-[3px] border-b-vpro-gold bg-vpro-navy px-5 py-3.5 text-white"
      >
        <div class="flex items-center gap-2.5">
          <Settings size={18} class="shrink-0 text-vpro-gold" aria-hidden="true" />
          <div>
            <div class="font-mono text-[11px] uppercase tracking-wider text-vpro-gold">Workstation Preferences</div>
            <h2 id="user-settings-title" class="text-base font-semibold text-white">Settings &amp; Preferences</h2>
          </div>
        </div>
        <button
          type="button"
          aria-label="Close Settings"
          data-settings-close
          disabled={saving}
          class="rounded border border-white/30 bg-white/10 p-1.5 text-white hover:bg-white/20 disabled:opacity-50"
          onclick={onclose}
        >
          <X size={16} aria-hidden="true" />
        </button>
      </header>

      <form class="flex min-h-0 flex-1 flex-col" onsubmit={(e) => void handleSave(e)}>
        <div class="space-y-4 overflow-y-auto p-5 text-xs">
          {#if error}
            <p
              role="alert"
              data-settings-error
              class="rounded border border-vpro-error-border bg-vpro-error-bg px-3 py-2 font-semibold text-vpro-error-ink"
            >
              {error}
            </p>
          {/if}

          {#if savedNotice}
            <p
              role="status"
              data-settings-saved-notice
              class="flex items-center gap-1.5 rounded border border-vpro-success-border bg-vpro-success-bg px-3 py-2 font-semibold text-vpro-success-ink"
            >
              <CheckCircle2 size={14} class="shrink-0" aria-hidden="true" />
              <span>{savedNotice}</span>
            </p>
          {/if}

          {#if settings?.restartRequired || dataDirChanged}
            <div
              role="status"
              data-settings-restart-notice
              class="flex items-start gap-2 rounded border border-vpro-warning-border bg-vpro-warning-bg px-3 py-2 text-vpro-warning-ink"
            >
              <AlertTriangle size={14} class="mt-0.5 shrink-0" aria-hidden="true" />
              <div>
                <strong>Restart required for data folder change:</strong>
                {settings?.restartRequired
                  ? ' Restart VPro so projects, maps, and reference files open from the new default folder.'
                  : ' Saving a new default data folder takes effect after restarting VPro.'}
              </div>
            </div>
          {/if}

          {#if loading && !settings}
            <p role="status" class="py-4 text-center text-vpro-ink-secondary">Loading workstation settings…</p>
          {:else}
            <!-- Section 1: Default VPro Data Directory -->
            <section
              class="space-y-2.5 rounded border border-vpro-border border-l-[4px] border-l-vpro-navy bg-vpro-canvas p-3.5"
              data-settings-datadir-section
            >
              <div>
                <h3 class="text-xs font-bold uppercase tracking-wide text-vpro-navy">Default VPro Data Folder</h3>
                <p class="mt-0.5 text-[11px] leading-relaxed text-vpro-ink-secondary">
                  Choose where VPro stores local project files (.db), offline maps, and personal species lists. Both
                  VPro Desktop and the R Companion use this folder.
                </p>
              </div>

              <dl class="grid grid-cols-1 gap-1.5 rounded border border-vpro-border bg-white p-2.5 text-[11px]">
                <div>
                  <dt class="font-semibold text-vpro-ink-secondary">Current Active Folder</dt>
                  <dd class="break-all font-mono text-vpro-ink" data-settings-effective-datadir>
                    {settings?.effectiveDataDir || 'Unavailable'}
                  </dd>
                </div>
                <div>
                  <dt class="font-semibold text-vpro-ink-secondary">System Default Folder</dt>
                  <dd class="break-all font-mono text-vpro-ink-secondary" data-settings-default-datadir>
                    {settings?.defaultDataDir || 'Unavailable'}
                  </dd>
                </div>
              </dl>

              {#if settings?.dataDirOverrideActive}
                <p
                  class="rounded border border-vpro-info-border bg-vpro-info-bg px-2.5 py-1.5 text-[11px] text-vpro-navy"
                >
                  An environment variable (<code class="font-mono">VPRO_DATA_DIR</code>) is currently active on this
                  computer and takes priority over the saved folder setting below.
                </p>
              {/if}

              <div class="space-y-1">
                <label for="settings-data-dir" class="block font-semibold text-vpro-navy">
                  Custom Default Data Folder (leave blank for system default)
                </label>
                <div class="flex flex-wrap gap-1.5">
                  <input
                    id="settings-data-dir"
                    type="text"
                    bind:value={draftDataDir}
                    data-settings-datadir-input
                    disabled={busy}
                    placeholder={settings?.defaultDataDir || 'Use system default folder'}
                    class="min-w-0 flex-1 rounded border border-vpro-border bg-white px-2.5 py-1.5 font-mono text-xs text-vpro-ink focus:border-vpro-navy focus:outline-none disabled:opacity-60"
                  />
                  <button
                    type="button"
                    data-settings-browse-datadir
                    disabled={busy}
                    class="inline-flex items-center gap-1.5 rounded border border-vpro-navy bg-white px-2.5 py-1.5 text-xs font-semibold text-vpro-navy hover:bg-vpro-navy-tint disabled:opacity-50"
                    onclick={() => void handleBrowseDataDir()}
                  >
                    <FolderOpen size={13} aria-hidden="true" />
                    <span>{browsing ? 'Opening…' : 'Browse…'}</span>
                  </button>
                  <button
                    type="button"
                    data-settings-reset-datadir
                    disabled={busy || !draftDataDir.trim()}
                    title="Clear custom folder and use the system default"
                    class="inline-flex items-center gap-1 rounded border border-vpro-border bg-white px-2.5 py-1.5 text-xs font-semibold text-vpro-ink-secondary hover:bg-vpro-surface-subtle disabled:opacity-50"
                    onclick={handleResetDataDir}
                  >
                    <RotateCcw size={12} aria-hidden="true" />
                    <span>Reset to Default</span>
                  </button>
                </div>
              </div>
            </section>

            <!-- Section 2: R Executable Path (Rscript) -->
            <section
              class="space-y-2.5 rounded border border-vpro-border border-l-[4px] border-l-vpro-forest bg-vpro-canvas p-3.5"
              data-settings-rscript-section
            >
              <div>
                <h3 class="text-xs font-bold uppercase tracking-wide text-vpro-navy">R Program Path (Rscript)</h3>
                <p class="mt-0.5 text-[11px] leading-relaxed text-vpro-ink-secondary">
                  Used for R climate summaries, multivariate clustering, and Quarto Unit Reports. VPro locates R
                  automatically, or you can point to a specific <code class="font-mono">Rscript</code> executable.
                </p>
              </div>

              <div
                class="flex flex-wrap items-center justify-between gap-2 rounded border border-vpro-border bg-white p-2.5 text-[11px]"
              >
                <div class="min-w-0 flex-1">
                  <div class="font-semibold text-vpro-ink-secondary">Auto-Detected R Path</div>
                  <div class="break-all font-mono text-vpro-ink" data-settings-detected-rscript>
                    {detectedRPath || 'Not detected automatically'}
                  </div>
                </div>
                <button
                  type="button"
                  data-settings-detect-r
                  disabled={busy}
                  class="inline-flex items-center gap-1 rounded border border-vpro-border-strong bg-vpro-canvas px-2.5 py-1 text-[11px] font-semibold text-vpro-navy hover:bg-vpro-navy-tint disabled:opacity-50"
                  onclick={() => void handleDetectRscript()}
                >
                  <RefreshCw size={12} aria-hidden="true" />
                  <span>{detectingR ? 'Searching…' : 'Auto-Detect'}</span>
                </button>
              </div>

              <div class="space-y-1">
                <label for="settings-rscript-path" class="block font-semibold text-vpro-navy">
                  Custom Rscript Path (leave blank to auto-detect)
                </label>
                <div class="flex flex-wrap gap-1.5">
                  <input
                    id="settings-rscript-path"
                    type="text"
                    bind:value={draftRscriptPath}
                    data-settings-rscript-input
                    disabled={busy}
                    placeholder={detectedRPath || 'Auto-detect installed Rscript'}
                    class="min-w-0 flex-1 rounded border border-vpro-border bg-white px-2.5 py-1.5 font-mono text-xs text-vpro-ink focus:border-vpro-navy focus:outline-none disabled:opacity-60"
                  />
                  <button
                    type="button"
                    data-settings-test-r
                    disabled={busy}
                    class="inline-flex items-center gap-1.5 rounded border border-vpro-forest bg-white px-2.5 py-1.5 text-xs font-semibold text-vpro-forest hover:bg-vpro-forest-surface disabled:opacity-50"
                    onclick={() => void handleTestRscript()}
                  >
                    <Play size={12} aria-hidden="true" />
                    <span>{testingR ? 'Testing…' : 'Test R Path'}</span>
                  </button>
                  <button
                    type="button"
                    data-settings-reset-r
                    disabled={busy || !draftRscriptPath.trim()}
                    title="Clear custom R path and use automatic detection"
                    class="inline-flex items-center gap-1 rounded border border-vpro-border bg-white px-2.5 py-1.5 text-xs font-semibold text-vpro-ink-secondary hover:bg-vpro-surface-subtle disabled:opacity-50"
                    onclick={() => {
                      draftRscriptPath = '';
                      rTestResult = null;
                      savedNotice = '';
                    }}
                  >
                    <RotateCcw size={12} aria-hidden="true" />
                    <span>Auto</span>
                  </button>
                </div>
              </div>

              {#if rTestResult}
                <div
                  role={rTestResult.ok ? 'status' : 'alert'}
                  data-settings-r-test-result={rTestResult.ok ? 'ok' : 'error'}
                  class="rounded border px-3 py-2 text-[11px] {rTestResult.ok
                    ? 'border-vpro-success-border bg-vpro-success-bg text-vpro-success-ink'
                    : 'border-vpro-error-border bg-vpro-error-bg text-vpro-error-ink'}"
                >
                  {#if rTestResult.ok}
                    <div class="font-semibold">R verified: {rTestResult.version || 'Available'}</div>
                    {#if rTestResult.resolvedPath}
                      <div class="mt-0.5 break-all font-mono">{rTestResult.resolvedPath}</div>
                    {/if}
                  {:else}
                    <div class="font-semibold">R path check failed</div>
                    <div class="mt-0.5">{rTestResult.message || 'Could not run Rscript at the specified path.'}</div>
                  {/if}
                </div>
              {/if}
            </section>
          {/if}
        </div>

        <footer
          class="flex flex-wrap items-center justify-between gap-2 border-t border-vpro-border bg-vpro-canvas px-5 py-3"
        >
          <span class="text-[11px] text-vpro-ink-secondary">
            {hasUnsavedChanges ? 'You have unsaved preference changes.' : 'Preferences are saved locally.'}
          </span>
          <div class="flex items-center gap-2">
            <button
              type="button"
              disabled={saving}
              class="rounded border border-vpro-border bg-white px-3 py-1.5 text-xs font-semibold text-vpro-ink-secondary hover:bg-vpro-surface-subtle disabled:opacity-50"
              onclick={onclose}
            >
              Close
            </button>
            <button
              type="submit"
              data-settings-save
              disabled={busy}
              class="inline-flex items-center gap-1.5 rounded border border-vpro-navy bg-vpro-navy px-3.5 py-1.5 text-xs font-semibold text-white hover:bg-vpro-navy-dark disabled:opacity-50"
            >
              <Save size={13} aria-hidden="true" />
              <span>{saving ? 'Saving…' : 'Save Settings'}</span>
            </button>
          </div>
        </footer>
      </form>
    </div>
  </div>
{/if}
