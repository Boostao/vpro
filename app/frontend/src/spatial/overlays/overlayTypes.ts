import { BEC_ZONE_NAMES, parseBECZoneFromBGC, type BGCFeatureInspectInfo } from '../geospatialBgcCatalog';

export type { BGCFeatureInspectInfo };

export interface OverlayBasemapOption {
  id: string;
  label: string;
  shortLabel?: string;
  description?: string;
  online: boolean;
  darkTheme: boolean;
  swatchBg: string;
  swatchAccent: string;
  requiresConfig?: boolean;
  attribution?: string;
}

export interface OverlayWmsOption {
  id: string;
  label: string;
  attribution?: string;
}

export interface OverlayLayerVisibility {
  bgcFill: boolean;
  bgcLabels: boolean;
  bcGovRoads: boolean;
  forestRegions: boolean;
  ecosections: boolean;
  nrDistricts: boolean;
  hillshade3D: boolean;
  bcOpenMapsWMS: boolean;
  discrepancyVectors: boolean;
}

export interface OverlayLayerOpacity {
  bgc: number;
  admin: number;
  wms: number;
  roads: number;
}

export type PlotColorMode = 'status' | 'zone' | 'siteUnit';

export type DrawToolMode = 'idle' | 'select' | 'rectangle' | 'polygon' | 'freehand' | 'circle' | 'linestring' | 'point';

export interface DrawHudState {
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
  isRectangleOnly?: boolean;
}

export type CursorReadout = {
  lat: number;
  lon: number;
  utmZone: number | null;
  utmEasting: number | null;
  utmNorthing: number | null;
  zoom: number;
} | null;

export interface ParsedCoordinateJump {
  lat: number;
  lon: number;
  label: string;
}

export interface SearchPlotOption {
  plotNumber: string;
  label: string;
  sublabel?: string;
  lat: number;
  lon: number;
  flagged?: boolean;
}

export interface OverlapPlotItem {
  plotNumber: string;
  bgc?: string;
  siteUnit?: string;
  projectId?: string;
  flagged?: boolean;
}

export interface DroppedPinInfo {
  id: string;
  label: string;
  lat: number;
  lon: number;
  utmZone: number | null;
  utmEasting: number | null;
  utmNorthing: number | null;
  bgcUnit?: string;
  zoneName?: string;
  ecosection?: string;
  district?: string;
  ntsSheet?: string;
  loading?: boolean;
}

export interface OverlayScreenAnchor {
  x: number;
  y: number;
}

export interface BecZoneLegendEntry {
  code: string;
  name: string;
  color: string;
}

// Official BC Ministry of Forests BEC v13 Zone thematic palette (16 zones)
export const OVERLAY_BEC_ZONE_PALETTE: Readonly<Record<string, string>> = Object.freeze({
  CDF: '#a3cc51',
  CWH: '#20854e',
  MH: '#5c4d99',
  CMA: '#b8c4d0',
  IMA: '#c9d4df',
  BAFA: '#9eb0c2',
  ESSF: '#7a5299',
  ICH: '#2d9a8c',
  SBS: '#3b82b6',
  SBPS: '#6aaed6',
  MS: '#9e7bb5',
  IDF: '#d99b26',
  PP: '#e07b39',
  BG: '#c94a38',
  BWBS: '#4a90a4',
  SWB: '#6d8fa6',
});

export const OVERLAY_BEC_ZONE_ENTRIES: readonly BecZoneLegendEntry[] = Object.freeze(
  Object.keys(OVERLAY_BEC_ZONE_PALETTE).map((code) => ({
    code,
    name: BEC_ZONE_NAMES[code] ?? code,
    color: OVERLAY_BEC_ZONE_PALETTE[code] ?? '#474543',
  }))
);

