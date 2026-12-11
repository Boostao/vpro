import { Browser } from '@wailsio/runtime';
import { IS_WEB_READONLY } from '../web/runtimeMode';

export interface ExternalUrlOpenDeps {
  openUrl?: (url: string) => Promise<void> | void;
  windowOpen?: (url?: string | URL, target?: string, features?: string) => unknown;
  isWebReadOnly?: boolean;
}

export function isSafeExternalUrl(rawUrl: string): boolean {
  const trimmed = String(rawUrl ?? '').trim();
  if (!trimmed) return false;
  try {
    const parsed = new URL(trimmed);
    return (parsed.protocol === 'https:' || parsed.protocol === 'http:') && Boolean(parsed.host);
  } catch {
    return false;
  }
}

export async function openExternalUrl(rawUrl: string, deps: ExternalUrlOpenDeps = {}): Promise<boolean> {
  const trimmed = String(rawUrl ?? '').trim();
  if (!isSafeExternalUrl(trimmed)) {
    return false;
  }

  const webMode = deps.isWebReadOnly ?? IS_WEB_READONLY;
  const winOpen =
    deps.windowOpen ??
    (typeof globalThis.window !== 'undefined' && typeof globalThis.window.open === 'function'
      ? globalThis.window.open.bind(globalThis.window)
      : undefined);

  if (webMode) {
    if (winOpen) {
      winOpen(trimmed, '_blank', 'noopener,noreferrer');
      return true;
    }
    const openUrl = deps.openUrl ?? Browser?.OpenURL;
    if (typeof openUrl === 'function') {
      try {
        await openUrl(trimmed);
        return true;
      } catch {
        return false;
      }
    }
    return false;
  }

  const openUrl = deps.openUrl ?? Browser?.OpenURL;
  if (typeof openUrl === 'function') {
    try {
      await openUrl(trimmed);
      return true;
    } catch {
      // Fall back to window.open when running outside a native desktop host.
    }
  }

  if (winOpen) {
    winOpen(trimmed, '_blank', 'noopener,noreferrer');
    return true;
  }
  return false;
}
