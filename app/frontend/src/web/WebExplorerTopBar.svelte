<script lang="ts">
  import {
    BarChart3,
    ExternalLink,
    FileText,
    LogIn,
    Map as MapIcon,
    MessageSquarePlus,
    Table2,
    UserCircle,
    Users,
  } from '@lucide/svelte';
  import type { ProjectState } from '../../bindings/github.com/boostao/vpro/app';
  import type { WebExplorerTabId } from './webBECMasterFilter';
  import type { WebExternalLink } from './webMeta';

  let {
    activeTab = $bindable(),
    snapshotId,
    snapshotDate,
    snapshotTotalPlots,
    redacted,
    redactionNotice,
    externalLinks,
    authEnabled,
    isAuthSignedIn,
    isAuthCustodian,
    authDisplayName,
    authRoleShortLabel,
    usersDrawerOpen = $bindable(false),
    onOpenAuthModal,
    onOpenFeedback,
    showContextSelectors,
    ctxState,
    switchingContext,
    onSwitchContext,
  }: {
    activeTab: WebExplorerTabId;
    snapshotId: string;
    snapshotDate: string;
    snapshotTotalPlots: number;
    redacted: boolean;
    redactionNotice: string;
    externalLinks: readonly WebExternalLink[];
    authEnabled: boolean;
    isAuthSignedIn: boolean;
    isAuthCustodian: boolean;
    authDisplayName: string;
    authRoleShortLabel: string;
    usersDrawerOpen: boolean;
    onOpenAuthModal: () => void;
    onOpenFeedback?: () => void;
    showContextSelectors: boolean;
    ctxState: ProjectState | null;
    switchingContext: boolean;
    onSwitchContext: (partial: { project?: string; su?: string; hierarchy?: string }) => void;
  } = $props();

  const availableProjects = $derived(ctxState?.projects ?? []);
  const availableSUs = $derived(ctxState?.sus ?? []);
  const availableHierarchies = $derived(ctxState?.hierarchies ?? []);
  const provenanceSummary = $derived(
    [snapshotId, snapshotDate, snapshotTotalPlots > 0 ? `${snapshotTotalPlots.toLocaleString()} plots` : '']
      .filter(Boolean)
      .join(' · ')
  );
</script>

