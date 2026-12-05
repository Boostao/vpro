import type { LayerSpecification, SourceSpecification } from 'maplibre-gl';
import type { SpatialWorkbenchPayload } from '../../bindings/github.com/boostao/vpro/app';
import type { SpatialComputeBackendInfo } from './spatialCompute';
import { pointInPolygonRing } from './spatialFlatGeobuf';

type SpatialGeoArrowColumns = SpatialWorkbenchPayload['geoArrow'];

export interface WorkbenchPlotPoint {
  index: number;
  plotNumber: string;
  lon: number;
  lat: number;
  hasUtm: boolean;
  utmDerivedLon: number | null;
  utmDerivedLat: number | null;
  divergenceMeters: number;
  divergenceFlagged: boolean;
  longitudeFlipped: boolean;
  elevation: number | null;
  slope: number | null;
  aspect: number | null;
  zone: string;
  subZone: string;
  fieldBgc: string;
  gisBgc: string;
  bgcMismatch: boolean;
  siteUnit: string;
  ecosection: string;
  fsRegionDistrict: string;
}

export interface DiscrepancyVectorSegment {
  plotNumber: string;
  sourcePosition: [number, number];
  targetPosition: [number, number];
  divergenceMeters: number;
  flagged: boolean;
}

export const INITIAL_COMPUTE_INFO: SpatialComputeBackendInfo = {
  backend: 'webgl2-cpu',
  available: false,
  adapterLabel: 'Probing GPU compute...',
  maxComputeWorkgroupSizeX: 0,
  fallbackReason: null,
};

export function materializeWorkbenchPlots(cols: SpatialGeoArrowColumns | null | undefined): {
  points: WorkbenchPlotPoint[];
  coordsFloat32: Float32Array;
  discrepancyVectors: DiscrepancyVectorSegment[];
} {
  if (!cols || !cols.count) {
    return { points: [], coordsFloat32: new Float32Array(0), discrepancyVectors: [] };
  }
  const n = cols.count;
  const points: WorkbenchPlotPoint[] = new Array(n);
  const coordsFloat32 = new Float32Array(n * 2);
  const discrepancyVectors: DiscrepancyVectorSegment[] = [];

  for (let i = 0; i < n; i++) {
    const lon = cols.lon?.[i] ?? 0;
    const lat = cols.lat?.[i] ?? 0;
    const hasUtm = cols.hasUtm?.[i] ?? false;
    const utmLon = hasUtm ? (cols.utmDerivedLon?.[i] ?? null) : null;
    const utmLat = hasUtm ? (cols.utmDerivedLat?.[i] ?? null) : null;
    const divM = cols.divergenceMeters?.[i] ?? 0;
    const divFlag = cols.divergenceFlagged?.[i] ?? false;

    coordsFloat32[i * 2] = lon;
    coordsFloat32[i * 2 + 1] = lat;

    const pt: WorkbenchPlotPoint = {
      index: i,
      plotNumber: cols.plotNumber?.[i] ?? '',
      lon,
      lat,
      hasUtm,
      utmDerivedLon: utmLon,
      utmDerivedLat: utmLat,
      divergenceMeters: divM,
      divergenceFlagged: divFlag,
      longitudeFlipped: cols.longitudeFlipped?.[i] ?? false,
      elevation: cols.hasElevation?.[i] ? (cols.elevation?.[i] ?? null) : null,
      slope: cols.hasSlope?.[i] ? (cols.slope?.[i] ?? null) : null,
      aspect: cols.hasAspect?.[i] ? (cols.aspect?.[i] ?? null) : null,
      zone: cols.zone?.[i] ?? '',
      subZone: cols.subZone?.[i] ?? '',
      fieldBgc: cols.fieldBgc?.[i] ?? '',
      gisBgc: cols.gisBgc?.[i] ?? '',
      bgcMismatch: cols.bgcMismatch?.[i] ?? false,
      siteUnit: cols.siteUnit?.[i] ?? '',
      ecosection: cols.ecosection?.[i] ?? '',
      fsRegionDistrict: cols.fsRegionDistrict?.[i] ?? '',
    };
    points[i] = pt;

    if (hasUtm && utmLon !== null && utmLat !== null && divM >= 5.0) {
      discrepancyVectors.push({
        plotNumber: pt.plotNumber,
        sourcePosition: [lon, lat],
        targetPosition: [utmLon, utmLat],
        divergenceMeters: divM,
        flagged: divFlag,
      });
    }
  }

  return { points, coordsFloat32, discrepancyVectors };
}