export const DEFAULT_DRAW_INSTRUCTIONS: Readonly<Record<DrawToolMode, string>> = Object.freeze({
  idle: 'Select a drawing tool to mark an area, measure distance, or drop a pin.',
  select: 'Click a shape to move it or drag its corners. Press Delete to remove.',
  rectangle: 'Click the first corner, then click the opposite corner. Press Esc to finish.',
  polygon: 'Click to place each corner, then double-click or click the start point to close.',
  freehand: 'Click and drag to trace a custom area around your plots.',
  circle: 'Click the centre point, then move outward and click to set the radius.',
  linestring: 'Click along a route to measure distance. Double-click to finish.',
  point: 'Click anywhere on the map to drop a coordinate pin.',
});

export function resolveBecZoneColor(zoneOrBgc: string | null | undefined): string {
  const raw = String(zoneOrBgc ?? '').trim();
  if (!raw) return '#003366';
  const direct = OVERLAY_BEC_ZONE_PALETTE[raw.toUpperCase()];
  if (direct) return direct;
  const parsed = parseBECZoneFromBGC(raw);
  return (parsed.zone && OVERLAY_BEC_ZONE_PALETTE[parsed.zone]) || '#003366';
}

export function formatLatLon(lat: number, lon: number, decimals = 4): string {
  if (!Number.isFinite(lat) || !Number.isFinite(lon)) return '';
  const latDir = lat >= 0 ? 'N' : 'S';
  const lonDir = lon >= 0 ? 'E' : 'W';
  return `${Math.abs(lat).toFixed(decimals)}\u00B0 ${latDir}, ${Math.abs(lon).toFixed(decimals)}\u00B0 ${lonDir}`;
}

export function formatUtmCompact(
  zone: number | null | undefined,
  easting: number | null | undefined,
  northing: number | null | undefined
): string | null {
  if (
    typeof zone !== 'number' ||
    typeof easting !== 'number' ||
    typeof northing !== 'number' ||
    !Number.isFinite(zone) ||
    !Number.isFinite(easting) ||
    !Number.isFinite(northing)
  ) {
    return null;
  }
  return `UTM ${Math.round(zone)}N ${Math.round(easting)} E ${Math.round(northing)} N`;
}

export function formatMetricArea(areaKm2: number | null | undefined): string | null {
  if (typeof areaKm2 !== 'number' || !Number.isFinite(areaKm2) || areaKm2 <= 0) return null;
  if (areaKm2 < 1) {
    const ha = areaKm2 * 100;
    return ha < 10 ? `${ha.toFixed(2)} ha` : `${ha.toFixed(1)} ha`;
  }
  if (areaKm2 < 100) return `${areaKm2.toFixed(2)} km\u00B2`;
  return `${Math.round(areaKm2).toLocaleString()} km\u00B2`;
}

export function formatMetricDistance(meters: number | null | undefined): string | null {
  if (typeof meters !== 'number' || !Number.isFinite(meters) || meters <= 0) return null;
  if (meters < 1000) {
    return `${Math.round(meters).toLocaleString()} m`;
  }
  const km = meters / 1000;
  return km < 100 ? `${km.toFixed(2)} km` : `${km.toFixed(1)} km`;
}

export function clampPopupAnchor(
  anchor: OverlayScreenAnchor | null | undefined,
  cardWidth: number,
  cardHeight: number,
  containerWidth?: number,
  containerHeight?: number
): { left: number; top: number } | null {
  if (!anchor || !Number.isFinite(anchor.x) || !Number.isFinite(anchor.y)) return null;
  const pad = 12;
  let left = anchor.x + 12;
  let top = anchor.y + 12;
  if (typeof containerWidth === 'number' && containerWidth > 0) {
    if (left + cardWidth + pad > containerWidth) {
      left = Math.max(pad, anchor.x - cardWidth - 12);
    }
    left = Math.max(pad, Math.min(left, Math.max(pad, containerWidth - cardWidth - pad)));
  }
  if (typeof containerHeight === 'number' && containerHeight > 0) {
    if (top + cardHeight + pad > containerHeight) {
      top = Math.max(pad, anchor.y - cardHeight - 12);
    }
    top = Math.max(pad, Math.min(top, Math.max(pad, containerHeight - cardHeight - pad)));
  }
  return { left: Math.round(left), top: Math.round(top) };
}
