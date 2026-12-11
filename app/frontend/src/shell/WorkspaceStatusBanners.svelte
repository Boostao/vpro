<script lang="ts">
  let {
    region = 'banners',
    buildMode = '',
    appVersion = '',
    shortBuildCommit = '',
    releaseChannel = 'stable',
    startupFailed = false,
    diagnostics = [],
    onopenabout = () => {},
  }: {
    region?: 'badge' | 'banners';
    buildMode?: string;
    appVersion?: string;
    shortBuildCommit?: string;
    releaseChannel?: string;
    startupFailed?: boolean;
    diagnostics?: Array<{ file: string; message: string }>;
    onopenabout?: () => void;
  } = $props();
</script>

{#if region === 'badge'}
  {#if buildMode === 'dev'}
    <button
      type="button"
      data-build-tier-badge="dev"
      title="Local developer build — open About VPro & diagnostics"
      class="ml-1.5 rounded border border-vpro-gold bg-vpro-navy px-2 py-0.5 font-mono text-[11px] font-semibold tracking-tight text-vpro-gold hover:bg-vpro-navy-dark"
      onclick={() => {
        if (!startupFailed) onopenabout();
      }}
    >
      DEV BUILD · v{appVersion || '2.0.0-dev'}{shortBuildCommit ? ` · ${shortBuildCommit}` : ''}
    </button>
  {:else if buildMode === 'alpha'}
    <button
      type="button"
      data-build-tier-badge="alpha"
      title="Alpha preview build — open About VPro & verification details"
      class="ml-1.5 rounded border border-vpro-navy bg-vpro-gold px-2 py-0.5 font-mono text-[11px] font-bold tracking-tight text-vpro-navy hover:brightness-95"
      onclick={() => {
        if (!startupFailed) onopenabout();
      }}
    >
      ALPHA PREVIEW (v{appVersion})
    </button>
  {:else if buildMode === 'release' && releaseChannel === 'experimental'}
    <button
      type="button"
      data-build-tier-badge="experimental"
      title="Experimental release channel enabled in settings"
      class="ml-1.5 rounded border border-white/40 bg-white/10 px-2 py-0.5 font-mono text-[11px] font-semibold uppercase tracking-tight text-white hover:bg-white/20"
      onclick={() => {
        if (!startupFailed) onopenabout();
      }}
    >
      EXPERIMENTAL CHANNEL
    </button>
  {/if}
{:else if diagnostics.length > 0}
  <div class="project-warning" role="status">
    <strong>Some project files could not be opened.</strong>
    {#each diagnostics as diagnostic (diagnostic.file)}
      <div>{diagnostic.file}: {diagnostic.message}</div>
    {/each}
  </div>
{/if}
