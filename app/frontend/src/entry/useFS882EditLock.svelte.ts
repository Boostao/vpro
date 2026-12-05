import { untrack } from 'svelte';
import { ContextService } from '../../bindings/github.com/boostao/vpro/app';
import type { EditLockState } from '../../bindings/github.com/boostao/vpro/app/internal/vprocore/models';
import { IS_WEB_READONLY } from '../web/runtimeMode';
import { makeLockedEditState } from './fs882FormControllerTypes';

export function createFS882EditLock(params: { siviContextId: string; getActiveContextId: () => string | undefined }) {
  let editLock = $state<EditLockState | null>(IS_WEB_READONLY ? makeLockedEditState('Web viewer is read-only.') : null);
  let editLockRequest = 0;

  const authEditLocked = $derived(IS_WEB_READONLY || Boolean(editLock?.locked));

  async function refreshEditLock(ctxId = params.siviContextId): Promise<void> {
    if (IS_WEB_READONLY) {
      editLock = makeLockedEditState('Web viewer is read-only.');
      return;
    }
    if (typeof ContextService?.GetEditLockStatus !== 'function') return;
    const req = ++editLockRequest;
    try {
      const status = await ContextService.GetEditLockStatus(ctxId);
      if (req !== editLockRequest) return;
      if (status && typeof status === 'object' && typeof status.locked === 'boolean') {
        editLock = status;
      }
    } catch {
      if (req !== editLockRequest) return;
      editLock = makeLockedEditState('Data is locked (read-only). Sign in from Work Space to edit.');
    }
  }

  function requestSignIn() {
    if (
      typeof window !== 'undefined' &&
      typeof window.dispatchEvent === 'function' &&
      typeof CustomEvent === 'function'
    ) {
      window.dispatchEvent(new CustomEvent('vpro:open-signin'));
    }
  }

  $effect(() => {
    const activeCtx = params.getActiveContextId() ?? params.siviContextId;
    untrack(() => void refreshEditLock(activeCtx));
    if (IS_WEB_READONLY || typeof window === 'undefined' || typeof window.addEventListener !== 'function') {
      return;
    }
    const handleAuthChanged = () => {
      void refreshEditLock(params.getActiveContextId() ?? params.siviContextId);
    };
    window.addEventListener('vpro:auth-changed', handleAuthChanged);
    return () => {
      window.removeEventListener('vpro:auth-changed', handleAuthChanged);
    };
  });

  return {
    get editLock() {
      return editLock;
    },
    get authEditLocked() {
      return authEditLocked;
    },
    refreshEditLock,
    requestSignIn,
  };
}

export type FS882EditLockController = ReturnType<typeof createFS882EditLock>;
