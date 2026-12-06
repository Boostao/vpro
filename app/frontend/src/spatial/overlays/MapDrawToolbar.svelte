<script lang="ts">
  import { Check, Circle, Lasso, MapPin, MousePointer2, Pentagon, Ruler, Square, Trash2, Undo2 } from '@lucide/svelte';
  import {
    DEFAULT_DRAW_INSTRUCTIONS,
    formatMetricArea,
    formatMetricDistance,
    type DrawHudState,
    type DrawToolMode,
  } from './overlayTypes';

  type ActiveDrawTool = Exclude<DrawToolMode, 'idle'>;

  interface ToolDef {
    mode: ActiveDrawTool;
    label: string;
    title: string;
  }

  const ALL_TOOLS: readonly ToolDef[] = [
    {
      mode: 'select',
      label: 'Select & Edit',
      title: 'Select and edit shapes (drag vertices, Del to remove, Esc to exit)',
    },
    {
      mode: 'rectangle',
      label: 'Rectangle',
      title: 'Draw rectangle selection (click two corners, Esc to cancel)',
    },
    {
      mode: 'polygon',
      label: 'Polygon',
      title: 'Draw polygon selection (double-click to close, Esc to cancel)',
    },
    {
      mode: 'freehand',
      label: 'Freehand Lasso',
      title: 'Freehand lasso selection (click and drag, Esc to cancel)',
    },
    {
      mode: 'circle',
      label: 'Radius Circle',
      title: 'Draw radius circle (click centre then radius, Esc to cancel)',
    },
    {
      mode: 'linestring',
      label: 'Measure Distance',
      title: 'Measure ground distance (double-click to finish, Esc to cancel)',
    },
    {
      mode: 'point',
      label: 'Drop Pin',
      title: 'Drop a coordinate pin on the map (Esc to exit)',
    },
  ];

  let {
    hud,
    orientation = 'horizontal',
    enabledTools,
    applyLabel,
    disabled = false,
    onSelectMode,
    onUndo,
    onDeleteSelected,
    onClearAll,
    onFinishMode,
    onApplySelection,
  }: {
    hud: DrawHudState;
    orientation?: 'horizontal' | 'vertical';
    enabledTools?: readonly ActiveDrawTool[];
    applyLabel?: string;
    disabled?: boolean;
    onSelectMode: (mode: DrawToolMode) => void;
    onUndo?: () => void;
    onDeleteSelected?: () => void;
    onClearAll?: () => void;
    onFinishMode?: () => void;
    onApplySelection?: () => void;
  } = $props();

  const visibleTools = $derived(
    enabledTools && enabledTools.length > 0 ? ALL_TOOLS.filter((tool) => enabledTools.includes(tool.mode)) : ALL_TOOLS
  );

  const showHudCard = $derived(hud.mode !== 'idle' || hud.shapeCount > 0);
  const instructionText = $derived(
    hud.instruction.trim() || DEFAULT_DRAW_INSTRUCTIONS[hud.mode] || DEFAULT_DRAW_INSTRUCTIONS.idle
  );
  const areaLabel = $derived(formatMetricArea(hud.areaKm2));
  const distanceLabel = $derived(formatMetricDistance(hud.distanceMeters));
  const radiusLabel = $derived(formatMetricDistance(hud.radiusMeters));
  const showMatchedBadge = $derived(hud.selectionShapeCount > 0 || hud.matchedPlotCount > 0);
  const resolvedApplyLabel = $derived(applyLabel ?? `Apply Spatial Filter (${hud.matchedPlotCount.toLocaleString()})`);
  const activeModeLabel = $derived.by(() => {
    const match = ALL_TOOLS.find((t) => t.mode === hud.mode);
    if (match) return match.label;
    return hud.shapeCount === 1 ? '1 Drawn Shape' : `${hud.shapeCount} Drawn Shapes`;
  });

  function toggleTool(mode: ActiveDrawTool) {
    if (disabled) return;
    onSelectMode(hud.mode === mode ? 'idle' : mode);
  }

  function handleTrashClick() {
    if (disabled) return;
    if (hud.selectedId && onDeleteSelected) {
      onDeleteSelected();
    } else if (hud.shapeCount > 0 && onClearAll) {
      onClearAll();
    }
  }

  function handleFinish() {
    if (onFinishMode) {
      onFinishMode();
    } else {
      onSelectMode('idle');
    }
  }
</script>

