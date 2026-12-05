<script lang="ts">
  import { KeyRound, LogIn, Mail, UserPlus } from '@lucide/svelte';
  import type { ResetStep, SignedOutTab } from './authSignInPort';

  let {
    signedOutTab,
    resetStep = $bindable(),
    working,
    minPasswordLength,
    signInEmail = $bindable(),
    signInPassword = $bindable(),
    registerName = $bindable(),
    registerEmail = $bindable(),
    registerPassword = $bindable(),
    registerConfirmPassword = $bindable(),
    resetEmail = $bindable(),
    resetCode = $bindable(),
    resetNewPassword = $bindable(),
    resetConfirmPassword = $bindable(),
    onSwitchTab,
    onClearError,
    onPasswordSignIn,
    onRegisterAccount,
    onRequestPasswordReset,
    onConfirmPasswordReset,
  }: {
    signedOutTab: SignedOutTab;
    resetStep: ResetStep;
    working: boolean;
    minPasswordLength: number;
    signInEmail: string;
    signInPassword: string;
    registerName: string;
    registerEmail: string;
    registerPassword: string;
    registerConfirmPassword: string;
    resetEmail: string;
    resetCode: string;
    resetNewPassword: string;
    resetConfirmPassword: string;
    onSwitchTab: (tab: SignedOutTab) => void;
    onClearError: () => void;
    onPasswordSignIn: (event: SubmitEvent) => void;
    onRegisterAccount: (event: SubmitEvent) => void;
    onRequestPasswordReset: (event: SubmitEvent) => void;
    onConfirmPasswordReset: (event: SubmitEvent) => void;
  } = $props();
</script>

