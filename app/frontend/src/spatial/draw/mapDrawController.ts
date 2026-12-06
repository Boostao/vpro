/**
 * VPro MapLibre GL v6 drawing, measurement, and pin controller powered by
 * `terra-draw` and `terra-draw-maplibre-gl-adapter`.
 */

import type { Map as MapLibreMap } from 'maplibre-gl';
import {
  TerraDraw,
  TerraDrawCircleMode,
  TerraDrawFreehandMode,
  TerraDrawLineStringMode,
  TerraDrawModeUndoRedo,
  TerraDrawPointMode,
  TerraDrawPolygonMode,
  TerraDrawRectangleMode,
  TerraDrawSelectMode,
  TerraDrawSessionUndoRedo,
  TerraDrawUndoRedoKeyboardShortcuts,
  type TerraDrawExtend,
} from 'terra-draw';
import { TerraDrawMapLibreGLAdapter } from 'terra-draw-maplibre-gl-adapter';
import {
  bboxToPolygonRing,
  computeMultiPolygonAreaKm2,
  computePathDistanceMeters,
  computeRingAreaKm2,
  countPointsInPolygons,
  estimateCircleRadiusMeters,
  extractRectangleBBox,
  normalizePolygonRing,
  type LonLat,
  type PointWithCoords,
  type RectangleBBox,
} from './geometryMetrics';

export type DrawToolMode = 'idle' | 'select' | 'rectangle' | 'polygon' | 'freehand' | 'circle' | 'linestring' | 'point';

export interface DroppedDrawPin {
  id: string;
  lon: number;
  lat: number;
}
export interface DrawMeasurementSummary {
  distanceMeters: number | null;
  areaKm2: number | null;
}

export interface DrawControllerState {
  mode: DrawToolMode;
  shapeCount: number;
  selectionShapeCount: number;
  selectedId: string | null;
  areaKm2: number | null;
  distanceMeters: number | null;
  radiusMeters: number | null;
  matchedPlotCount: number;
  instruction: string;
  canUndo: boolean;
  canRedo: boolean;
  isRectangleOnly: boolean;
  selectionPolygons: LonLat[][];
  rectangleBBox: RectangleBBox | null;
  pins: DroppedDrawPin[];
  measurement: DrawMeasurementSummary;
}

export interface MapLibreDrawHostLike {
  version?: string;
  getContainer(): HTMLElement;
  getCanvas(): HTMLCanvasElement;
  dragPan: { isEnabled(): boolean; enable(): void; disable(): void };
  dragRotate: { isEnabled(): boolean; enable(): void; disable(): void };
  doubleClickZoom: { enable(): void; disable(): void };
  project(lngLat: any): { x: number; y: number };
  unproject(point: any): { lng: number; lat: number };
  addSource(id: string, source: any): any;
  getSource(id: string): any;
  removeSource(id: string): any;
  addLayer(layer: any): any;
  getLayer(id: string): any;
  removeLayer(id: string): any;
  moveLayer(id: string, beforeId?: string): any;
  hasImage(id: string): boolean;
  loadImage?(url: string): Promise<{ data: any }>;
  addImage?(id: string, image: any): any;
  on?(event: any, listener: (...args: any[]) => void): any;
  off?(event: any, listener: (...args: any[]) => void): any;
}

export type MapLibreDrawHost = MapLibreMap | MapLibreDrawHostLike;

export interface MapDrawControllerOptions {
  map: MapLibreDrawHost;
  prefixId?: string;
  renderBelowLayerId?: string;
  points?: readonly PointWithCoords[];
  maxHistorySize?: number;
  keyboardTarget?: EventTarget | null;
  onChange?: (state: DrawControllerState) => void;
  onFinish?: (state: DrawControllerState, finishedId: string) => void;
  onPinCreated?: (pin: DroppedDrawPin) => void;
}

type SnapshotFeature = ReturnType<TerraDraw['getSnapshot']>[number];

const COLORS = { navy: '#003366', gold: '#FCBA19', forest: '#1E5128', white: '#FFFFFF' } as const;
const SELECTION_MODES = new Set(['rectangle', 'polygon', 'freehand', 'circle']);
const VALID_MODES = new Set<DrawToolMode>([
  'idle',
  'select',
  'rectangle',
  'polygon',
  'freehand',
  'circle',
  'linestring',
  'point',
]);