<div class="vmo-draw-root" class:is-vertical={orientation === 'vertical'} data-map-draw-toolbar>
  <div
    class="vmo-draw-strip"
    class:is-vertical={orientation === 'vertical'}
    role="toolbar"
    aria-label="Map drawing and measurement tools"
    aria-orientation={orientation}
  >
    {#each visibleTools as tool (tool.mode)}
      {@const isActive = hud.mode === tool.mode}
      <button
        type="button"
        class="vmo-draw-btn"
        class:is-active={isActive}
        aria-pressed={isActive}
        aria-label={tool.label}
        title={tool.title}
        {disabled}
        onclick={() => toggleTool(tool.mode)}
        data-draw-tool={tool.mode}
      >
        {#if tool.mode === 'select'}
          <MousePointer2 size={16} aria-hidden="true" />
        {:else if tool.mode === 'rectangle'}
          <Square size={16} aria-hidden="true" />
        {:else if tool.mode === 'polygon'}
          <Pentagon size={16} aria-hidden="true" />
        {:else if tool.mode === 'freehand'}
          <Lasso size={16} aria-hidden="true" />
        {:else if tool.mode === 'circle'}
          <Circle size={16} aria-hidden="true" />
        {:else if tool.mode === 'linestring'}
          <Ruler size={16} aria-hidden="true" />
        {:else if tool.mode === 'point'}
          <MapPin size={16} aria-hidden="true" />
        {/if}
      </button>
    {/each}

    <span class="vmo-draw-divider" aria-hidden="true"></span>

    <button
      type="button"
      class="vmo-draw-btn"
      aria-label="Undo last drawing edit"
      title="Undo last edit (Ctrl+Z)"
      disabled={disabled || !hud.canUndo || !onUndo}
      onclick={() => onUndo?.()}
      data-draw-undo
    >
      <Undo2 size={16} aria-hidden="true" />
    </button>

    <button
      type="button"
      class="vmo-draw-btn vmo-draw-btn-danger"
      aria-label={hud.selectedId ? 'Delete selected shape' : 'Clear all drawn shapes'}
      title={hud.selectedId ? 'Delete selected shape (Del)' : 'Clear all drawn shapes'}
      disabled={disabled || (!hud.selectedId && hud.shapeCount === 0)}
      onclick={handleTrashClick}
      data-draw-trash
    >
      <Trash2 size={16} aria-hidden="true" />
    </button>
  </div>

  {#if showHudCard}
    <section
      class="vmo-draw-hud"
      role="status"
      aria-live="polite"
      aria-label="Active drawing tool details"
      data-map-draw-hud
    >
      <div class="vmo-draw-hud-top">
        <span class="vmo-draw-hud-mode">{activeModeLabel}</span>
        {#if showMatchedBadge}
          <span
            class="vmo-draw-match-badge tabular-nums"
            class:has-matches={hud.matchedPlotCount > 0}
            data-draw-matched-count={hud.matchedPlotCount}
          >
            {hud.matchedPlotCount.toLocaleString()}
            {hud.matchedPlotCount === 1 ? 'plot' : 'plots'} inside
          </span>
        {/if}
      </div>

      <p class="vmo-draw-hud-instruction">{instructionText}</p>

      {#if areaLabel || distanceLabel || radiusLabel}
        <div class="vmo-draw-metrics">
          {#if areaLabel}
            <span class="vmo-metric-chip">
              <span class="vmo-metric-key">Area</span>
              <span class="vmo-metric-val tabular-nums">{areaLabel}</span>
            </span>
          {/if}
          {#if distanceLabel}
            <span class="vmo-metric-chip">
              <span class="vmo-metric-key">{hud.mode === 'linestring' ? 'Distance' : 'Perimeter'}</span>
              <span class="vmo-metric-val tabular-nums">{distanceLabel}</span>
            </span>
          {/if}
          {#if radiusLabel}
            <span class="vmo-metric-chip">
              <span class="vmo-metric-key">Radius</span>
              <span class="vmo-metric-val tabular-nums">{radiusLabel}</span>
            </span>
          {/if}
        </div>
      {/if}

      <div class="vmo-draw-hud-actions">
        {#if hud.selectionShapeCount > 0 && onApplySelection}
          <button
            type="button"
            class="vmo-btn vmo-btn-primary"
            {disabled}
            onclick={onApplySelection}
            data-draw-apply-btn
          >
            <Check size={14} aria-hidden="true" />
            <span>{resolvedApplyLabel}</span>
          </button>
        {/if}
        {#if hud.mode !== 'idle' && hud.mode !== 'select'}
          <button type="button" class="vmo-btn" onclick={handleFinish} data-draw-finish-btn> Finish </button>
        {/if}
        {#if hud.shapeCount > 0 && onClearAll}
          <button type="button" class="vmo-btn vmo-btn-subtle" {disabled} onclick={onClearAll} data-draw-clear-btn>
            Clear
          </button>
        {/if}
      </div>
    </section>
  {/if}
</div>