{#if signedOutTab === 'signin'}
  <form class="space-y-3" onsubmit={onPasswordSignIn} data-auth-signin-form>
    <label class="flex flex-col gap-1 text-[11px] font-semibold text-vpro-ink">
      <span>Email Address</span>
      <input
        type="email"
        autocomplete="email"
        required
        data-auth-signin-email
        bind:value={signInEmail}
        disabled={working}
        placeholder="name@example.ca"
        class="rounded border border-vpro-border bg-white px-2.5 py-1.5 text-xs text-vpro-ink focus:border-vpro-navy focus:outline-none"
      />
    </label>

    <label class="flex flex-col gap-1 text-[11px] font-semibold text-vpro-ink">
      <span>Password</span>
      <input
        type="password"
        autocomplete="current-password"
        required
        data-auth-signin-password
        bind:value={signInPassword}
        disabled={working}
        placeholder="Enter your password"
        class="rounded border border-vpro-border bg-white px-2.5 py-1.5 text-xs text-vpro-ink focus:border-vpro-navy focus:outline-none"
      />
    </label>

    <div class="flex flex-wrap items-center justify-between gap-2 pt-1">
      <button
        type="button"
        data-auth-forgot-link
        disabled={working}
        class="text-xs font-semibold text-vpro-navy underline hover:text-vpro-navy-dark disabled:opacity-50"
        onclick={() => onSwitchTab('reset')}
      >
        Forgot password?
      </button>

      <button
        type="submit"
        data-auth-signin-submit
        disabled={working}
        class="inline-flex items-center justify-center gap-1.5 rounded bg-vpro-navy px-4 py-2 text-xs font-semibold text-white hover:bg-vpro-navy-dark disabled:opacity-50"
      >
        <LogIn size={14} aria-hidden="true" />
        <span>{working ? 'Signing in...' : 'Sign In'}</span>
      </button>
    </div>
  </form>
{:else if signedOutTab === 'register'}
  <form class="space-y-3" onsubmit={onRegisterAccount} data-auth-register-form>
    <label class="flex flex-col gap-1 text-[11px] font-semibold text-vpro-ink">
      <span>Display Name</span>
      <input
        type="text"
        autocomplete="name"
        required
        data-auth-register-name
        bind:value={registerName}
        disabled={working}
        placeholder="e.g., Jane Botanist"
        class="rounded border border-vpro-border bg-white px-2.5 py-1.5 text-xs text-vpro-ink focus:border-vpro-navy focus:outline-none"
      />
    </label>

    <label class="flex flex-col gap-1 text-[11px] font-semibold text-vpro-ink">
      <span>Email Address</span>
      <input
        type="email"
        autocomplete="email"
        required
        data-auth-register-email
        bind:value={registerEmail}
        disabled={working}
        placeholder="name@example.ca"
        class="rounded border border-vpro-border bg-white px-2.5 py-1.5 text-xs text-vpro-ink focus:border-vpro-navy focus:outline-none"
      />
    </label>

    <div class="grid grid-cols-1 gap-2.5 sm:grid-cols-2">
      <label class="flex flex-col gap-1 text-[11px] font-semibold text-vpro-ink">
        <span>Password</span>
        <input
          type="password"
          autocomplete="new-password"
          minlength={minPasswordLength}
          required
          data-auth-register-password
          bind:value={registerPassword}
          disabled={working}
          placeholder="At least 10 characters"
          class="rounded border border-vpro-border bg-white px-2.5 py-1.5 text-xs text-vpro-ink focus:border-vpro-navy focus:outline-none"
        />
      </label>
      <label class="flex flex-col gap-1 text-[11px] font-semibold text-vpro-ink">
        <span>Confirm Password</span>
        <input
          type="password"
          autocomplete="new-password"
          minlength={minPasswordLength}
          required
          data-auth-register-confirm
          bind:value={registerConfirmPassword}
          disabled={working}
          placeholder="Re-enter password"
          class="rounded border border-vpro-border bg-white px-2.5 py-1.5 text-xs text-vpro-ink focus:border-vpro-navy focus:outline-none"
        />
      </label>
    </div>

    <p
      class="rounded border border-vpro-border bg-vpro-surface-subtle p-2.5 text-[11px] leading-relaxed text-vpro-ink-secondary"
    >
      New accounts start as <strong class="text-vpro-navy">Read-only</strong> on BECMaster and can edit local projects right
      away. Ask a BECMaster custodian to enable Staging (3-way merge) or Direct Edit access when needed.
    </p>

    <div class="flex justify-end">
      <button
        type="submit"
        data-auth-register-submit
        disabled={working}
        class="inline-flex items-center justify-center gap-1.5 rounded bg-vpro-navy px-4 py-2 text-xs font-semibold text-white hover:bg-vpro-navy-dark disabled:opacity-50"
      >
        <UserPlus size={14} aria-hidden="true" />
        <span>{working ? 'Creating account...' : 'Create Account'}</span>
      </button>
    </div>
  </form>
{:else if resetStep === 'request'}
  <form class="space-y-3" onsubmit={onRequestPasswordReset} data-auth-reset-request-form>
    <p class="leading-relaxed text-vpro-ink-secondary">
      Enter your account email and we will send an 8-character reset code. The code expires after 30 minutes.
    </p>
    <label class="flex flex-col gap-1 text-[11px] font-semibold text-vpro-ink">
      <span>Email Address</span>
      <input
        type="email"
        autocomplete="email"
        required
        data-auth-reset-email
        bind:value={resetEmail}
        disabled={working}
        placeholder="name@example.ca"
        class="rounded border border-vpro-border bg-white px-2.5 py-1.5 text-xs text-vpro-ink focus:border-vpro-navy focus:outline-none"
      />
    </label>
    <div class="flex flex-wrap items-center justify-between gap-2 pt-1">
      <button
        type="button"
        data-auth-has-code-link
        disabled={working}
        class="text-xs font-semibold text-vpro-navy underline hover:text-vpro-navy-dark disabled:opacity-50"
        onclick={() => {
          onClearError();
          resetStep = 'confirm';
        }}
      >
        Already have a reset code?
      </button>
      <button
        type="submit"
        data-auth-reset-request-submit
        disabled={working}
        class="inline-flex items-center justify-center gap-1.5 rounded bg-vpro-navy px-4 py-2 text-xs font-semibold text-white hover:bg-vpro-navy-dark disabled:opacity-50"
      >
        <Mail size={14} aria-hidden="true" />
        <span>{working ? 'Sending code...' : 'Send Reset Code'}</span>
      </button>
    </div>
  </form>
{:else}
  <form class="space-y-3" onsubmit={onConfirmPasswordReset} data-auth-reset-confirm-form>
    <p class="leading-relaxed text-vpro-ink-secondary">
      Enter the 8-character code from your email and choose a new password (at least 10 characters). You will be signed
      in right away.
    </p>
    <div class="grid grid-cols-1 gap-2.5 sm:grid-cols-2">
      <label class="flex flex-col gap-1 text-[11px] font-semibold text-vpro-ink">
        <span>Email Address</span>
        <input
          type="email"
          autocomplete="email"
          required
          data-auth-reset-email
          bind:value={resetEmail}
          disabled={working}
          placeholder="name@example.ca"
          class="rounded border border-vpro-border bg-white px-2.5 py-1.5 text-xs text-vpro-ink focus:border-vpro-navy focus:outline-none"
        />
      </label>
      <label class="flex flex-col gap-1 text-[11px] font-semibold text-vpro-ink">
        <span>8-Character Reset Code</span>
        <input
          type="text"
          autocomplete="one-time-code"
          maxlength="8"
          required
          data-auth-reset-code
          bind:value={resetCode}
          disabled={working}
          placeholder="ABCD2345"
          class="rounded border border-vpro-border bg-white px-2.5 py-1.5 font-mono text-xs uppercase tracking-widest text-vpro-ink focus:border-vpro-navy focus:outline-none"
        />
      </label>
    </div>
    <div class="grid grid-cols-1 gap-2.5 sm:grid-cols-2">
      <label class="flex flex-col gap-1 text-[11px] font-semibold text-vpro-ink">
        <span>New Password</span>
        <input
          type="password"
          autocomplete="new-password"
          minlength={minPasswordLength}
          required
          data-auth-reset-password
          bind:value={resetNewPassword}
          disabled={working}
          placeholder="At least 10 characters"
          class="rounded border border-vpro-border bg-white px-2.5 py-1.5 text-xs text-vpro-ink focus:border-vpro-navy focus:outline-none"
        />
      </label>
      <label class="flex flex-col gap-1 text-[11px] font-semibold text-vpro-ink">
        <span>Confirm New Password</span>
        <input
          type="password"
          autocomplete="new-password"
          minlength={minPasswordLength}
          required
          data-auth-reset-confirm
          bind:value={resetConfirmPassword}
          disabled={working}
          placeholder="Re-enter new password"
          class="rounded border border-vpro-border bg-white px-2.5 py-1.5 text-xs text-vpro-ink focus:border-vpro-navy focus:outline-none"
        />
      </label>
    </div>
    <div class="flex flex-wrap items-center justify-between gap-2 pt-1">
      <button
        type="button"
        data-auth-reset-back
        disabled={working}
        class="text-xs font-semibold text-vpro-navy underline hover:text-vpro-navy-dark disabled:opacity-50"
        onclick={() => {
          onClearError();
          resetStep = 'request';
        }}
      >
        Request a new code
      </button>
      <button
        type="submit"
        data-auth-reset-confirm-submit
        disabled={working}
        class="inline-flex items-center justify-center gap-1.5 rounded bg-vpro-navy px-4 py-2 text-xs font-semibold text-white hover:bg-vpro-navy-dark disabled:opacity-50"
      >
        <KeyRound size={14} aria-hidden="true" />
        <span>{working ? 'Updating password...' : 'Reset Password & Sign In'}</span>
      </button>
    </div>
  </form>
{/if}
