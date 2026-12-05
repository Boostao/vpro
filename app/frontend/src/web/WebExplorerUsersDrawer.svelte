<script lang="ts">
  import { X } from '@lucide/svelte';
  import ModalDialogTrap from '../shared/ModalDialogTrap.svelte';
  import { formatError } from '../shared/readRequests';
  import type { AuthSessionSummary } from '../shell/AuthSignInModal.svelte';
  import type { WebAuthClient } from './webAuthClient';

  let {
    port,
    authSession,
    onclose,
  }: {
    port: WebAuthClient;
    authSession: AuthSessionSummary | null;
    onclose: () => void;
  } = $props();
</script>

<div class="web-users-drawer-backdrop" data-web-users-drawer>
  <div role="dialog" aria-modal="true" aria-labelledby="web-users-drawer-title" class="web-users-drawer-panel">
    <ModalDialogTrap onEscape={onclose} initialFocusSelector="[data-web-users-drawer-close]" />
    <header class="web-users-drawer-head">
      <div class="web-users-drawer-heading">
        <div class="web-users-drawer-eyebrow">BECMaster Administration</div>
        <h2 id="web-users-drawer-title" class="web-users-drawer-title">Users &amp; Roles</h2>
      </div>
      <button
        type="button"
        class="web-users-drawer-close"
        aria-label="Close Users & Roles drawer"
        data-web-users-drawer-close
        onclick={onclose}
      >
        <X size={16} aria-hidden="true" />
      </button>
    </header>
    <div class="web-users-drawer-body">
      {#await import('../admin/AuthUsersAdminPanel.svelte')}
        <p role="status" class="web-deferred-status">Loading user directory...</p>
      {:then { default: AuthUsersAdminPanel }}
        <AuthUsersAdminPanel
          {port}
          currentUserId={authSession?.userId ?? ''}
          currentUserEmail={authSession?.email ?? ''}
        />
      {:catch loadError}
        <p role="alert" class="web-deferred-error">
          Users &amp; Roles could not load: {formatError(loadError)}
        </p>
      {/await}
    </div>
  </div>
</div>

<style>
  .web-users-drawer-backdrop {
    position: fixed;
    inset: 0;
    z-index: 110;
    background: rgba(0, 34, 68, 0.5);
    display: flex;
    justify-content: flex-end;
  }

  .web-users-drawer-panel {
    width: min(720px, 100vw);
    height: 100%;
    display: flex;
    flex-direction: column;
    background: #ffffff;
    color: var(--vpro-ink, #313132);
    border-left: 1px solid var(--vpro-border, #d1d5db);
    box-shadow: -8px 0 28px rgba(0, 34, 68, 0.24);
  }

  .web-users-drawer-head {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 12px;
    padding: 12px 16px;
    background: var(--vpro-navy, #003366);
    border-bottom: 3px solid var(--vpro-gold, #fcba19);
    color: #ffffff;
    flex-shrink: 0;
  }

  .web-users-drawer-heading {
    display: flex;
    flex-direction: column;
    gap: 2px;
  }

  .web-users-drawer-eyebrow {
    font-size: 10.5px;
    font-weight: 700;
    letter-spacing: 0.06em;
    text-transform: uppercase;
    color: var(--vpro-gold, #fcba19);
  }

  .web-users-drawer-title {
    margin: 0;
    font-size: 16px;
    font-weight: 700;
    color: #ffffff;
  }

  .web-users-drawer-close {
    display: inline-flex;
    align-items: center;
    justify-content: center;
    width: 30px;
    height: 30px;
    border-radius: 4px;
    border: 1px solid rgba(255, 255, 255, 0.3);
    background: rgba(255, 255, 255, 0.1);
    color: #ffffff;
    cursor: pointer;
  }

  .web-users-drawer-close:hover {
    background: rgba(255, 255, 255, 0.2);
  }

  .web-users-drawer-body {
    flex: 1;
    min-height: 0;
    overflow-y: auto;
    padding: 16px;
  }

  .web-deferred-status {
    margin: 0;
    padding: 18px 16px;
    font-size: 13px;
    color: var(--vpro-ink-secondary, #4b5563);
  }

  .web-deferred-error {
    margin: 14px 16px;
    padding: 10px 12px;
    border-radius: 4px;
    background: var(--vpro-error-bg, #fbeaea);
    border: 1px solid var(--vpro-error-border, #e59ba0);
    color: var(--vpro-error-ink, #a61b20);
    font-size: 13px;
  }
</style>
