<script lang="ts">
  import { Check, ChevronDown, Database, Layers, Settings, WifiOff, X } from '@lucide/svelte';
  import type {
    OverlayBasemapOption,
    OverlayLayerOpacity,
    OverlayLayerVisibility,
    OverlayWmsOption,
    PlotColorMode,
  } from './overlayTypes';

  let {
    open = $bindable(false),
    align = 'right',
    basemaps = [],
    activeBasemapId = 'esri-hybrid',
    visibility,
    opacity,
    wmsOptions = [],
    wmsLayerId = '',
    clusterPlots = false,
    colorMode = 'status',
    showAdminBoundaries = true,
    showWmsOverlay = true,
    showDiscrepancyVectors = true,
    show3DTilt = true,
    isOffline = false,
    onSelectBasemap,
    onVisibilityChange,
    onOpacityChange,
    onSelectWmsLayer,
    onClusterPlotsChange,
    onColorModeChange,
    onOpenOfflineSync,
    onOpenCustomTiles,
  }: {
    open?: boolean;
    align?: 'right' | 'left';
    basemaps: readonly OverlayBasemapOption[];
    activeBasemapId: string;
    visibility: OverlayLayerVisibility;
    opacity: OverlayLayerOpacity;
    wmsOptions?: readonly OverlayWmsOption[];
    wmsLayerId?: string;
    clusterPlots?: boolean;
    colorMode?: PlotColorMode;
    showAdminBoundaries?: boolean;
    showWmsOverlay?: boolean;
    showDiscrepancyVectors?: boolean;
    show3DTilt?: boolean;
    isOffline?: boolean;
    onSelectBasemap: (basemapId: string) => void;
    onVisibilityChange: (next: OverlayLayerVisibility) => void;
    onOpacityChange: (next: OverlayLayerOpacity) => void;
    onSelectWmsLayer?: (wmsId: string) => void;
    onClusterPlotsChange?: (clustered: boolean) => void;
    onColorModeChange?: (mode: PlotColorMode) => void;
    onOpenOfflineSync?: () => void;
    onOpenCustomTiles?: () => void;
  } = $props();

  let rootEl = $state<HTMLDivElement | undefined>(undefined);
  let triggerBtn = $state<HTMLButtonElement | undefined>(undefined);

  const activeBasemap = $derived(basemaps.find((b) => b.id === activeBasemapId) ?? basemaps[0] ?? null);
  const triggerLabel = $derived(activeBasemap?.shortLabel ?? activeBasemap?.label ?? 'Layers');
  const anyAdminActive = $derived(visibility.forestRegions || visibility.ecosections || visibility.nrDistricts);
  const bgcPct = $derived(Math.round(Math.max(0, Math.min(1, opacity.bgc)) * 100));
  const roadsPct = $derived(Math.round(Math.max(0, Math.min(1, opacity.roads)) * 100));
  const adminPct = $derived(Math.round(Math.max(0, Math.min(1, opacity.admin)) * 100));
  const wmsPct = $derived(Math.round(Math.max(0, Math.min(1, opacity.wms)) * 100));

  const colorOptions: readonly { id: PlotColorMode; label: string }[] = [
    { id: 'status', label: 'Status' },
    { id: 'zone', label: 'BEC Zone' },
    { id: 'siteUnit', label: 'Site Unit' },
  ];

  const adminRows: readonly { key: 'forestRegions' | 'ecosections' | 'nrDistricts'; label: string }[] = [
    { key: 'forestRegions', label: 'BC Forest Regions' },
    { key: 'ecosections', label: 'Ecosections' },
    { key: 'nrDistricts', label: 'Natural Resource Districts' },
  ];

  function handleWindowPointerDown(event: MouseEvent) {
    if (!open) return;
    const target = event.target as Node | null;
    if (rootEl && target && !rootEl.contains(target)) open = false;
  }

  function handleWindowKeydown(event: KeyboardEvent) {
    if (open && event.key === 'Escape') {
      event.preventDefault();
      open = false;
      triggerBtn?.focus();
    }
  }

  function toggleLayer<K extends keyof OverlayLayerVisibility>(key: K, checked: boolean) {
    onVisibilityChange({ ...visibility, [key]: checked });
  }

  function updateOpacity<K extends keyof OverlayLayerOpacity>(key: K, rawPct: string) {
    const pct = Math.max(0, Math.min(100, Number(rawPct)));
    if (!Number.isFinite(pct)) return;
    onOpacityChange({ ...opacity, [key]: Math.round(pct) / 100 });
  }
</script>