const MODE_INSTRUCTIONS: Record<Exclude<DrawToolMode, 'idle' | 'select'>, string> = {
  rectangle: 'Click opposite corners or drag to draw a box · Hold Space to pan · Esc cancels',
  polygon: 'Click corners, then click first point or double-click to close · Space to pan · Esc cancels',
  freehand: 'Click and drag to trace an area · Release to close · Esc cancels',
  circle: 'Click center and drag outward to set radius · Hold Space to pan · Esc cancels',
  linestring: 'Click points to measure distance, double-click to finish · Esc cancels',
  point: 'Click on the map to drop an inspection pin · Esc to finish',
};

class VProMapLibreAdapter extends TerraDrawMapLibreGLAdapter<MapLibreDrawHost> {
  private lastDraggability = true;
  constructor(
    config: { map: MapLibreDrawHost; renderBelowLayerId?: string; prefixId?: string },
    private readonly isPaused: () => boolean
  ) {
    super(config);
  }
  override setDraggability(enabled: boolean): void {
    this.lastDraggability = enabled;
    super.setDraggability(enabled);
  }
  getLastDraggability(): boolean {
    return this.lastDraggability;
  }
  override register(callbacks: TerraDrawExtend.TerraDrawCallbacks): void {
    super.register({
      ...callbacks,
      onClick: (e) => !this.isPaused() && callbacks.onClick(e),
      onMouseMove: (e) => !this.isPaused() && callbacks.onMouseMove(e),
      onDragStart: (e, s) => !this.isPaused() && callbacks.onDragStart(e, s),
      onDrag: (e, s) => !this.isPaused() && callbacks.onDrag(e, s),
      onDragEnd: (e, s) => !this.isPaused() && callbacks.onDragEnd(e, s),
    });
  }
}

function featureMode(f: SnapshotFeature): string {
  return String((f.properties as Record<string, unknown>)?.mode ?? '');
}

function isGuidanceFeature(f: SnapshotFeature): boolean {
  const p = (f.properties ?? {}) as Record<string, unknown>;
  return Boolean(p.selectionPoint || p.midPoint || p.closingPoint || p.snappingPoint || p.coordinatePoint);
}

function isEditableTarget(target: EventTarget | null): boolean {
  if (!target || typeof target !== 'object') return false;
  const el = target as { tagName?: string; isContentEditable?: boolean };
  return Boolean(el.isContentEditable) || /^(INPUT|TEXTAREA|SELECT)$/i.test(String(el.tagName ?? ''));
}

export function getDrawInstruction(mode: DrawToolMode, shapeCount: number, selectedId: string | null): string {
  if (mode === 'select') {
    return selectedId
      ? 'Drag shape or vertices to adjust · Delete removes · Esc finishes'
      : 'Click a shape or pin to move or edit · Esc to finish';
  }
  if (mode === 'idle') {
    return shapeCount > 0
      ? 'Selection active on map · Pick a tool or Select/Edit to adjust'
      : 'Choose a draw, measure, or pin tool';
  }
  return MODE_INSTRUCTIONS[mode];
}