export interface SpatialStampOptions {
  allScoped: boolean;
  plotNumbers: string[];
  stampGisBgc: boolean;
  stampAdminFields: boolean;
  onlyWhenBlank: boolean;
  normalizeLongitudeSign: boolean;
  syncUtmFromLatLon: boolean;
  syncLatLonFromUTM: boolean;
}

export interface SpatialAOICommitInput {
  mode: 'update_active' | 'create_project_su' | 'create_su_file';
  suName: string;
  filePath: string;
  siteUnit: string;
  includeNonAoiPlotsAsUnassigned: boolean;
  activate: boolean;
}

export interface SpatialGpkgExportInput {
  destinationPath: string;
  crs: 'EPSG:3005' | 'EPSG:4326';
  includeAttributeTables: boolean;
  includeUnlocatedPlots: boolean;
}

export function filterWorkbenchPlots(
  plotPoints: WorkbenchPlotPoint[],
  zoneFilter: string,
  plotSearch: string
): WorkbenchPlotPoint[] {
  const zf = zoneFilter.trim().toUpperCase();
  const sq = plotSearch.trim().toLowerCase();
  return plotPoints.filter((pt) => {
    if (zf && pt.zone.toUpperCase() !== zf && !pt.gisBgc.toUpperCase().startsWith(zf)) {
      return false;
    }
    if (sq && !pt.plotNumber.toLowerCase().includes(sq) && !pt.siteUnit.toLowerCase().includes(sq)) {
      return false;
    }
    return true;
  });
}

export function extractDistinctZones(plotPoints: WorkbenchPlotPoint[]): string[] {
  const set = new Set<string>();
  for (const p of plotPoints) {
    if (p.zone) set.add(p.zone);
  }
  return [...set].sort();
}

type AOIGeoJSONFeature = {
  type: 'Feature';
  properties: Record<string, never>;
  geometry:
    | { type: 'Polygon'; coordinates: Array<Array<[number, number]>> }
    | { type: 'LineString'; coordinates: Array<[number, number]> }
    | { type: 'Point'; coordinates: [number, number] };
};

function buildAOIGeoJSONFeatureCollection(aoiVertices: Array<[number, number]>) {
  const features: AOIGeoJSONFeature[] = [];
  if (aoiVertices.length >= 3) {
    const closed = [...aoiVertices, aoiVertices[0]];
    features.push({
      type: 'Feature',
      properties: {},
      geometry: { type: 'Polygon', coordinates: [closed] },
    });
  } else if (aoiVertices.length === 2) {
    features.push({
      type: 'Feature',
      properties: {},
      geometry: { type: 'LineString', coordinates: aoiVertices },
    });
  }
  for (const v of aoiVertices) {
    features.push({
      type: 'Feature',
      properties: {},
      geometry: { type: 'Point', coordinates: v },
    });
  }
  return { type: 'FeatureCollection' as const, features };
}

