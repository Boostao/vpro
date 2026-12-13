<script lang="ts">
  import type { Snippet } from 'svelte';
  import type { PMTilesManifest } from '../../bindings/github.com/boostao/vpro/app';
  import SharedMapStage from '../spatial/SharedMapStage.svelte';
  import type { DrawControllerState, DrawToolMode } from '../spatial/draw/drawKit';
  import type { MapPlotPoint } from '../spatial/engine/engineKit';
  import type { SharedMapStageHandle } from '../spatial/sharedMapStageHelpers';
  import type { BECMasterBoundingBox, BECMasterLonLat, BECMasterMapPoint } from './webBECMasterFilter';

  let {
    allPoints = [],
    matchedPoints = [],
    isFiltered = false,
    activePlotNumber = '',
    pmtilesBaseUrl = '/pmtiles',
    manifest = null,
    deferMapMount = false,
    onSelectPlot,
    onDrawStateChange,
    onApplySpatialSelection,
    leftOverlay,
    bottomOverlay,
    alertOverlay,
  }: {
    allPoints: readonly BECMasterMapPoint[];
    matchedPoints: readonly BECMasterMapPoint[];
    isFiltered: boolean;
    activePlotNumber?: string;
    pmtilesBaseUrl?: string;
    manifest?: PMTilesManifest | null;
    deferMapMount?: boolean;
    onSelectPlot: (plotNumber: string) => void;
    onDrawStateChange?: (state: DrawControllerState, meta: { programmatic: boolean }) => void;
    onApplySpatialSelection?: (state: DrawControllerState) => void;
    leftOverlay?: Snippet;
    bottomOverlay?: Snippet;
    alertOverlay?: Snippet;
  } = $props();

  let stageRef = $state<SharedMapStageHandle | undefined>(undefined);
  let stageReady = false;
  let suppressDrawEcho = false;
  let queuedBBox: BECMasterBoundingBox | null = null;
  let queuedPolygons: BECMasterLonLat[][] | null = null;

  function toMapPlotPoint(pt: BECMasterMapPoint): MapPlotPoint {
    const bgc = `${pt.zone ?? ''}${pt.subZone ?? ''}`.trim();
    return {
      plotNumber: pt.plotNumber,
      lat: pt.lat,
      lon: pt.lon,
      zone: pt.zone,
      subZone: pt.subZone,
      fieldBgc: bgc,
      siteUnit: pt.siteSeries,
      projectId: pt.projectId,
      region: pt.region,
    };
  }

  // Memoized on allPoints identity so panning, hovering, or drawing never re-uploads plot GeoJSON.
  const stagePlots = $derived<MapPlotPoint[]>(allPoints.map(toMapPlotPoint));
  const matchedPlotIdSet = $derived<ReadonlySet<string> | null>(
    isFiltered ? new Set(matchedPoints.map((pt) => pt.plotNumber)) : null
  );

  function withSuppressedDrawEcho(fn: () => void) {
    suppressDrawEcho = true;
    try {
      fn();
    } finally {
      suppressDrawEcho = false;
    }
  }

  function flushQueuedShapes() {
    if (!stageRef) return;
    if (queuedBBox) {
      const box = queuedBBox;
      queuedBBox = null;
      withSuppressedDrawEcho(() => {
        stageRef?.loadRectangleBBox(box, { replaceSelection: true });
      });
    } else if (queuedPolygons) {
      const rings = queuedPolygons;
      queuedPolygons = null;
      withSuppressedDrawEcho(() => {
        stageRef?.clearDrawShapes();
        rings.forEach((ring, idx) => {
          stageRef?.loadPolygonRing(ring, { replaceSelection: idx === 0 });
        });
      });
    }
  }

  function handleStageSelectPlot(plot: MapPlotPoint) {
    if (plot?.plotNumber) {
      onSelectPlot(plot.plotNumber);
    }
  }

  function handleStageDrawStateChange(next: DrawControllerState) {
    if (!stageReady) {
      stageReady = true;
      if (queuedBBox || queuedPolygons) {
        flushQueuedShapes();
        return;
      }
    }
    onDrawStateChange?.(next, { programmatic: suppressDrawEcho });
  }

  function handleStageApplySelection(state: DrawControllerState) {
    onApplySpatialSelection?.(state);
  }

  export function fitToPoints(points?: readonly BECMasterMapPoint[]) {
    if (points && points.length > 0) {
      stageRef?.fitToPlots(points.map(toMapPlotPoint));
      return;
    }
    const target = isFiltered && matchedPoints.length > 0 ? matchedPoints : allPoints;
    stageRef?.fitToPlots(target.length > 0 ? target.map(toMapPlotPoint) : []);
  }

  export function setDrawMode(mode: DrawToolMode) {
    stageRef?.setDrawMode(mode);
  }

  export function loadRectangleBBox(nextBBox: BECMasterBoundingBox) {
    queuedPolygons = null;
    if (!stageReady || !stageRef) {
      queuedBBox = nextBBox;
      return;
    }
    queuedBBox = null;
    withSuppressedDrawEcho(() => {
      stageRef?.loadRectangleBBox(nextBBox, { replaceSelection: true });
    });
  }

  export function loadPolygons(rings: ReadonlyArray<ReadonlyArray<BECMasterLonLat>>) {
    queuedBBox = null;
    const copied = rings.map((ring) => ring.map(([lon, lat]) => [lon, lat] as BECMasterLonLat));
    if (!stageReady || !stageRef) {
      queuedPolygons = copied;
      return;
    }
    queuedPolygons = null;
    withSuppressedDrawEcho(() => {
      stageRef?.clearDrawShapes();
      copied.forEach((ring, idx) => {
        stageRef?.loadPolygonRing(ring, { replaceSelection: idx === 0 });
      });
    });
  }

  export function clearDrawShapes() {
    queuedBBox = null;
    queuedPolygons = null;
    withSuppressedDrawEcho(() => {
      stageRef?.clearDrawShapes();
    });
  }
</script>

<section class="web-map-canvas-root" aria-label="Interactive BECMaster Plot Map" data-web-map-canvas>
  <SharedMapStage
    bind:this={stageRef}
    plots={stagePlots}
    {activePlotNumber}
    matchedPlotNumbers={matchedPlotIdSet}
    {isFiltered}
    {manifest}
    {pmtilesBaseUrl}
    isWebMode={true}
    showAdminBoundaries={false}
    showWmsOverlay={false}
    showDiscrepancyVectors={false}
    show3DTilt={false}
    deferInitialFit={allPoints.length === 0}
    deferEngineMount={deferMapMount}
    searchPlaceholder="Find PlotNumber, Site Unit, or Lat/Lon / UTM..."
    ariaLabel="Interactive BECMaster Plot Map"
    dataTestId="web-map-canvas-stage"
    onSelectPlot={handleStageSelectPlot}
    onDrawStateChange={handleStageDrawStateChange}
    onApplySelection={handleStageApplySelection}
    {leftOverlay}
    {bottomOverlay}
    {alertOverlay}
  />
</section>

<style>
  .web-map-canvas-root {
    position: relative;
    width: 100%;
    height: 100%;
    min-height: 0;
    overflow: hidden;
  }
</style>
