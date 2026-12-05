<script lang="ts">
  import { Download, KeyRound, Lock, Unlock } from '@lucide/svelte';
  import type { VPro64ExportOutcome } from '../../bindings/github.com/boostao/vpro/app/internal/interchange/models';

  let {
    isWebReadOnly,
    hasContextId,
    controlsDisabled,
    busy,
    transitionWorking,
    exportingVPro64,
    lastVPro64Export,
    isSignedIn,
    isDataLocked,
    authUserLabel,
    authRoleLabel,
    projectCount,
    onExportVPro64,
    onOpenAuthSignIn,
  }: {
    isWebReadOnly: boolean;
    hasContextId: boolean;
    controlsDisabled: boolean;
    busy: boolean;
    transitionWorking: boolean;
    exportingVPro64: boolean;
    lastVPro64Export: VPro64ExportOutcome | null;
    isSignedIn: boolean;
    isDataLocked: boolean;
    authUserLabel: string;
    authRoleLabel: string;
    projectCount: number;
    onExportVPro64: () => void;
    onOpenAuthSignIn?: () => void;
  } = $props();
</script>

<!-- Export to VPro64 action -->
{#if !isWebReadOnly}
  <div class="ws-action-block">
    <button
      type="button"
      class="ws-export-btn"
      data-ws-export-vpro64
      title="Save a clean VPro64-compatible database (.db) ready to import into legacy Access VPro64"
      disabled={controlsDisabled || !hasContextId}
      onclick={onExportVPro64}
    >
      <Download size={14} aria-hidden="true" />
      <span>{exportingVPro64 ? 'Exporting to VPro64…' : 'Export to VPro64'}</span>
    </button>
    {#if lastVPro64Export}
      <div class="ws-meta-hint mt-1" title={lastVPro64Export.destinationPath}>
        Last export: {lastVPro64Export.targetProject} ({lastVPro64Export.plotCount} plots)
      </div>
    {/if}
  </div>

  <!-- Compact Sign In / Access Status card -->
  <section
    class="ws-auth-card {isDataLocked ? 'ws-auth-locked' : 'ws-auth-unlocked'}"
    data-ws-auth-card
    aria-label="Sign in and edit access status"
  >
    <div class="flex items-start gap-2">
      {#if isDataLocked}
        <Lock size={14} class="mt-0.5 shrink-0 text-vpro-navy" aria-hidden="true" />
      {:else}
        <Unlock size={14} class="mt-0.5 shrink-0 text-vpro-success" aria-hidden="true" />
      {/if}
      <div class="min-w-0 flex-1">
        {#if isSignedIn}
          <div class="truncate text-[11px] font-bold text-vpro-navy" title={authUserLabel}>
            {authUserLabel || 'Signed in'}
          </div>
          <div class="text-[10px] text-vpro-ink-secondary">
            {authRoleLabel || 'user'} · {isDataLocked ? 'Locked' : 'Unlocked'}
          </div>
        {:else}
          <div class="text-[11px] font-bold text-vpro-navy">Data locked</div>
          <div class="text-[10px] text-vpro-ink-secondary">Sign in to edit plots</div>
        {/if}
      </div>
    </div>
    <button
      type="button"
      class="ws-auth-btn"
      data-ws-auth-trigger
      disabled={busy || transitionWorking}
      onclick={() => onOpenAuthSignIn?.()}
    >
      <KeyRound size={12} aria-hidden="true" />
      <span>{isSignedIn ? 'Access & Sign Out' : 'Sign In'}</span>
    </button>
  </section>
{/if}

<div class="sidebar-footer">
  {projectCount}
  {isWebReadOnly ? 'dataset' : 'project'}{projectCount === 1 ? '' : 's'}
</div>

<style>
  .ws-meta-hint {
    font-size: 0.67rem;
    color: var(--vpro-ink-secondary, #475569);
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .ws-action-block {
    padding: 0.65rem 0.75rem;
    border-top: 1px solid rgba(0, 51, 102, 0.08);
  }

  .ws-export-btn {
    width: 100%;
    display: inline-flex;
    align-items: center;
    justify-content: center;
    gap: 0.4rem;
    padding: 0.42rem 0.6rem;
    border: 1px solid var(--vpro-navy, #003366);
    border-radius: 4px;
    background: var(--vpro-surface, #ffffff);
    color: var(--vpro-navy, #003366);
    font-size: 0.75rem;
    font-weight: 600;
    cursor: pointer;
  }

  .ws-export-btn:hover:not(:disabled) {
    background: var(--vpro-navy, #003366);
    color: #ffffff;
  }

  .ws-export-btn:disabled {
    opacity: 0.5;
    cursor: not-allowed;
  }

  .ws-auth-card {
    margin: 0.5rem 0.75rem 0.65rem;
    padding: 0.55rem 0.65rem;
    border-radius: 4px;
    border: 1px solid var(--vpro-border, #cbd5e1);
    display: flex;
    flex-direction: column;
    gap: 0.45rem;
  }

  .ws-auth-locked {
    background: var(--vpro-warning-bg, #fffbeb);
    border-color: var(--vpro-gold, #fcba19);
  }

  .ws-auth-unlocked {
    background: #f0fdf4;
    border-color: rgba(46, 133, 64, 0.4);
  }

  .ws-auth-btn {
    width: 100%;
    display: inline-flex;
    align-items: center;
    justify-content: center;
    gap: 0.35rem;
    padding: 0.32rem 0.5rem;
    border: 1px solid var(--vpro-navy, #003366);
    border-radius: 3px;
    background: var(--vpro-navy, #003366);
    color: #ffffff;
    font-size: 0.72rem;
    font-weight: 600;
    cursor: pointer;
  }

  .ws-auth-btn:hover:not(:disabled) {
    filter: brightness(1.08);
  }

  .ws-auth-btn:disabled {
    opacity: 0.5;
    cursor: not-allowed;
  }
</style>