export function computeViewportAOIRectangle(
  mapBounds: { getWest(): number; getSouth(): number; getEast(): number; getNorth(): number } | null,
  payloadBBox?: readonly number[] | null
): Array<[number, number]> {
  let minLon = -124.5;
  let minLat = 53.2;
  let maxLon = -121.5;
  let maxLat = 54.6;
  if (mapBounds) {
    const padLon = (mapBounds.getEast() - mapBounds.getWest()) * 0.15;
    const padLat = (mapBounds.getNorth() - mapBounds.getSouth()) * 0.15;
    minLon = Math.round((mapBounds.getWest() + padLon) * 1e5) / 1e5;
    maxLon = Math.round((mapBounds.getEast() - padLon) * 1e5) / 1e5;
    minLat = Math.round((mapBounds.getSouth() + padLat) * 1e5) / 1e5;
    maxLat = Math.round((mapBounds.getNorth() - padLat) * 1e5) / 1e5;
  } else if (payloadBBox && payloadBBox.length >= 4) {
    [minLon, minLat, maxLon, maxLat] = payloadBBox;
  }
  return [
    [minLon, minLat],
    [maxLon, minLat],
    [maxLon, maxLat],
    [minLon, maxLat],
  ];
}

export function isAbsoluteFilesystemPath(rawPath: string): boolean {
  const trimmed = rawPath.trim();
  if (!trimmed) return false;
  return trimmed.startsWith('/') || /^[A-Za-z]:[\\/]/.test(trimmed) || trimmed.startsWith('\\\\');
}

function resolveProjectExportsDir(projectPath?: string | null): { dir: string; sep: '/' | '\\' } | null {
  const raw = typeof projectPath === 'string' ? projectPath.trim() : '';
  if (!raw || !isAbsoluteFilesystemPath(raw)) return null;
  const sep: '/' | '\\' = raw.includes('\\') && !raw.includes('/') ? '\\' : '/';
  const cleaned = raw.replace(/[\\/]+$/, '');
  const lastSep = Math.max(cleaned.lastIndexOf('/'), cleaned.lastIndexOf('\\'));
  if (lastSep <= 0) return null;
  const parentDir = cleaned.slice(0, lastSep);
  if (!isAbsoluteFilesystemPath(parentDir)) return null;
  const parentSep = Math.max(parentDir.lastIndexOf('/'), parentDir.lastIndexOf('\\'));
  const parentBase = parentSep >= 0 ? parentDir.slice(parentSep + 1) : parentDir;
  if (parentBase.toLowerCase() === 'projects' && parentSep > 0) {
    const dataDir = parentDir.slice(0, parentSep);
    if (isAbsoluteFilesystemPath(dataDir)) {
      return { dir: `${dataDir}${sep}exports`, sep };
    }
  }
  return { dir: `${parentDir}${sep}exports`, sep };
}

export function buildDefaultGeoPackageExportPath(project: string, projectPath?: string | null): string {
  const safeProj = (project || 'vpro').replace(/[^A-Za-z0-9_-]+/g, '_') || 'vpro';
  const fileName = `${safeProj}_plots.gpkg`;
  const exportsDir = resolveProjectExportsDir(projectPath);
  if (!exportsDir) return '';
  return `${exportsDir.dir}${exportsDir.sep}${fileName}`;
}

export function resolveGeoPackageDestinationPath(
  rawDest: string,
  project: string,
  projectPath?: string | null
): string | null {
  const trimmed = rawDest.trim();
  if (!trimmed) return null;
  const withExt = trimmed.toLowerCase().endsWith('.gpkg') ? trimmed : `${trimmed}.gpkg`;
  if (isAbsoluteFilesystemPath(withExt)) {
    return withExt;
  }
  const segments = withExt.split(/[\\/]+/).filter(Boolean);
  if (segments.length === 0 || segments.some((s) => s === '.' || s === '..')) {
    return null;
  }
  const exportsDir = resolveProjectExportsDir(projectPath);
  if (!exportsDir) {
    return null;
  }
  return `${exportsDir.dir}${exportsDir.sep}${segments.join(exportsDir.sep)}`;
}

