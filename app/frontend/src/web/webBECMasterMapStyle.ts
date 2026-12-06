import type { ExpressionSpecification, LayerSpecification, SourceSpecification, StyleSpecification } from 'maplibre-gl';
import type { PMTilesManifest } from '../../bindings/github.com/boostao/vpro/app';
import {
  BC_BGC_TILE_BOUNDS,
  DEFAULT_LIVE_BGC_TILE_URL,
  LIVE_BGC_VECTOR_LAYER,
  extractBGCFeatureInfo,
} from '../spatial/geospatialBgcCatalog';
import { buildBECZoneMatchExpression, resolvePMTilesArchiveUrl } from '../spatial/engine/mapStyleBuilder';
import type { BECMasterBoundingBox, BECMasterMapPoint } from './webBECMasterTypes';

export const WEB_LIVE_BGC_TILE_URL = DEFAULT_LIVE_BGC_TILE_URL;

export const WEB_LIVE_BGC_VECTOR_LAYER = LIVE_BGC_VECTOR_LAYER;

export const WEB_BC_TILE_BOUNDS: [number, number, number, number] = [...BC_BGC_TILE_BOUNDS];

export interface WebBGCFeatureSummary {
  bgcUnit: string;
  zone: string;
  subZone: string;
  zoneName: string;
}

export function extractWebBGCFeatureSummary(
  props: Record<string, unknown> | null | undefined
): WebBGCFeatureSummary | null {
  const info = extractBGCFeatureInfo(props);
  if (!info) return null;
  return {
    bgcUnit: info.bgcUnit,
    zone: info.zone,
    subZone: info.subZone,
    zoneName: info.zoneName,
  };
}

export type WebMapBasemapId = 'esri-hybrid' | 'satellite' | 'bc-gov-topo' | 'osm' | 'offline-neutral';

export interface WebMapBasemapOption {
  id: WebMapBasemapId;
  label: string;
  online: boolean;
  darkTheme: boolean;
  attribution: string;
  baseTiles?: string[];
  referenceTiles?: string[];
  maxZoom?: number;
}

export const DEFAULT_WEB_MAP_BASEMAP: WebMapBasemapId = 'esri-hybrid';

export const WEB_MAP_BASEMAPS: readonly WebMapBasemapOption[] = Object.freeze([
  Object.freeze({
    id: 'esri-hybrid',
    label: 'Esri Hybrid',
    online: true,
    darkTheme: true,
    attribution: 'Esri, Maxar, Earthstar Geographics, GIS User Community',
    baseTiles: ['https://server.arcgisonline.com/ArcGIS/rest/services/World_Imagery/MapServer/tile/{z}/{y}/{x}'],
    referenceTiles: [
      'https://server.arcgisonline.com/ArcGIS/rest/services/Reference/World_Boundaries_and_Places/MapServer/tile/{z}/{y}/{x}',
    ],
    maxZoom: 18,
  }),
  Object.freeze({
    id: 'satellite',
    label: 'Satellite',
    online: true,
    darkTheme: true,
    attribution: 'Esri, Maxar, Earthstar Geographics, GIS User Community',
    baseTiles: ['https://server.arcgisonline.com/ArcGIS/rest/services/World_Imagery/MapServer/tile/{z}/{y}/{x}'],
    maxZoom: 18,
  }),
  Object.freeze({
    id: 'bc-gov-topo',
    label: 'BC Gov Topo',
    online: true,
    darkTheme: false,
    attribution: 'Government of British Columbia, DataBC',
    baseTiles: ['/maps/bc-proxy/basemap/{z}/{y}/{x}'],
    maxZoom: 17,
  }),
  Object.freeze({
    id: 'osm',
    label: 'OpenStreetMap',
    online: true,
    darkTheme: false,
    attribution: 'OpenStreetMap contributors',
    baseTiles: ['https://tile.openstreetmap.org/{z}/{x}/{y}.png'],
    maxZoom: 19,
  }),
  Object.freeze({
    id: 'offline-neutral',
    label: 'Offline Neutral',
    online: false,
    darkTheme: false,
    attribution: 'BC Ministry of Forests BEC v13',
  }),
]);