function createVProModes() {
  const polyStyle = {
    fillColor: COLORS.gold,
    fillOpacity: 0.16,
    outlineColor: COLORS.navy,
    outlineWidth: 2.5,
  } as const;
  const closingPt = {
    closingPointColor: COLORS.gold,
    closingPointOutlineColor: COLORS.navy,
    closingPointOutlineWidth: 2,
    closingPointWidth: 5,
  } as const;
  const editFlags = {
    feature: { draggable: true, coordinates: { midpoints: true, draggable: true, deletable: true } },
  } as const;
  const resizeFlags = (resizable: 'opposite' | 'center-fixed') =>
    ({
      feature: { draggable: true, coordinates: { midpoints: false, draggable: false, deletable: false, resizable } },
    }) as const;

  return [
    new TerraDrawSelectMode({
      allowManualSelection: true,
      allowManualDeselection: true,
      keyEvents: null,
      flags: {
        polygon: editFlags,
        freehand: editFlags,
        linestring: editFlags,
        rectangle: resizeFlags('opposite'),
        circle: resizeFlags('center-fixed'),
        point: { feature: { draggable: true } },
      },
      styles: {
        selectedPolygonColor: COLORS.gold,
        selectedPolygonFillOpacity: 0.24,
        selectedPolygonOutlineColor: COLORS.navy,
        selectedPolygonOutlineWidth: 3,
        selectedLineStringColor: COLORS.gold,
        selectedLineStringWidth: 3.5,
        selectedPointColor: COLORS.gold,
        selectedPointWidth: 7,
        selectedPointOutlineColor: COLORS.navy,
        selectedPointOutlineWidth: 2.5,
        selectionPointColor: COLORS.gold,
        selectionPointWidth: 5,
        selectionPointOutlineColor: COLORS.navy,
        selectionPointOutlineWidth: 2,
        midPointColor: COLORS.white,
        midPointWidth: 3.5,
        midPointOutlineColor: COLORS.navy,
        midPointOutlineWidth: 1.5,
      },
    }),
    new TerraDrawRectangleMode({
      drawInteraction: 'click-move-or-drag',
      keyEvents: null,
      styles: {
        ...polyStyle,
        coordinatePointColor: COLORS.gold,
        coordinatePointOutlineColor: COLORS.navy,
        coordinatePointOutlineWidth: 1.5,
        coordinatePointWidth: 4,
      },
    }),
    new TerraDrawPolygonMode({
      editable: true,
      keyEvents: { cancel: null, finish: 'Enter' },
      styles: { ...polyStyle, ...closingPt },
    }),
    new TerraDrawFreehandMode({
      autoClose: true,
      keyEvents: null,
      styles: { ...polyStyle, ...closingPt, closingPointWidth: 4 },
    }),
    new TerraDrawCircleMode({
      projection: 'globe',
      drawInteraction: 'click-move-or-drag',
      keyEvents: null,
      styles: polyStyle,
    }),
    new TerraDrawLineStringMode({
      editable: true,
      keyEvents: { cancel: null, finish: 'Enter' },
      styles: { lineStringColor: COLORS.navy, lineStringWidth: 3, ...closingPt },
    }),
    new TerraDrawPointMode({
      styles: { pointColor: COLORS.forest, pointWidth: 6.5, pointOutlineColor: COLORS.white, pointOutlineWidth: 2.5 },
    }),
  ];
}

export class MapDrawController {
  private readonly opts: Required<Pick<MapDrawControllerOptions, 'map' | 'prefixId' | 'maxHistorySize'>> &
    Pick<MapDrawControllerOptions, 'renderBelowLayerId' | 'onFinish' | 'onPinCreated'>;
  private readonly keyboardTarget: EventTarget | null;
  private readonly listeners = new Set<(state: DrawControllerState) => void>();
  private adapter!: VProMapLibreAdapter;
  private draw!: TerraDraw;
  private points: readonly PointWithCoords[];
  private activeMode: DrawToolMode = 'idle';
  private selectedId: string | null = null;
  private spacePanActive = false;
  private destroyed = false;
  private state: DrawControllerState;

  constructor(options: MapDrawControllerOptions) {
    this.opts = {
      map: options.map,
      prefixId: options.prefixId ?? 'vpro-td',
      maxHistorySize: options.maxHistorySize ?? 50,
      renderBelowLayerId: options.renderBelowLayerId,
      onFinish: options.onFinish,
      onPinCreated: options.onPinCreated,
    };
    this.points = options.points ?? [];
    this.keyboardTarget =
      options.keyboardTarget !== undefined ? options.keyboardTarget : typeof window !== 'undefined' ? window : null;
    if (options.onChange) this.listeners.add(options.onChange);

    this.mountTerraDraw();
    this.state = this.computeState();
    this.keyboardTarget?.addEventListener('keydown', this.handleKeyDown);
    this.keyboardTarget?.addEventListener('keyup', this.handleKeyUp);
    this.keyboardTarget?.addEventListener('blur', this.handleWindowBlur);
    this.opts.map.on?.('style.load', this.handleStyleLoad);
  }