function hasInvalidOrDiagnosticQACoordinates(row: {
  diagnostics?: string[] | null;
  latitude?: number | null;
  longitude?: number | null;
}): boolean {
  if (Array.isArray(row.diagnostics) && row.diagnostics.length > 0) {
    return true;
  }
  const lat = row.latitude;
  const lon = row.longitude;
  if (lat != null && lon != null) {
    if (
      !Number.isFinite(lat) ||
      !Number.isFinite(lon) ||
      (lat === 0 && lon === 0) ||
      lat < -90 ||
      lat > 90 ||
      lon < -180 ||
      lon > 180
    ) {
      return true;
    }
  } else if ((lat != null) !== (lon != null)) {
    return true;
  }
  return false;
}

export function initQASelectedPlots(
  rows: Array<{
    plotNumber: string;
    bgcMismatch?: boolean;
    divergenceFlagged?: boolean;
    longitudeSignFlipped?: boolean;
    storedGisBgc?: string;
    suggestedGisBgc?: string;
  }>
): Record<string, boolean> {
  const nextSelected: Record<string, boolean> = {};
  for (const r of rows) {
    if (r.bgcMismatch || r.divergenceFlagged || r.longitudeSignFlipped || (!r.storedGisBgc && !!r.suggestedGisBgc)) {
      nextSelected[r.plotNumber] = true;
    }
  }
  return nextSelected;
}

export function filterSpatialQARows<
  T extends {
    bgcMismatch?: boolean;
    divergenceFlagged?: boolean;
    longitudeSignFlipped?: boolean;
    elevationFlagged?: boolean;
    storedGisBgc?: string;
    suggestedGisBgc?: string;
    diagnostics?: string[] | null;
    latitude?: number | null;
    longitude?: number | null;
  },
>(rows: T[], onlyIssues: boolean): T[] {
  if (!onlyIssues) return rows;
  return rows.filter(
    (r) =>
      r.bgcMismatch ||
      r.divergenceFlagged ||
      r.longitudeSignFlipped ||
      r.elevationFlagged ||
      (!r.storedGisBgc && !!r.suggestedGisBgc) ||
      hasInvalidOrDiagnosticQACoordinates(r)
  );
}

export interface MapAOIHost {
  getSource(id: string): object | undefined;
  isStyleLoaded(): boolean | void;
  addSource(id: string, source: SourceSpecification): unknown;
  addLayer(layer: LayerSpecification): unknown;
}

export function syncMapAOIOverlay(
  mapInstance: MapAOIHost | null | undefined,
  aoiVertices: Array<[number, number]>
): void {
  if (!mapInstance) return;
  const fc = buildAOIGeoJSONFeatureCollection(aoiVertices);
  const src = mapInstance.getSource('vpro-aoi-overlay') as { setData?: (data: unknown) => void } | undefined;
  if (src) {
    src.setData?.(fc);
    return;
  }
  if (!mapInstance.isStyleLoaded()) return;
  mapInstance.addSource('vpro-aoi-overlay', { type: 'geojson', data: fc });
  mapInstance.addLayer({
    id: 'vpro-aoi-fill',
    type: 'fill',
    source: 'vpro-aoi-overlay',
    filter: ['==', '$type', 'Polygon'],
    paint: { 'fill-color': '#FCBA19', 'fill-opacity': 0.22 },
  });
  mapInstance.addLayer({
    id: 'vpro-aoi-stroke',
    type: 'line',
    source: 'vpro-aoi-overlay',
    paint: { 'line-color': '#FCBA19', 'line-width': 2.5 },
  });
  mapInstance.addLayer({
    id: 'vpro-aoi-vertices',
    type: 'circle',
    source: 'vpro-aoi-overlay',
    filter: ['==', '$type', 'Point'],
    paint: {
      'circle-radius': 5,
      'circle-color': '#003366',
      'circle-stroke-color': '#FCBA19',
      'circle-stroke-width': 2,
    },
  });
}

