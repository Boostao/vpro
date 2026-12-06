<script lang="ts">
  import { onDestroy } from 'svelte';
  import { Check, Copy, MapPin, Trash2, X } from '@lucide/svelte';
  import {
    clampPopupAnchor,
    formatLatLon,
    formatUtmCompact,
    resolveBecZoneColor,
    type DroppedPinInfo,
    type OverlayScreenAnchor,
  } from './overlayTypes';

  let {
    pin,
    anchor = null,
    containerWidth,
    containerHeight,
    onClose,
    onRemovePin,
    onCopyCoordinates,
  }: {
    pin: DroppedPinInfo;
    anchor?: OverlayScreenAnchor | null;
    containerWidth?: number;
    containerHeight?: number;
    onClose: () => void;
    onRemovePin?: (pinId: string) => void;
    onCopyCoordinates?: (formattedText: string) => void;
  } = $props();

  let cardEl = $state<HTMLDivElement | undefined>(undefined);
  let copied = $state(false);
  let copyTimer: ReturnType<typeof setTimeout> | null = null;

  const clampedPos = $derived(clampPopupAnchor(anchor, 296, 260, containerWidth, containerHeight));
  const positionStyle = $derived(clampedPos ? `left:${clampedPos.left}px;top:${clampedPos.top}px;` : '');
  const latLonDisplay = $derived(formatLatLon(pin.lat, pin.lon, 5));
  const utmDisplay = $derived(formatUtmCompact(pin.utmZone, pin.utmEasting, pin.utmNorthing));
  const bgcColor = $derived(resolveBecZoneColor(pin.bgcUnit));
  const hasContext = $derived(Boolean(pin.ecosection || pin.district || pin.ntsSheet));

  function buildCopyPayload(): string {
    const parts = [`${pin.lat.toFixed(6)}, ${pin.lon.toFixed(6)}`];
    if (utmDisplay) parts.push(utmDisplay);
    if (pin.bgcUnit) parts.push(`BGC ${pin.bgcUnit}`);
    return parts.join(' | ');
  }

  async function copyCoords() {
    const payload = buildCopyPayload();
    if (typeof navigator !== 'undefined' && navigator.clipboard?.writeText) {
      try {
        await navigator.clipboard.writeText(payload);
      } catch {
        // Fallback callback still notifies host if clipboard API is restricted
      }
    }
    onCopyCoordinates?.(payload);
    copied = true;
    if (copyTimer) clearTimeout(copyTimer);
    copyTimer = setTimeout(() => {
      copied = false;
      copyTimer = null;
    }, 1800);
  }

  function handleWindowKeydown(event: KeyboardEvent) {
    if (event.key === 'Escape') {
      event.preventDefault();
      onClose();
    }
  }

  onDestroy(() => {
    if (copyTimer) clearTimeout(copyTimer);
  });
</script>

<svelte:window onkeydown={handleWindowKeydown} />

<div
  bind:this={cardEl}
  class="vmo-popup-card vmo-pin-card"
  class:is-anchored={Boolean(clampedPos)}
  style={positionStyle}
  role="dialog"
  aria-label={`${pin.label || 'Dropped Pin'} coordinates`}
  data-map-pin-card={pin.id}
>
  <header class="vmo-popup-head">
    <div class="vmo-pin-head-title">
      <MapPin size={15} class="vmo-pin-head-icon" aria-hidden="true" />
      <h3 class="vmo-popup-title">{pin.label || 'Dropped Pin'}</h3>
    </div>
    <button type="button" class="vmo-icon-btn" aria-label="Close pin details" onclick={onClose}>
      <X size={15} aria-hidden="true" />
    </button>
  </header>

  <dl class="vmo-pin-dl">
    <div class="vmo-pin-row">
      <dt>Lat / Lon</dt>
      <dd class="vmo-mono tabular-nums">{latLonDisplay}</dd>
    </div>

    {#if utmDisplay}
      <div class="vmo-pin-row">
        <dt>NAD83 UTM</dt>
        <dd class="vmo-mono tabular-nums">{utmDisplay}</dd>
      </div>
    {/if}

    {#if pin.bgcUnit}
      <div class="vmo-pin-row">
        <dt>BGC v13 Unit</dt>
        <dd class="vmo-pin-bgc-val">
          <span class="vmo-mini-dot" style={`background:${bgcColor};`} aria-hidden="true"></span>
          <strong>{pin.bgcUnit}</strong>
          {#if pin.zoneName}
            <span class="vmo-pin-zone-name">{pin.zoneName}</span>
          {/if}
        </dd>
      </div>
    {/if}

    {#if pin.loading}
      <div class="vmo-pin-loading" role="status">Checking BC administrative boundaries...</div>
    {:else if hasContext}
      {#if pin.ecosection}
        <div class="vmo-pin-row">
          <dt>Ecosection</dt>
          <dd>{pin.ecosection}</dd>
        </div>
      {/if}
      {#if pin.district}
        <div class="vmo-pin-row">
          <dt>NR District</dt>
          <dd>{pin.district}</dd>
        </div>
      {/if}
      {#if pin.ntsSheet}
        <div class="vmo-pin-row">
          <dt>NTS 1:20k Sheet</dt>
          <dd class="vmo-mono tabular-nums">{pin.ntsSheet}</dd>
        </div>
      {/if}
    {/if}
  </dl>

  <footer class="vmo-pin-actions">
    <button type="button" class="vmo-btn vmo-btn-primary" onclick={copyCoords} data-pin-copy-btn>
      {#if copied}
        <Check size={13} aria-hidden="true" />
        <span>Copied</span>
      {:else}
        <Copy size={13} aria-hidden="true" />
        <span>Copy Coordinates</span>
      {/if}
    </button>

    {#if onRemovePin}
      <button
        type="button"
        class="vmo-btn vmo-btn-subtle vmo-btn-danger-text"
        onclick={() => onRemovePin(pin.id)}
        data-pin-remove-btn
      >
        <Trash2 size={13} aria-hidden="true" />
        <span>Remove</span>
      </button>
    {/if}
  </footer>
</div>