  private mountTerraDraw(): void {
    this.adapter = new VProMapLibreAdapter(
      { map: this.opts.map, prefixId: this.opts.prefixId, renderBelowLayerId: this.opts.renderBelowLayerId },
      () => this.spacePanActive
    );
    this.draw = new TerraDraw({
      adapter: this.adapter,
      modes: createVProModes(),
      undoRedo: {
        modeLevel: new TerraDrawModeUndoRedo({ maxStackSize: this.opts.maxHistorySize }),
        sessionLevel: new TerraDrawSessionUndoRedo({ maxStackSize: this.opts.maxHistorySize }),
        keyboardShortcuts: new TerraDrawUndoRedoKeyboardShortcuts({ undo: [], redo: [] }),
      },
    });
    this.draw.on('change', () => this.refreshAndEmit());
    this.draw.on('history', () => this.refreshAndEmit());
    this.draw.on('select', (id) => {
      this.selectedId = String(id);
      this.refreshAndEmit();
    });
    this.draw.on('deselect', () => {
      this.selectedId = null;
      this.refreshAndEmit();
    });
    this.draw.on('finish', (id) => {
      const featureId = String(id);
      const next = this.refreshAndEmit();
      const finished = this.draw.getSnapshotFeature(id);
      if (finished?.geometry.type === 'Point' && featureMode(finished) === 'point') {
        const [lon, lat] = finished.geometry.coordinates;
        this.opts.onPinCreated?.({ id: featureId, lon, lat });
      }
      this.opts.onFinish?.(next, featureId);
    });
    this.draw.start();
    this.draw.setMode('static');
  }

  private readonly handleStyleLoad = (): void => {
    if (!this.destroyed && !this.opts.map.getSource(`${this.opts.prefixId}-polygon`)) this.reattachLayers();
  };
  private readonly handleWindowBlur = (): void => {
    if (this.spacePanActive) this.setSpacePan(false);
  };

  private readonly handleKeyDown = (rawEvent: Event): void => {
    if (this.destroyed) return;
    const event = rawEvent as KeyboardEvent;
    if (event.defaultPrevented) return;
    if (isEditableTarget(event.target)) return;
    const key = event.key;
    const mod = Boolean(event.ctrlKey || event.metaKey);

    if (mod && key.toLowerCase() === 'z') {
      if (event.shiftKey ? this.redo() : this.undo()) event.preventDefault?.();
    } else if (mod && key.toLowerCase() === 'y') {
      if (this.redo()) event.preventDefault?.();
    } else if (key === 'Escape' && this.activeMode !== 'idle') {
      event.preventDefault?.();
      if (this.draw.getModeState() === 'drawing') {
        const prev = this.activeMode;
        this.draw.setMode('static');
        this.draw.setMode(prev);
        this.refreshAndEmit();
      } else {
        this.setMode('idle');
      }
    } else if ((key === 'Delete' || key === 'Backspace') && this.selectedId !== null) {
      if (this.deleteSelected()) event.preventDefault?.();
    } else if (
      (event.code === 'Space' || key === ' ') &&
      !event.repeat &&
      this.activeMode !== 'idle' &&
      !this.spacePanActive
    ) {
      event.preventDefault?.();
      this.setSpacePan(true);
    }
  };

  private readonly handleKeyUp = (rawEvent: Event): void => {
    const event = rawEvent as KeyboardEvent;
    if ((event.code === 'Space' || event.key === ' ') && this.spacePanActive) this.setSpacePan(false);
  };

  private setSpacePan(active: boolean): void {
    this.spacePanActive = active;
    if (active || this.adapter.getLastDraggability()) this.opts.map.dragPan.enable();
    else this.opts.map.dragPan.disable();
    try {
      const style = this.opts.map.getCanvas().style;
      if (active) style.cursor = 'grab';
      else style.removeProperty('cursor');
    } catch {}
  }