const DEFAULT_BC_BOUNDS: [[number, number], [number, number]] = [
  [-139.06, 48.2],
  [-114.05, 60.0],
];

function computeShortestLongitudeArc(lons: number[]): [number, number] {
  const sorted = [...lons].sort((a, b) => a - b);
  if (sorted.length === 1) return [sorted[0], sorted[0]];
  let maxGap = -1;
  let gapAfterIdx = sorted.length - 1;
  for (let i = 0; i < sorted.length - 1; i++) {
    const gap = sorted[i + 1] - sorted[i];
    if (gap > maxGap) {
      maxGap = gap;
      gapAfterIdx = i;
    }
  }
  const wrapGap = sorted[0] + 360 - sorted[sorted.length - 1];
  if (wrapGap >= maxGap) {
    return [sorted[0], sorted[sorted.length - 1]];
  }
  const west = sorted[gapAfterIdx + 1];
  const east = sorted[gapAfterIdx] + 360;
  return [west, east];
}

export function computeMapFitBounds(
  payload: SpatialWorkbenchPayload | null
):
  | { kind: 'jump'; center: [number, number]; zoom: number }
  | { kind: 'bounds'; bounds: [[number, number], [number, number]] }
  | null {
  if (!payload || payload.plottableCount === 0) return null;

  const lons = payload.geoArrow?.lon;
  const lats = payload.geoArrow?.lat;
  const n = payload.geoArrow?.count ?? 0;

  if (n > 0 && Array.isArray(lons) && Array.isArray(lats) && lons.length >= n && lats.length >= n) {
    const regionalLons: number[] = [];
    const regionalLats: number[] = [];
    const allLons: number[] = [];
    const allLats: number[] = [];
    for (let i = 0; i < n; i++) {
      const lon = lons[i];
      const lat = lats[i];
      if (!Number.isFinite(lon) || !Number.isFinite(lat)) continue;
      allLons.push(lon);
      allLats.push(lat);
      if (lat >= 45.0 && lat <= 85.0 && lon >= -170.0 && lon <= -100.0) {
        regionalLons.push(lon);
        regionalLats.push(lat);
      }
    }
    const useLons = regionalLons.length > 0 ? regionalLons : allLons;
    const useLats = regionalLats.length > 0 ? regionalLats : allLats;
    if (useLons.length > 0) {
      const [westLon, eastLon] = computeShortestLongitudeArc(useLons);
      let minLat = Infinity;
      let maxLat = -Infinity;
      for (const lat of useLats) {
        if (lat < minLat) minLat = lat;
        if (lat > maxLat) maxLat = lat;
      }
      const lonSpan = eastLon - westLon;
      const latSpan = maxLat - minLat;
      if (lonSpan < 0.005 && latSpan < 0.005) {
        const normCenterLon = westLon > 180 ? westLon - 360 : westLon;
        return { kind: 'jump', center: [normCenterLon, minLat], zoom: 9.5 };
      }
      if (lonSpan > 70 || latSpan > 50) {
        return { kind: 'bounds', bounds: DEFAULT_BC_BOUNDS };
      }
      return {
        kind: 'bounds',
        bounds: [
          [westLon, minLat],
          [eastLon, maxLat],
        ],
      };
    }
  }

  if (!Array.isArray(payload.boundingBox) || payload.boundingBox.length < 4) return null;
  let [minLon, minLat, maxLon, maxLat] = payload.boundingBox;
  if (!Number.isFinite(minLon) || !Number.isFinite(maxLon) || !Number.isFinite(minLat) || !Number.isFinite(maxLat)) {
    return null;
  }
  const directSpan = Math.abs(maxLon - minLon);
  const antimeridianSpan = minLon + 360 - maxLon;
  if (directSpan > 180 && antimeridianSpan > 0 && antimeridianSpan <= 60) {
    const west = maxLon;
    const east = minLon + 360;
    if (antimeridianSpan < 0.005 && Math.abs(maxLat - minLat) < 0.005) {
      return { kind: 'jump', center: [west > 180 ? west - 360 : west, minLat], zoom: 9.5 };
    }
    return {
      kind: 'bounds',
      bounds: [
        [west, minLat],
        [east, maxLat],
      ],
    };
  }
  if (directSpan > 70 || Math.abs(maxLat - minLat) > 50) {
    return { kind: 'bounds', bounds: DEFAULT_BC_BOUNDS };
  }
  if (directSpan < 0.005 && Math.abs(maxLat - minLat) < 0.005) {
    return { kind: 'jump', center: [minLon, minLat], zoom: 9.5 };
  }
  return {
    kind: 'bounds',
    bounds: [
      [minLon, minLat],
      [maxLon, maxLat],
    ],
  };
}

