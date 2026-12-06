<script lang="ts">
  import { Compass, Expand, Maximize2, Minimize, Minus, Plus } from '@lucide/svelte';

  let {
    bearing = 0,
    pitch = 0,
    zoom,
    minZoom = 3,
    maxZoom = 19,
    isFullscreen = false,
    fitDisabled = false,
    onZoomIn,
    onZoomOut,
    onResetNorth,
    onFitExtent,
    onToggleFullscreen,
  }: {
    bearing?: number;
    pitch?: number;
    zoom?: number;
    minZoom?: number;
    maxZoom?: number;
    isFullscreen?: boolean;
    fitDisabled?: boolean;
    onZoomIn: () => void;
    onZoomOut: () => void;
    onResetNorth: () => void;
    onFitExtent: () => void;
    onToggleFullscreen?: () => void;
  } = $props();

  const isRotatedOrTilted = $derived(Math.abs(bearing) > 0.5 || Math.abs(pitch) > 0.5);
  const canZoomIn = $derived(typeof zoom !== 'number' || zoom < maxZoom - 0.05);
  const canZoomOut = $derived(typeof zoom !== 'number' || zoom > minZoom + 0.05);
  const compassStyle = $derived(`transform: rotate(${-bearing}deg);`);
</script>

<div class="vmo-nav-cluster" role="group" aria-label="Map navigation controls" data-map-nav-cluster>
  <div class="vmo-nav-group">
    <button
      type="button"
      class="vmo-nav-btn"
      aria-label="Zoom in"
      title="Zoom in (+)"
      disabled={!canZoomIn}
      onclick={onZoomIn}
      data-map-zoom-in
    >
      <Plus size={16} aria-hidden="true" />
    </button>
    <button
      type="button"
      class="vmo-nav-btn"
      aria-label="Zoom out"
      title="Zoom out (-)"
      disabled={!canZoomOut}
      onclick={onZoomOut}
      data-map-zoom-out
    >
      <Minus size={16} aria-hidden="true" />
    </button>
    <button
      type="button"
      class="vmo-nav-btn"
      class:is-oriented={isRotatedOrTilted}
      aria-label="Reset north and tilt"
      title={isRotatedOrTilted ? `Reset north and tilt (bearing ${Math.round(bearing)} deg)` : 'Reset north and tilt'}
      onclick={onResetNorth}
      data-map-reset-north
    >
      <span class="vmo-compass-dial" style={compassStyle} aria-hidden="true">
        <Compass size={16} />
      </span>
    </button>
  </div>

  <div class="vmo-nav-group">
    <button
      type="button"
      class="vmo-nav-btn"
      aria-label="Fit map to plots"
      title="Fit map to plots"
      disabled={fitDisabled}
      onclick={onFitExtent}
      data-map-fit-btn
    >
      <Maximize2 size={15} aria-hidden="true" />
    </button>

    {#if onToggleFullscreen}
      <button
        type="button"
        class="vmo-nav-btn"
        class:is-active={isFullscreen}
        aria-pressed={isFullscreen}
        aria-label={isFullscreen ? 'Exit full screen map' : 'Expand map to full screen'}
        title={isFullscreen ? 'Exit full screen (Esc)' : 'Full screen map'}
        onclick={onToggleFullscreen}
        data-map-fullscreen-btn
      >
        {#if isFullscreen}
          <Minimize size={15} aria-hidden="true" />
        {:else}
          <Expand size={15} aria-hidden="true" />
        {/if}
      </button>
    {/if}
  </div>
</div>