  private computeState(): DrawControllerState {
    const userFeatures = this.draw.getSnapshot().filter((f) => !isGuidanceFeature(f));
    const selectionPolygons: LonLat[][] = [];
    const polygonFeatures: SnapshotFeature[] = [];
    let totalLineMeters = 0;
    const pins: DroppedDrawPin[] = [];

    for (const f of userFeatures) {
      const m = featureMode(f);
      if (f.geometry.type === 'Polygon' && SELECTION_MODES.has(m)) {
        const ring = normalizePolygonRing(f.geometry.coordinates[0] as LonLat[]);
        if (ring.length >= 4) {
          selectionPolygons.push(ring);
          polygonFeatures.push(f);
        }
      } else if (f.geometry.type === 'LineString' && m === 'linestring') {
        totalLineMeters += computePathDistanceMeters(f.geometry.coordinates as LonLat[]);
      } else if (f.geometry.type === 'Point' && m === 'point') {
        const [lon, lat] = f.geometry.coordinates;
        if (Number.isFinite(lon) && Number.isFinite(lat)) pins.push({ id: String(f.id), lon, lat });
      }
    }

    if (this.selectedId !== null && !userFeatures.some((f) => String(f.id) === this.selectedId)) this.selectedId = null;
    const totalAreaKm2 = selectionPolygons.length > 0 ? computeMultiPolygonAreaKm2(selectionPolygons) : null;
    const distanceMeters = totalLineMeters > 0 ? totalLineMeters : null;
    const activeCircle =
      polygonFeatures.find(
        (f) =>
          featureMode(f) === 'circle' &&
          (Boolean((f.properties as Record<string, unknown>)?.currentlyDrawing) || String(f.id) === this.selectedId)
      ) ??
      (polygonFeatures.length === 1 && featureMode(polygonFeatures[0]) === 'circle' ? polygonFeatures[0] : undefined);
    const rawRadius =
      activeCircle?.geometry.type === 'Polygon'
        ? estimateCircleRadiusMeters(activeCircle.geometry.coordinates[0] as LonLat[])
        : 0;
    const selPoly = this.selectedId ? polygonFeatures.find((f) => String(f.id) === this.selectedId) : undefined;
    const selArea =
      selPoly?.geometry.type === 'Polygon' ? computeRingAreaKm2(selPoly.geometry.coordinates[0] as LonLat[]) : 0;
    const rectangleBBox = selectionPolygons.length === 1 ? extractRectangleBBox(selectionPolygons[0]) : null;

    return {
      mode: this.activeMode,
      shapeCount: userFeatures.length,
      selectionShapeCount: selectionPolygons.length,
      selectedId: this.selectedId,
      areaKm2: selArea > 0 ? selArea : totalAreaKm2,
      distanceMeters,
      radiusMeters: rawRadius > 0 ? rawRadius : null,
      matchedPlotCount: selectionPolygons.length > 0 ? countPointsInPolygons(this.points, selectionPolygons) : 0,
      instruction: getDrawInstruction(this.activeMode, userFeatures.length, this.selectedId),
      canUndo: this.draw.canUndo(),
      canRedo: this.draw.canRedo(),
      isRectangleOnly: selectionPolygons.length === 1 && rectangleBBox !== null,
      selectionPolygons,
      rectangleBBox,
      pins,
      measurement: { distanceMeters, areaKm2: totalAreaKm2 },
    };
  }

  private refreshAndEmit(): DrawControllerState {
    this.state = this.computeState();
    for (const listener of this.listeners) listener(this.state);
    return this.state;
  }

  getState(): DrawControllerState {
    return this.state;
  }
  subscribe(listener: (state: DrawControllerState) => void): () => void {
    this.listeners.add(listener);
    return () => this.listeners.delete(listener);
  }
  setPoints(points: readonly PointWithCoords[]): void {
    this.points = points ?? [];
    this.refreshAndEmit();
  }

  setMode(mode: DrawToolMode): void {
    if (this.destroyed || !VALID_MODES.has(mode)) return;
    if (this.spacePanActive) this.setSpacePan(false);
    this.activeMode = mode;
    if (mode !== 'select') this.selectedId = null;
    this.draw.setMode(mode === 'idle' ? 'static' : mode);
    this.refreshAndEmit();
  }

  loadRectangleBBox(bbox: RectangleBBox, options: { replaceSelection?: boolean } = {}): string | null {
    const ring = bboxToPolygonRing(bbox);
    return ring.length < 4
      ? null
      : this.loadPolygonRing(ring, { replaceSelection: options.replaceSelection ?? true, mode: 'rectangle' });
  }

