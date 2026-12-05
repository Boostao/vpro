<script lang="ts">
  import { onDestroy, onMount } from 'svelte';
  import { findFocusableElements, installGlobalAriaModalTabTrap, trapDialogTabKey } from './dialogA11y';

  let {
    onEscape,
    escapeDisabled = false,
    trapFocus = true,
    initialFocusSelector = '',
  }: {
    onEscape?: () => void;
    escapeDisabled?: boolean;
    trapFocus?: boolean;
    initialFocusSelector?: string;
  } = $props();

  let markerEl: HTMLSpanElement | undefined = $state();
  let previousFocus: HTMLElement | null = null;
  let dialogEl: HTMLElement | null = null;

  function isVisible(el: HTMLElement): boolean {
    if (el.hidden || el.getAttribute('aria-hidden') === 'true') return false;
    let cur: HTMLElement | null = el;
    while (cur) {
      if (cur.hidden || cur.getAttribute('aria-hidden') === 'true') return false;
      if (typeof getComputedStyle === 'function') {
        const style = getComputedStyle(cur);
        if (style.display === 'none' || style.visibility === 'hidden') return false;
      }
      cur = cur.parentElement;
    }
    return true;
  }

  function focusInsideDialog(root: HTMLElement) {
    const doc = root.ownerDocument ?? document;
    if (!root.isConnected) return;
    if (root.contains(doc.activeElement) && doc.activeElement !== root) return;
    if (initialFocusSelector) {
      const target = root.querySelector<HTMLElement>(initialFocusSelector);
      if (target && !target.hasAttribute('disabled') && isVisible(target)) {
        target.focus();
        return;
      }
    }
    const marked = root.querySelector<HTMLElement>('[data-dialog-autofocus]');
    if (marked && !marked.hasAttribute('disabled') && isVisible(marked)) {
      marked.focus();
      return;
    }
    const focusable = findFocusableElements(root);
    if (focusable.length > 0) {
      focusable[0].focus();
    } else {
      if (root.tabIndex < 0) root.tabIndex = -1;
      root.focus();
    }
  }

  function handleWindowKeydown(event: KeyboardEvent) {
    if (!dialogEl || !dialogEl.isConnected) return;
    const doc = dialogEl.ownerDocument ?? document;
    const visibleDialogs = Array.from(doc.querySelectorAll<HTMLElement>('[role="dialog"]')).filter(isVisible);
    if (visibleDialogs.length > 0 && visibleDialogs[visibleDialogs.length - 1] !== dialogEl) return;

    if (event.key === 'Tab' && trapFocus) {
      trapDialogTabKey(event, dialogEl);
      return;
    }
    if (event.key === 'Escape' && onEscape && !escapeDisabled) {
      event.preventDefault();
      event.stopPropagation();
      onEscape();
    }
  }

  onMount(() => {
    const host = markerEl?.closest<HTMLElement>('[role="dialog"]') ?? markerEl?.parentElement ?? null;
    dialogEl = host;
    const doc = host?.ownerDocument ?? (typeof document !== 'undefined' ? document : undefined);
    if (doc) {
      installGlobalAriaModalTabTrap(doc);
      if (doc.activeElement instanceof HTMLElement && (!host || !host.contains(doc.activeElement))) {
        previousFocus = doc.activeElement;
      }
    }
    if (host) {
      if (!host.hasAttribute('tabindex')) host.setAttribute('tabindex', '-1');
      focusInsideDialog(host);
      queueMicrotask(() => {
        if (dialogEl) focusInsideDialog(dialogEl);
      });
    }
    const win = doc?.defaultView ?? (typeof window !== 'undefined' ? window : undefined);
    win?.addEventListener('keydown', handleWindowKeydown, true);
    return () => {
      win?.removeEventListener('keydown', handleWindowKeydown, true);
    };
  });

  onDestroy(() => {
    const target = previousFocus;
    previousFocus = null;
    dialogEl = null;
    if (target) {
      queueMicrotask(() => {
        if (target.isConnected) {
          target.focus();
        }
      });
    }
  });
</script>

<span bind:this={markerEl} hidden aria-hidden="true" data-modal-dialog-trap></span>
