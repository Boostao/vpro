import type { MapBoundsLike } from './geospatialBgcCatalog';

let activeBoundsGetter: (() => MapBoundsLike | null) | null = null;

/**
 * Registers the active Desktop map stage bounds reader so offline fieldwork
 * pre-caching can read the current map viewport without holding a raw MapLibre handle.
 */
export function registerActiveGeospatialBoundsGetter(getter: (() => MapBoundsLike | null) | null): () => void {
  activeBoundsGetter = getter;
  return () => {
    if (activeBoundsGetter === getter) {
      activeBoundsGetter = null;
    }
  };
}

export function getActiveGeospatialMapBounds(): MapBoundsLike | null {
  if (!activeBoundsGetter) return null;
  try {
    return activeBoundsGetter();
  } catch {
    return null;
  }
}
