<script lang="ts">
  import { Plus, Trash2, Upload } from '@lucide/svelte';
  import type { WorkspaceResourceKind } from './workspaceSidebarOps';

  let {
    kind,
    attachTitle,
    removeTitle,
    newTitle,
    disabled,
    removeDisabled,
    onAttach,
    onRemove,
    onNew,
  }: {
    kind: WorkspaceResourceKind;
    attachTitle: string;
    removeTitle: string;
    newTitle: string;
    disabled: boolean;
    removeDisabled: boolean;
    onAttach: () => void;
    onRemove: () => void;
    onNew: () => void;
  } = $props();
</script>

<div class="ws-btn-row">
  <button type="button" class="ws-act-btn" data-ws-attach={kind} title={attachTitle} {disabled} onclick={onAttach}>
    <Upload size={11} aria-hidden="true" />Attach
  </button>
  <button
    type="button"
    class="ws-act-btn"
    data-ws-remove={kind}
    title={removeTitle}
    disabled={disabled || removeDisabled}
    onclick={onRemove}
  >
    <Trash2 size={11} aria-hidden="true" />Remove
  </button>
  <button type="button" class="ws-act-btn" data-ws-new={kind} title={newTitle} {disabled} onclick={onNew}>
    <Plus size={11} aria-hidden="true" />New
  </button>
</div>

<style>
  .ws-btn-row {
    display: inline-flex;
    align-items: center;
    gap: 0.2rem;
  }

  .ws-act-btn {
    display: inline-flex;
    align-items: center;
    gap: 0.18rem;
    padding: 0.14rem 0.36rem;
    border: 1px solid var(--vpro-border, #cbd5e1);
    border-radius: 3px;
    background: var(--vpro-surface, #ffffff);
    color: var(--vpro-navy, #003366);
    font-size: 0.65rem;
    font-weight: 600;
    line-height: 1.25;
    cursor: pointer;
  }

  .ws-act-btn:hover:not(:disabled) {
    background: var(--vpro-navy-tint, #edf2f7);
    border-color: var(--vpro-navy, #003366);
  }

  .ws-act-btn:disabled {
    opacity: 0.45;
    cursor: not-allowed;
  }
</style>
