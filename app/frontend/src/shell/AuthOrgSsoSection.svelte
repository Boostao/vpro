<script lang="ts">
  import { LogIn, ShieldCheck } from '@lucide/svelte';

  let {
    providerHint = $bindable(),
    working,
    pendingAuthUrl,
    onOrganizationSignIn,
  }: {
    providerHint: string;
    working: boolean;
    pendingAuthUrl: string;
    onOrganizationSignIn: () => void;
  } = $props();
</script>

<section
  aria-label="Organization Single Sign-On"
  data-auth-org-section
  class="space-y-2.5 rounded border border-vpro-border bg-vpro-surface-subtle p-3.5"
>
  <div class="flex items-center gap-2 font-semibold text-vpro-navy">
    <ShieldCheck size={15} aria-hidden="true" />
    <span>Organization Single Sign-On</span>
  </div>
  <p class="leading-relaxed text-vpro-ink-secondary">
    Sign in through your organization directory if your team uses single sign-on.
  </p>
  <div class="flex flex-wrap items-center gap-2">
    <label for="auth-provider-hint" class="sr-only">Organization account type</label>
    <select
      id="auth-provider-hint"
      bind:value={providerHint}
      disabled={working}
      class="rounded border border-vpro-border bg-white px-2.5 py-1.5 text-xs text-vpro-ink"
    >
      <option value="">Choose at organization login</option>
      <option value="idir">Staff account</option>
      <option value="bceidbusiness">Partner organization account</option>
    </select>
    <button
      type="button"
      data-auth-org-signin
      disabled={working}
      class="inline-flex flex-1 items-center justify-center gap-1.5 rounded border border-vpro-navy bg-white px-3 py-1.5 text-xs font-semibold text-vpro-navy hover:bg-vpro-navy-tint disabled:opacity-50"
      onclick={onOrganizationSignIn}
    >
      <LogIn size={13} aria-hidden="true" />
      <span>{working ? 'Waiting for sign-in...' : 'Sign in with Organization Account'}</span>
    </button>
  </div>
  {#if pendingAuthUrl}
    <div class="rounded border border-vpro-border bg-white p-2.5 text-[11px]">
      <div class="font-semibold text-vpro-navy">Browser did not open automatically</div>
      <p class="mt-0.5 text-vpro-ink-secondary">Open this sign-in address in your web browser:</p>
      <div class="mt-1 break-all font-mono text-[10px] text-vpro-ink">{pendingAuthUrl}</div>
    </div>
  {/if}
</section>