export interface MapViewportHost {
  jumpTo(options: { center: [number, number]; zoom: number }): unknown;
  fitBounds(
    bounds: [[number, number], [number, number]],
    options?: { padding?: number; maxZoom?: number; duration?: number }
  ): unknown;
}

export function fitMapToPayloadBounds(
  mapInstance: MapViewportHost | null | undefined,
  payload: SpatialWorkbenchPayload | null
): void {
  if (!mapInstance) return;
  const target = computeMapFitBounds(payload);
  if (!target) return;
  if (target.kind === 'jump') {
    mapInstance.jumpTo({ center: target.center, zoom: target.zoom });
    return;
  }
  mapInstance.fitBounds(target.bounds, { padding: 48, maxZoom: 10, duration: 500 });
}

export function filterCoordinateDiagnosticRows<
  TRow extends {
    plotNumber: string;
    bgcMismatch?: boolean;
    diagnostics?: string[] | null;
    latitude?: number | null;
    longitude?: number | null;
    divergenceFlagged?: boolean;
    longitudeSignFlipped?: boolean;
  },
>(rows: readonly TRow[] | null | undefined): TRow[] {
  return (rows ?? []).filter(
    (r) =>
      hasInvalidOrDiagnosticQACoordinates(r) &&
      !(r.bgcMismatch && (r.diagnostics?.length ?? 0) === 1 && (r.diagnostics?.[0] ?? '').startsWith('Field BGC'))
  );
}

export function computeViewportFilterBounds(
  mapInstance: {
    getBounds(): { getWest(): number; getSouth(): number; getEast(): number; getNorth(): number };
  } | null,
  boundingBox: readonly number[] | null | undefined
): [number, number, number, number] {
  if (mapInstance) {
    const b = mapInstance.getBounds();
    return [b.getWest(), b.getSouth(), b.getEast(), b.getNorth()];
  }
  if (boundingBox && boundingBox.length >= 4) {
    return [boundingBox[0], boundingBox[1], boundingBox[2], boundingBox[3]];
  }
  return [-140, 47, -113, 61];
}

export async function fetchAOIPolygonPreview<TResult>(
  contextId: string,
  ringSnapshot: Array<[number, number]>,
  plotPoints: readonly WorkbenchPlotPoint[],
  zoneFilter: string,
  selectRpc: (
    ctxId: string,
    req: { polygon: Array<[number, number]>; rings: number[][][]; zone: string }
  ) => Promise<TResult>
): Promise<{ res?: TResult; suggested: string; cause: unknown }> {
  const localMatches = plotPoints.filter((p) => pointInPolygonRing(p.lon, p.lat, ringSnapshot));
  const suggested = localMatches[0]?.gisBgc ? `${localMatches[0].gisBgc}/01` : '';
  try {
    const res = await selectRpc(contextId, { polygon: ringSnapshot, rings: [], zone: zoneFilter.trim() });
    return { res, suggested, cause: null };
  } catch (cause) {
    return { suggested: '', cause };
  }
}