  loadPolygonRing(
    ring: ReadonlyArray<LonLat>,
    options: { replaceSelection?: boolean; mode?: 'polygon' | 'rectangle' } = {}
  ): string | null {
    if (this.destroyed) return null;
    const closed = normalizePolygonRing(ring);
    if (closed.length < 4) return null;
    if (options.replaceSelection ?? true) this.removeByFilter((f) => SELECTION_MODES.has(featureMode(f)));
    const mode = options.mode ?? (extractRectangleBBox(closed) ? 'rectangle' : 'polygon');
    const [added] = this.draw.addFeatures([
      { type: 'Feature', geometry: { type: 'Polygon', coordinates: [closed] }, properties: { mode } },
    ]);
    this.refreshAndEmit();
    return added?.valid && added.id !== undefined ? String(added.id) : null;
  }

  addPin(lon: number, lat: number): DroppedDrawPin | null {
    if (this.destroyed || !Number.isFinite(lon) || !Number.isFinite(lat)) return null;
    const [added] = this.draw.addFeatures([
      { type: 'Feature', geometry: { type: 'Point', coordinates: [lon, lat] }, properties: { mode: 'point' } },
    ]);
    this.refreshAndEmit();
    return added?.valid && added.id !== undefined ? { id: String(added.id), lon, lat } : null;
  }

  deleteSelected(): boolean {
    if (this.destroyed || this.selectedId === null) return false;
    const id = this.selectedId;
    this.selectedId = null;
    return this.removeFeature(id) || (this.refreshAndEmit(), false);
  }

  removeFeature(id: string): boolean {
    if (this.destroyed || !id || !this.draw.hasFeature(id)) return false;
    if (this.selectedId === id) this.selectedId = null;
    this.draw.removeFeatures([id]);
    this.refreshAndEmit();
    return true;
  }

  clearSelectionShapes(): void {
    if (this.destroyed) return;
    this.removeByFilter((f) => SELECTION_MODES.has(featureMode(f)));
    this.refreshAndEmit();
  }
  clearAll(): void {
    if (!this.destroyed) {
      this.selectedId = null;
      this.draw.clear();
      this.refreshAndEmit();
    }
  }
  undo(): boolean {
    if (this.destroyed || !this.draw.canUndo()) return false;
    const ok = this.draw.undo();
    this.refreshAndEmit();
    return ok;
  }
  redo(): boolean {
    if (this.destroyed || !this.draw.canRedo()) return false;
    const ok = this.draw.redo();
    this.refreshAndEmit();
    return ok;
  }

  reattachLayers(): void {
    if (this.destroyed) return;
    const preserved = this.draw
      .getSnapshot()
      .filter((f) => !isGuidanceFeature(f))
      .map((f) => ({
        type: 'Feature' as const,
        geometry: f.geometry,
        properties: { mode: featureMode(f) || 'polygon' },
      }));
    const priorMode = this.activeMode;
    try {
      this.draw.stop();
    } catch {}
    this.mountTerraDraw();
    if (preserved.length > 0) this.draw.addFeatures(preserved);
    this.activeMode = priorMode;
    this.draw.setMode(priorMode === 'idle' ? 'static' : priorMode);
    this.refreshAndEmit();
  }

  destroy(): void {
    if (this.destroyed) return;
    this.destroyed = true;
    if (this.spacePanActive) this.setSpacePan(false);
    this.keyboardTarget?.removeEventListener('keydown', this.handleKeyDown);
    this.keyboardTarget?.removeEventListener('keyup', this.handleKeyUp);
    this.keyboardTarget?.removeEventListener('blur', this.handleWindowBlur);
    this.opts.map.off?.('style.load', this.handleStyleLoad);
    this.listeners.clear();
    try {
      this.draw.stop();
    } catch {}
  }

  private removeByFilter(predicate: (feature: SnapshotFeature) => boolean): void {
    const ids = this.draw
      .getSnapshot()
      .filter((f) => !isGuidanceFeature(f) && predicate(f))
      .map((f) => f.id)
      .filter((id): id is string | number => id !== undefined);
    if (ids.length === 0) return;
    if (this.selectedId !== null && ids.some((id) => String(id) === this.selectedId)) this.selectedId = null;
    this.draw.removeFeatures(ids);
  }
}

export function createMapDrawController(options: MapDrawControllerOptions): MapDrawController {
  return new MapDrawController(options);
}