{#snippet opacitySlider(key: keyof OverlayLayerOpacity, pct: number, min: number, ariaLabel: string)}
  <div class="vmo-inline-slider">
    <input
      type="range"
      {min}
      max="100"
      step="5"
      value={pct}
      aria-label={ariaLabel}
      oninput={(e) => updateOpacity(key, e.currentTarget.value)}
    />
    <span class="vmo-pct tabular-nums">{pct}%</span>
  </div>
{/snippet}

<svelte:window onmousedown={handleWindowPointerDown} onkeydown={handleWindowKeydown} />

<div class="vmo-popover-anchor" bind:this={rootEl} data-map-layers-root>
  <button
    bind:this={triggerBtn}
    type="button"
    class="vmo-layers-trigger"
    class:is-open={open}
    aria-expanded={open}
    aria-haspopup="dialog"
    aria-label="Map base layers and overlays"
    title="Switch base map, overlays, and plot display"
    onclick={() => {
      open = !open;
    }}
    data-map-layers-toggle
  >
    <Layers size={15} aria-hidden="true" />
    <span class="vmo-layers-trigger-label">{triggerLabel}</span>
    {#if isOffline}
      <WifiOff size={13} class="vmo-offline-icon" aria-hidden="true" />
    {/if}
    <ChevronDown size={14} class={open ? 'vmo-chev-open' : ''} aria-hidden="true" />
  </button>

  {#if open}
    <div
      class="vmo-layers-popover"
      class:align-left={align === 'left'}
      role="dialog"
      aria-label="Map layers and display settings"
      data-map-layers-popover
    >
      <header class="vmo-popover-head">
        <span class="vmo-popover-title">Map Layers &amp; Display</span>
        <button
          type="button"
          class="vmo-icon-btn"
          aria-label="Close layers menu"
          onclick={() => {
            open = false;
            triggerBtn?.focus();
          }}
        >
          <X size={15} aria-hidden="true" />
        </button>
      </header>

      <div class="vmo-popover-scroll">
        <div class="vmo-popover-section">
          <div class="vmo-section-label">Base Map</div>
          <div class="vmo-basemap-grid" role="radiogroup" aria-label="Base map selection">
            {#each basemaps as opt (opt.id)}
              {@const selected = opt.id === activeBasemapId}
              <button
                type="button"
                role="radio"
                aria-checked={selected}
                class="vmo-basemap-card"
                class:is-selected={selected}
                title={opt.description ?? opt.label}
                onclick={() => onSelectBasemap(opt.id)}
                data-basemap-option={opt.id}
              >
                <span class="vmo-basemap-swatch" class:is-dark={opt.darkTheme} style={`background:${opt.swatchBg};`}>
                  <span class="vmo-swatch-stripe" style={`background:${opt.swatchAccent};`} aria-hidden="true"></span>
                  {#if !opt.online}
                    <span class="vmo-mini-badge vmo-mini-badge-forest vmo-swatch-badge">Offline</span>
                  {:else if opt.requiresConfig}
                    <span class="vmo-mini-badge vmo-swatch-badge">Custom</span>
                  {/if}
                  {#if selected}
                    <span class="vmo-swatch-check" aria-hidden="true"><Check size={11} /></span>
                  {/if}
                </span>
                <span class="vmo-basemap-meta">
                  <span class="vmo-basemap-name">{opt.shortLabel ?? opt.label}</span>
                </span>
              </button>
            {/each}
          </div>
        </div>

        <div class="vmo-popover-section">
          <div class="vmo-section-label">Ecological &amp; Reference Overlays</div>

          <div class="vmo-layer-row">
            <label class="vmo-check-label">
              <input
                type="checkbox"
                checked={visibility.bgcFill}
                onchange={(e) => toggleLayer('bgcFill', e.currentTarget.checked)}
                data-layer-toggle="bgcFill"
              />
              <span>BGC v13 Zones</span>
            </label>
            {#if visibility.bgcFill}
              {@render opacitySlider('bgc', bgcPct, 5, 'BGC v13 zones opacity')}
            {/if}
          </div>

          {#if visibility.bgcFill}
            <div class="vmo-layer-subrow">
              <label class="vmo-check-label">
                <input
                  type="checkbox"
                  checked={visibility.bgcLabels}
                  onchange={(e) => toggleLayer('bgcLabels', e.currentTarget.checked)}
                  data-layer-toggle="bgcLabels"
                />
                <span>Show BGC unit labels</span>
              </label>
            </div>
          {/if}

          <div class="vmo-layer-row">
            <label class="vmo-check-label">
              <input
                type="checkbox"
                checked={visibility.bcGovRoads}
                onchange={(e) => toggleLayer('bcGovRoads', e.currentTarget.checked)}
                data-layer-toggle="bcGovRoads"
              />
              <span>BC Roads &amp; FSRs</span>
            </label>
            {#if visibility.bcGovRoads}
              {@render opacitySlider('roads', roadsPct, 15, 'BC Roads and FSRs opacity')}
            {/if}
          </div>

          {#if showAdminBoundaries}
            {#each adminRows as row (row.key)}
              <div class="vmo-layer-row">
                <label class="vmo-check-label">
                  <input
                    type="checkbox"
                    checked={visibility[row.key]}
                    onchange={(e) => toggleLayer(row.key, e.currentTarget.checked)}
                    data-layer-toggle={row.key}
                  />
                  <span>{row.label}</span>
                </label>
              </div>
            {/each}
            {#if anyAdminActive}
              <div class="vmo-layer-subrow vmo-boundary-slider-row">
                <span class="vmo-subrow-label">Boundaries opacity</span>
                {@render opacitySlider('admin', adminPct, 15, 'Administrative boundaries opacity')}
              </div>
            {/if}
          {/if}

          {#if showWmsOverlay && wmsOptions.length > 0}
            <div class="vmo-layer-row">
              <label class="vmo-check-label">
                <input
                  type="checkbox"
                  checked={visibility.bcOpenMapsWMS}
                  onchange={(e) => toggleLayer('bcOpenMapsWMS', e.currentTarget.checked)}
                  data-layer-toggle="bcOpenMapsWMS"
                />
                <span>BC OpenMaps Overlay</span>
              </label>
              {#if visibility.bcOpenMapsWMS}
                {@render opacitySlider('wms', wmsPct, 10, 'BC OpenMaps overlay opacity')}
              {/if}
            </div>
            {#if visibility.bcOpenMapsWMS && onSelectWmsLayer}
              <div class="vmo-layer-subrow">
                <select
                  class="vmo-compact-select"
                  aria-label="BC OpenMaps reference layer"
                  value={wmsLayerId}
                  onchange={(e) => onSelectWmsLayer(e.currentTarget.value)}
                  data-wms-layer-select
                >
                  {#each wmsOptions as wms (wms.id)}
                    <option value={wms.id}>{wms.label}</option>
                  {/each}
                </select>
              </div>
            {/if}
          {/if}

          {#if showDiscrepancyVectors}
            <div class="vmo-layer-row">
              <label class="vmo-check-label">
                <input
                  type="checkbox"
                  checked={visibility.discrepancyVectors}
                  onchange={(e) => toggleLayer('discrepancyVectors', e.currentTarget.checked)}
                  data-layer-toggle="discrepancyVectors"
                />
                <span>UTM Discrepancy Vectors</span>
              </label>
            </div>
          {/if}

          {#if show3DTilt}
            <div class="vmo-layer-row">
              <label class="vmo-check-label">
                <input
                  type="checkbox"
                  checked={visibility.hillshade3D}
                  onchange={(e) => toggleLayer('hillshade3D', e.currentTarget.checked)}
                  data-layer-toggle="hillshade3D"
                />
                <span>3D Terrain Tilt</span>
              </label>
            </div>
          {/if}
        </div>

        {#if onClusterPlotsChange || onColorModeChange}
          <div class="vmo-popover-section">
            <div class="vmo-section-label">Plot Display</div>
            {#if onClusterPlotsChange}
              <div class="vmo-layer-row">
                <label class="vmo-check-label">
                  <input
                    type="checkbox"
                    checked={clusterPlots}
                    onchange={(e) => onClusterPlotsChange(e.currentTarget.checked)}
                    data-plot-cluster-toggle
                  />
                  <span>Cluster nearby plots</span>
                </label>
              </div>
            {/if}
            {#if onColorModeChange}
              <div class="vmo-color-mode-block">
                <span class="vmo-subrow-label">Colour plots by</span>
                <div class="vmo-segmented" role="group" aria-label="Colour plots by">
                  {#each colorOptions as opt (opt.id)}
                    <button
                      type="button"
                      class="vmo-seg-btn"
                      class:is-active={colorMode === opt.id}
                      aria-pressed={colorMode === opt.id}
                      onclick={() => onColorModeChange(opt.id)}
                      data-plot-color-mode={opt.id}
                    >
                      {opt.label}
                    </button>
                  {/each}
                </div>
              </div>
            {/if}
          </div>
        {/if}
      </div>

      {#if onOpenOfflineSync || onOpenCustomTiles}
        <footer class="vmo-popover-footer">
          {#if onOpenOfflineSync}
            <button
              type="button"
              class="vmo-footer-link"
              onclick={() => {
                open = false;
                onOpenOfflineSync();
              }}
              data-open-offline-sync
            >
              <Database size={13} aria-hidden="true" />
              <span>Manage Offline BGC Cache &amp; Map Sync...</span>
            </button>
          {/if}
          {#if onOpenCustomTiles}
            <button
              type="button"
              class="vmo-footer-link"
              onclick={() => {
                open = false;
                onOpenCustomTiles();
              }}
              data-open-custom-tiles
            >
              <Settings size={13} aria-hidden="true" />
              <span>Google / Custom Tile Settings...</span>
            </button>
          {/if}
        </footer>
      {/if}
    </div>
  {/if}
</div>

<style>
  .vmo-layers-popover {
    width: min(360px, calc(100vw - 24px));
  }
  .vmo-swatch-badge {
    position: absolute;
    top: 3px;
    left: 3px;
    line-height: 1.15;
    box-shadow: 0 1px 2px rgba(0, 34, 68, 0.18);
  }
  .vmo-basemap-meta {
    align-items: flex-start;
  }
  .vmo-basemap-name {
    white-space: normal;
    overflow: visible;
    text-overflow: clip;
    line-height: 1.2;
    word-break: break-word;
  }
</style>