<!-- BC Gov Top Navigation Bar -->
<header class="web-topbar" data-web-topbar>
  <div class="web-topbar-row">
    <div class="web-brand">
      <svg
        width="30"
        height="30"
        viewBox="0 0 32 32"
        fill="none"
        xmlns="http://www.w3.org/2000/svg"
        aria-hidden="true"
        focusable="false"
      >
        <rect width="32" height="32" rx="6" fill="#002244" />
        <rect y="28" width="32" height="4" fill="#FCBA19" />
        <g transform="translate(2.5 0.5) scale(0.0263)">
          <path
            d="M512 162L216 286V512C216 681 342 827 512 864C682 827 808 681 808 512V286Z"
            fill="#1E5128"
            stroke="#FCBA19"
            stroke-width="48"
            stroke-linejoin="round"
          />
          <path d="M488 614H536L542 754Q512 764 482 754Z" fill="#FCBA19" />
          <path d="M512 454L698 654Q512 618 326 654Z" fill="#FFFFFF" />
          <path d="M512 344L656 518Q512 488 368 518Z" fill="#FFFFFF" />
          <path d="M512 244L614 396Q512 372 410 396Z" fill="#FFFFFF" />
        </g>
      </svg>
      <div class="web-brand-text">
        <h1 class="web-brand-title">VPro — BECMaster Explorer</h1>
        <div class="web-provenance-row">
          <span class="web-provenance-chip tabular-nums" data-web-snapshot-badge>
            {provenanceSummary}
          </span>
          {#if redacted}
            <span class="web-redaction-pill" title={redactionNotice} data-web-redaction-badge>
              <svg
                width="12"
                height="12"
                viewBox="0 0 24 24"
                fill="none"
                stroke="currentColor"
                stroke-width="2.2"
                aria-hidden="true"
              >
                <path d="M12 22s8-4 8-10V5l-8-3-8 3v7c0 6 8 10 8 10z" />
                <line x1="12" y1="8" x2="12" y2="12" />
                <line x1="12" y1="16" x2="12.01" y2="16" />
              </svg>
              <span>10 km Rare-Plant Protection</span>
            </span>
          {/if}
        </div>
      </div>
    </div>

    <!-- View Tabs -->
    <nav class="web-view-tabs" aria-label="Explorer views" data-web-view-tabs>
      <button
        type="button"
        class="web-tab-btn"
        class:active={activeTab === 'map'}
        aria-current={activeTab === 'map' ? 'page' : undefined}
        title="Map & Filter (Alt+1)"
        onclick={() => (activeTab = 'map')}
        data-web-tab="map"
      >
        <MapIcon size={14} aria-hidden="true" />
        <span>Map &amp; Filter</span>
      </button>
      <button
        type="button"
        class="web-tab-btn"
        class:active={activeTab === 'datasheet'}
        aria-current={activeTab === 'datasheet' ? 'page' : undefined}
        title="Datasheet (Alt+2)"
        onclick={() => (activeTab = 'datasheet')}
        data-web-tab="datasheet"
      >
        <Table2 size={14} aria-hidden="true" />
        <span>Datasheet</span>
      </button>
      <button
        type="button"
        class="web-tab-btn"
        class:active={activeTab === 'reports'}
        aria-current={activeTab === 'reports' ? 'page' : undefined}
        title="Reports (Alt+3)"
        onclick={() => (activeTab = 'reports')}
        data-web-tab="reports"
      >
        <FileText size={14} aria-hidden="true" />
        <span>Reports</span>
      </button>
      <button
        type="button"
        class="web-tab-btn"
        class:active={activeTab === 'analysis'}
        aria-current={activeTab === 'analysis' ? 'page' : undefined}
        title="Analysis (Alt+4)"
        onclick={() => (activeTab = 'analysis')}
        data-web-tab="analysis"
      >
        <BarChart3 size={14} aria-hidden="true" />
        <span>Analysis</span>
      </button>
    </nav>

    <!-- External BEC Links, Feedback & Account Controls -->
    <div class="web-topbar-right">
      {#if externalLinks.length > 0}
        <nav class="web-ext-links" aria-label="External BEC resources" data-web-external-links>
          {#each externalLinks as link (link.url)}
            <a
              href={link.url}
              target="_blank"
              rel="noopener noreferrer"
              class="web-ext-link"
              title={link.description || link.label}
              data-web-external-link={link.label}
            >
              <span>{link.label}</span>
              <ExternalLink size={11} aria-hidden="true" />
            </a>
          {/each}
        </nav>
      {/if}

      {#if onOpenFeedback}
        <button
          type="button"
          class="web-feedback-btn"
          title="Report an issue or suggest an improvement"
          data-web-feedback-button
          onclick={onOpenFeedback}
        >
          <MessageSquarePlus size={13} aria-hidden="true" />
          <span>Feedback</span>
        </button>
      {/if}

      {#if authEnabled}
        <div class="web-auth-controls" data-web-auth-controls>
          {#if isAuthCustodian}
            <button
              type="button"
              class="web-users-btn"
              class:active={usersDrawerOpen}
              aria-expanded={usersDrawerOpen}
              data-web-users-drawer-trigger
              onclick={() => {
                usersDrawerOpen = !usersDrawerOpen;
              }}
            >
              <Users size={13} aria-hidden="true" />
              <span>Users &amp; Roles</span>
            </button>
          {/if}

          <button
            type="button"
            class="web-auth-btn"
            class:signed-in={isAuthSignedIn}
            data-web-auth-button
            onclick={onOpenAuthModal}
          >
            {#if isAuthSignedIn}
              <UserCircle size={14} aria-hidden="true" />
              <span class="web-auth-name">{authDisplayName}</span>
              <span class="web-auth-role-pill" data-web-auth-role-pill>{authRoleShortLabel}</span>
            {:else}
              <LogIn size={13} aria-hidden="true" />
              <span>Sign In</span>
            {/if}
          </button>
        </div>
      {/if}
    </div>
  </div>

  <!-- Optional Compact Dataset / SU / Hierarchy Context Selector -->
  {#if showContextSelectors && ctxState}
    <div class="web-context-bar" data-web-context-bar>
      {#if availableProjects.length > 1}
        <label class="web-ctx-field">
          <span>Dataset</span>
          <select
            value={ctxState.activeProject}
            disabled={switchingContext}
            onchange={(e) => onSwitchContext({ project: e.currentTarget.value })}
            data-web-dataset-select
          >
            {#each availableProjects as proj (proj.name)}
              <option value={proj.name}>{proj.name}</option>
            {/each}
          </select>
        </label>
      {/if}
      {#if availableSUs.length > 0}
        <label class="web-ctx-field">
          <span>Site Unit (SU)</span>
          <select
            value={ctxState.activeSU || 'None'}
            disabled={switchingContext}
            onchange={(e) => onSwitchContext({ su: e.currentTarget.value })}
            data-web-su-select
          >
            <option value="None">All Plots (No SU filter)</option>
            {#each availableSUs as su (su.name)}
              <option value={su.name}>{su.name}</option>
            {/each}
          </select>
        </label>
      {/if}
      {#if availableHierarchies.length > 0}
        <label class="web-ctx-field">
          <span>Hierarchy</span>
          <select
            value={ctxState.activeHierarchy || 'None'}
            disabled={switchingContext}
            onchange={(e) => onSwitchContext({ hierarchy: e.currentTarget.value })}
            data-web-hierarchy-select
          >
            <option value="None">None</option>
            {#each availableHierarchies as h (h.name)}
              <option value={h.name}>{h.name}</option>
            {/each}
          </select>
        </label>
      {/if}
    </div>
  {/if}
</header>

<style>
  .web-topbar {
    background: var(--vpro-navy, #003366);
    color: #ffffff;
    border-bottom: 3px solid var(--vpro-gold, #fcba19);
    flex-shrink: 0;
  }

  .web-topbar-row {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    justify-content: space-between;
    gap: 12px;
    padding: 8px 16px;
  }

  .web-brand {
    display: flex;
    align-items: center;
    gap: 10px;
    min-width: 0;
  }

  .web-brand-text {
    display: flex;
    flex-direction: column;
    gap: 2px;
    min-width: 0;
  }

  .web-brand-title {
    margin: 0;
    font-size: 16px;
    font-weight: 700;
    letter-spacing: -0.01em;
    color: #ffffff;
    line-height: 1.2;
  }

  .web-provenance-row {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 6px;
  }

  .web-provenance-chip {
    font-size: 11px;
    color: rgba(255, 255, 255, 0.88);
  }

  .web-redaction-pill {
    display: inline-flex;
    align-items: center;
    gap: 4px;
    padding: 1px 6px;
    border-radius: 3px;
    background: var(--vpro-gold, #fcba19);
    color: #002244;
    font-size: 10.5px;
    font-weight: 700;
  }

  .web-view-tabs {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 4px;
  }

  .web-tab-btn {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    padding: 6px 12px;
    border-radius: 4px;
    border: 1px solid rgba(255, 255, 255, 0.22);
    background: rgba(255, 255, 255, 0.08);
    color: #ffffff;
    font-size: 12.5px;
    font-weight: 600;
    cursor: pointer;
  }

  .web-tab-btn:hover {
    background: rgba(255, 255, 255, 0.16);
  }

  .web-tab-btn.active {
    background: var(--vpro-gold, #fcba19);
    border-color: var(--vpro-gold, #fcba19);
    color: #002244;
    font-weight: 700;
  }

  .web-topbar-right {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 8px;
  }

  .web-ext-links {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 6px;
  }

  .web-auth-controls {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 6px;
  }

  .web-users-btn {
    display: inline-flex;
    align-items: center;
    gap: 5px;
    padding: 5px 10px;
    border-radius: 4px;
    border: 1px solid var(--vpro-gold, #fcba19);
    background: rgba(252, 186, 25, 0.16);
    color: #ffffff;
    font-size: 12px;
    font-weight: 700;
    cursor: pointer;
  }

  .web-users-btn:hover,
  .web-users-btn.active {
    background: var(--vpro-gold, #fcba19);
    color: #002244;
  }

  .web-auth-btn {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    padding: 5px 10px;
    border-radius: 4px;
    border: 1px solid rgba(255, 255, 255, 0.45);
    background: rgba(255, 255, 255, 0.12);
    color: #ffffff;
    font-size: 12px;
    font-weight: 600;
    cursor: pointer;
  }

  .web-auth-btn:hover {
    background: rgba(255, 255, 255, 0.22);
  }

  .web-auth-btn.signed-in {
    background: #ffffff;
    border-color: #ffffff;
    color: var(--vpro-navy, #003366);
  }

  .web-auth-btn.signed-in:hover {
    background: #f2f4f6;
  }

  .web-auth-name {
    max-width: 140px;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .web-auth-role-pill {
    padding: 1px 6px;
    border-radius: 3px;
    background: var(--vpro-navy, #003366);
    color: #ffffff;
    font-size: 10px;
    font-weight: 700;
  }

  .web-ext-link {
    display: inline-flex;
    align-items: center;
    gap: 4px;
    padding: 5px 9px;
    border-radius: 4px;
    border: 1px solid rgba(252, 186, 25, 0.45);
    color: #ffffff;
    text-decoration: none;
    font-size: 12px;
    font-weight: 600;
  }

  .web-ext-link:hover {
    background: rgba(252, 186, 25, 0.18);
  }

  .web-feedback-btn {
    display: inline-flex;
    align-items: center;
    gap: 5px;
    padding: 5px 10px;
    border-radius: 4px;
    border: 1px solid var(--vpro-gold, #fcba19);
    background: rgba(252, 186, 25, 0.14);
    color: #ffffff;
    font-size: 12px;
    font-weight: 700;
    cursor: pointer;
  }

  .web-feedback-btn:hover {
    background: var(--vpro-gold, #fcba19);
    color: #002244;
  }

  .web-feedback-btn:focus-visible {
    outline: 2px solid var(--vpro-gold, #fcba19);
    outline-offset: 2px;
  }

  .web-context-bar {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 12px;
    padding: 6px 16px;
    background: var(--vpro-navy-dark, #002244);
    border-top: 1px solid rgba(255, 255, 255, 0.12);
  }

  .web-ctx-field {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    font-size: 11.5px;
    font-weight: 600;
    color: rgba(255, 255, 255, 0.88);
  }

  .web-ctx-field select {
    padding: 3px 8px;
    border-radius: 4px;
    border: 1px solid rgba(255, 255, 255, 0.25);
    background: #ffffff;
    color: var(--vpro-ink, #313132);
    font-size: 12px;
  }
</style>