function getWebMapBasemap(id?: WebMapBasemapId | null): WebMapBasemapOption {
  return WEB_MAP_BASEMAPS.find((b) => b.id === id) ?? WEB_MAP_BASEMAPS[0];
}

export function buildBECZoneFillMatch(): ExpressionSpecification {
  return buildBECZoneMatchExpression('#64748b');
}

export function buildPlotsGeoJSON(points: readonly BECMasterMapPoint[]): GeoJSON.FeatureCollection<GeoJSON.Point> {
  return {
    type: 'FeatureCollection',
    features: points
      .filter((pt) => Number.isFinite(pt.lon) && Number.isFinite(pt.lat))
      .map((pt) => ({
        type: 'Feature',
        geometry: {
          type: 'Point',
          coordinates: [pt.lon, pt.lat],
        },
        properties: {
          plotNumber: pt.plotNumber,
          zone: pt.zone,
          subZone: pt.subZone,
          siteSeries: pt.siteSeries,
          projectId: pt.projectId,
          region: pt.region,
        },
      })),
  };
}

export function buildBBoxGeoJSON(bbox: BECMasterBoundingBox | null): GeoJSON.FeatureCollection<GeoJSON.Polygon> {
  if (!bbox) {
    return { type: 'FeatureCollection', features: [] };
  }
  const { nwLat, nwLon, seLat, seLon } = bbox;
  return {
    type: 'FeatureCollection',
    features: [
      {
        type: 'Feature',
        geometry: {
          type: 'Polygon',
          coordinates: [
            [
              [nwLon, nwLat],
              [seLon, nwLat],
              [seLon, seLat],
              [nwLon, seLat],
              [nwLon, nwLat],
            ],
          ],
        },
        properties: {},
      },
    ],
  };
}

export const BC_DEFAULT_BOUNDS: [[number, number], [number, number]] = [
  [-139.06, 48.3],
  [-114.03, 60.0],
];

export function computePointsBounds(points: readonly BECMasterMapPoint[]): [[number, number], [number, number]] | null {
  const bcPts: BECMasterMapPoint[] = [];
  const naPts: BECMasterMapPoint[] = [];

  for (const pt of points) {
    if (!Number.isFinite(pt.lon) || !Number.isFinite(pt.lat)) continue;
    if (pt.lat >= 47 && pt.lat <= 61 && pt.lon >= -140 && pt.lon <= -113) bcPts.push(pt);
    if (pt.lat >= 40 && pt.lat <= 85 && pt.lon >= -170 && pt.lon <= -100) naPts.push(pt);
  }

  const target = bcPts.length > 0 ? bcPts : naPts;
  if (target.length === 0) return null;

  let minLon = Infinity;
  let maxLon = -Infinity;
  let minLat = Infinity;
  let maxLat = -Infinity;
  for (const pt of target) {
    if (pt.lon < minLon) minLon = pt.lon;
    if (pt.lon > maxLon) maxLon = pt.lon;
    if (pt.lat < minLat) minLat = pt.lat;
    if (pt.lat > maxLat) maxLat = pt.lat;
  }

  if (Math.abs(maxLon - minLon) < 0.01 && Math.abs(maxLat - minLat) < 0.01) {
    return [
      [minLon - 0.15, minLat - 0.1],
      [maxLon + 0.15, maxLat + 0.1],
    ];
  }
  return [
    [minLon, minLat],
    [maxLon, maxLat],
  ];
}

export function buildWebExplorerMapStyle(opts: {
  basemap: WebMapBasemapId;
  showBgcOverlay: boolean;
  bgcOpacity?: number;
  pmtilesBaseUrl?: string;
  manifest?: PMTilesManifest | null;
  forceNoPmtiles?: boolean;
  preferLocalPmtiles?: boolean;
  forceLiveBgcFallback?: boolean;
  liveBgcTileUrl?: string;
}): StyleSpecification {
  const baseOpt = getWebMapBasemap(opts.basemap);
  const bgcArchive = opts.manifest?.archives?.['bc-bgc-v13.pmtiles'];
  const usePmtiles =
    !opts.forceNoPmtiles &&
    (opts.preferLocalPmtiles === true || (opts.forceLiveBgcFallback === true && bgcArchive?.available !== false));
  const useLiveBgc = !usePmtiles && !opts.forceLiveBgcFallback;
  const bgcAvailable = usePmtiles || useLiveBgc;
  const bgcMaxZoom = bgcArchive?.maxZoom && bgcArchive.maxZoom > 0 ? bgcArchive.maxZoom : 8;
  const bgcOpacity = Math.max(0, Math.min(1, opts.bgcOpacity ?? 0.38));

  const sources: Record<string, SourceSpecification> = {};

  if (baseOpt.online && baseOpt.baseTiles && baseOpt.baseTiles.length > 0) {
    sources.web_basemap_base = {
      type: 'raster',
      tiles: baseOpt.baseTiles,
      tileSize: 256,
      ...(baseOpt.maxZoom ? { maxzoom: baseOpt.maxZoom } : {}),
      attribution: baseOpt.attribution,
    };
  }
  if (baseOpt.online && baseOpt.referenceTiles && baseOpt.referenceTiles.length > 0) {
    sources.web_basemap_ref = {
      type: 'raster',
      tiles: baseOpt.referenceTiles,
      tileSize: 256,
      ...(baseOpt.maxZoom ? { maxzoom: baseOpt.maxZoom } : {}),
      attribution: baseOpt.attribution,
    };
  }

  let bgcSourceId = 'bc_bgc_live';
  let bgcSourceLayer = WEB_LIVE_BGC_VECTOR_LAYER;
  if (usePmtiles) {
    bgcSourceId = 'bc_bgc_pmtiles';
    bgcSourceLayer = 'bgc';
    sources.bc_bgc_pmtiles = {
      type: 'vector',
      url: resolvePMTilesArchiveUrl('bc-bgc-v13.pmtiles', opts.pmtilesBaseUrl, undefined, true),
      minzoom: 3,
      maxzoom: bgcMaxZoom,
      attribution: 'BC Ministry of Forests BEC v13',
    };
  } else if (useLiveBgc) {
    sources.bc_bgc_live = {
      type: 'vector',
      tiles: [opts.liveBgcTileUrl?.trim() || WEB_LIVE_BGC_TILE_URL],
      bounds: WEB_BC_TILE_BOUNDS,
      minzoom: 5,
      maxzoom: 17,
      attribution: 'BC Ministry of Forests BEC v13',
    };
  }

  const layers: LayerSpecification[] = [
    {
      id: 'web-map-bg',
      type: 'background',
      paint: {
        'background-color': baseOpt.darkTheme ? '#002244' : '#F2F2F2',
      },
    },
  ];

  if (sources.web_basemap_base) {
    layers.push({
      id: 'web-basemap-base-layer',
      type: 'raster',
      source: 'web_basemap_base',
      paint: { 'raster-opacity': 1 },
    });
  }

  if (bgcAvailable) {
    layers.push(
      {
        id: 'bgc-zones-fill',
        type: 'fill',
        source: bgcSourceId,
        'source-layer': bgcSourceLayer,
        layout: { visibility: opts.showBgcOverlay ? 'visible' : 'none' },
        paint: {
          'fill-color': buildBECZoneFillMatch(),
          'fill-opacity': bgcOpacity,
        },
      },
      {
        id: 'bgc-subzone-outline',
        type: 'line',
        source: bgcSourceId,
        'source-layer': bgcSourceLayer,
        layout: { visibility: opts.showBgcOverlay ? 'visible' : 'none' },
        paint: {
          'line-color': baseOpt.darkTheme ? '#D8D8D8' : '#003366',
          'line-width': ['interpolate', ['linear'], ['zoom'], 4, 0.4, 9, 1.15],
          'line-opacity': Math.min(0.85, bgcOpacity + 0.25),
        },
      }
    );
  }

  if (sources.web_basemap_ref) {
    layers.push({
      id: 'web-basemap-ref-layer',
      type: 'raster',
      source: 'web_basemap_ref',
      paint: { 'raster-opacity': 0.9 },
    });
  }

  return {
    version: 8,
    name: `VPro BECMaster Explorer (${baseOpt.label})`,
    sources,
    layers,
  };
}
