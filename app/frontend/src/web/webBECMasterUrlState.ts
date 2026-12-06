import type {
  BECMasterBoundingBox,
  BECMasterFilterRequest,
  BECMasterFilterState,
  BECMasterLonLat,
  WebExplorerTabId,
  WebExplorerUrlState,
} from './webBECMasterTypes';

const VALID_EXPLORER_TABS: ReadonlySet<WebExplorerTabId> = new Set(['map', 'datasheet', 'reports', 'analysis']);
const MAX_URL_POLYGON_CHARS = 1200;
const COORD_EPS = 1e-12;

export function createEmptyBECMasterFilterState(): BECMasterFilterState {
  return {
    mode: 'all',
    regions: [],
    projectIds: [],
    publicationIds: [],
    nwLat: '',
    nwLon: '',
    seLat: '',
    seLon: '',
    polygons: [],
    zones: [],
    subzones: [],
    minYear: '',
    maxYear: '',
    successionalStatuses: [],
    structuralStages: [],
    inPublicationsOnly: false,
    sitePlotQualities: [],
    vegPlotQualities: [],
    soilPlotQualities: [],
    locationAccuracy: '',
  };
}

function roundCoord(val: number): number {
  return Math.round(val * 100000) / 100000;
}

function normalizeWestLongitude(lon: number): number {
  if (lon > 100 && lon <= 180) {
    return -lon;
  }
  return lon;
}

export function normalizeBoundingBox(a: [number, number], b: [number, number]): BECMasterBoundingBox {
  const lonA = normalizeWestLongitude(a[0]);
  const lonB = normalizeWestLongitude(b[0]);
  const latA = a[1];
  const latB = b[1];
  return {
    nwLat: roundCoord(Math.max(latA, latB)),
    nwLon: roundCoord(Math.min(lonA, lonB)),
    seLat: roundCoord(Math.min(latA, latB)),
    seLon: roundCoord(Math.max(lonA, lonB)),
  };
}

function parseFiniteNumber(raw: string): number | undefined {
  const trimmed = raw.trim();
  if (!trimmed) return undefined;
  const n = Number(trimmed);
  return Number.isFinite(n) ? n : undefined;
}

function parseYearInt(raw: string): number | undefined {
  const n = parseFiniteNumber(raw);
  if (n === undefined) return undefined;
  const intVal = Math.trunc(n);
  return intVal >= 1900 && intVal <= 2100 ? intVal : undefined;
}

export function parseBoundingBoxFromState(
  state: Pick<BECMasterFilterState, 'nwLat' | 'nwLon' | 'seLat' | 'seLon'>
): BECMasterBoundingBox | null {
  const nwLat = parseFiniteNumber(state.nwLat);
  const nwLon = parseFiniteNumber(state.nwLon);
  const seLat = parseFiniteNumber(state.seLat);
  const seLon = parseFiniteNumber(state.seLon);
  if (nwLat === undefined || nwLon === undefined || seLat === undefined || seLon === undefined) {
    return null;
  }
  return normalizeBoundingBox([nwLon, nwLat], [seLon, seLat]);
}

function sameLonLat(a: BECMasterLonLat, b: BECMasterLonLat): boolean {
  return Math.abs(a[0] - b[0]) <= COORD_EPS && Math.abs(a[1] - b[1]) <= COORD_EPS;
}

export function sanitizePolygonRings(
  polygons: ReadonlyArray<ReadonlyArray<BECMasterLonLat>> | null | undefined
): BECMasterLonLat[][] {
  if (!Array.isArray(polygons) || polygons.length === 0) return [];
  const cleaned: BECMasterLonLat[][] = [];
  for (const ring of polygons) {
    if (!Array.isArray(ring) || ring.length < 3) continue;
    const open: BECMasterLonLat[] = [];
    for (const pt of ring) {
      if (!Array.isArray(pt) || pt.length < 2) continue;
      const lon = Number(pt[0]);
      const lat = Number(pt[1]);
      if (!Number.isFinite(lon) || !Number.isFinite(lat)) continue;
      if (lon < -180 || lon > 180 || lat < -90 || lat > 90) continue;
      const norm: BECMasterLonLat = [lon === 0 ? 0 : lon, lat === 0 ? 0 : lat];
      if (open.length === 0 || !sameLonLat(open[open.length - 1], norm)) {
        open.push(norm);
      }
    }
    while (open.length > 1 && sameLonLat(open[0], open[open.length - 1])) {
      open.pop();
    }
    const distinct = new Set(open.map(([lon, lat]) => `${lon},${lat}`));
    if (open.length < 3 || distinct.size < 3) continue;
    cleaned.push([...open, [open[0][0], open[0][1]]]);
  }
  return cleaned;
}

function encodePolygonsForUrl(
  polygons: ReadonlyArray<ReadonlyArray<BECMasterLonLat>> | null | undefined
): string | null {
  const cleaned = sanitizePolygonRings(polygons);
  if (cleaned.length === 0) return null;
  const serialized = cleaned
    .map((ring) =>
      ring
        .slice(0, -1)
        .map(([lon, lat]) => `${roundCoord(lon)},${roundCoord(lat)}`)
        .join(';')
    )
    .join('|');
  if (!serialized || serialized.length > MAX_URL_POLYGON_CHARS) return null;
  return serialized;
}

function decodePolygonsFromUrl(raw: string | null | undefined): BECMasterLonLat[][] {
  if (!raw || !raw.trim()) return [];
  const rings: BECMasterLonLat[][] = [];
  for (const rawRing of raw.split('|')) {
    const trimmedRing = rawRing.trim();
    if (!trimmedRing) continue;
    const coords: BECMasterLonLat[] = [];
    for (const pair of trimmedRing.split(';')) {
      const parts = pair.split(',');
      if (parts.length !== 2) continue;
      const lon = Number(parts[0].trim());
      const lat = Number(parts[1].trim());
      if (Number.isFinite(lon) && Number.isFinite(lat)) {
        coords.push([roundCoord(lon), roundCoord(lat)]);
      }
    }
    if (coords.length >= 3) rings.push(coords);
  }
  return sanitizePolygonRings(rings);
}

export function buildFilterRequestFromState(state: BECMasterFilterState): BECMasterFilterRequest {
  const req: BECMasterFilterRequest = {
    mode: state.mode,
  };

  if (state.mode === 'region' && state.regions.length > 0) {
    req.regions = [...state.regions];
  } else if (state.mode === 'project') {
    if (state.projectIds.length > 0) req.projectIds = [...state.projectIds];
    if (state.publicationIds.length > 0) req.publicationIds = [...state.publicationIds];
  } else if (state.mode === 'bbox') {
    const bbox = parseBoundingBoxFromState(state);
    if (bbox) {
      req.nwLat = bbox.nwLat;
      req.nwLon = bbox.nwLon;
      req.seLat = bbox.seLat;
      req.seLon = bbox.seLon;
    }
  } else if (state.mode === 'polygon') {
    const validPolygons = sanitizePolygonRings(state.polygons);
    if (validPolygons.length > 0) {
      req.polygons = validPolygons;
    }
  }

  if (state.zones.length > 0) req.zones = [...state.zones];
  if (state.subzones.length > 0) req.subzones = [...state.subzones];

  const minYear = parseYearInt(state.minYear);
  const maxYear = parseYearInt(state.maxYear);
  if (minYear !== undefined) req.minYear = minYear;
  if (maxYear !== undefined) req.maxYear = maxYear;

  if (state.successionalStatuses.length > 0) req.successionalStatuses = [...state.successionalStatuses];
  if (state.structuralStages.length > 0) req.structuralStages = [...state.structuralStages];
  if (state.inPublicationsOnly) req.inPublicationsOnly = true;
  if (state.sitePlotQualities.length > 0) req.sitePlotQualities = [...state.sitePlotQualities];
  if (state.vegPlotQualities.length > 0) req.vegPlotQualities = [...state.vegPlotQualities];
  if (state.soilPlotQualities.length > 0) req.soilPlotQualities = [...state.soilPlotQualities];
  if (state.locationAccuracy.trim()) req.locationAccuracy = state.locationAccuracy.trim();

  return req;
}

export function computeAvailableSubzones(
  subzonesByZone: Record<string, string[]> | null | undefined,
  selectedZones: readonly string[]
): string[] {
  if (!subzonesByZone) return [];
  const zoneKeys =
    selectedZones.length > 0
      ? selectedZones.filter((z) => Object.hasOwn(subzonesByZone, z))
      : Object.keys(subzonesByZone);
  const set = new Set<string>();
  for (const z of zoneKeys) {
    for (const sz of subzonesByZone[z] ?? []) {
      if (sz) set.add(sz);
    }
  }
  return [...set].sort((a, b) => a.localeCompare(b));
}

export function pruneSelectedSubzones(
  selectedSubzones: readonly string[],
  availableSubzones: readonly string[]
): string[] {
  if (selectedSubzones.length === 0) return [];
  const allowed = new Set(availableSubzones);
  return selectedSubzones.filter((sz) => allowed.has(sz));
}

export function countActiveFilters(state: BECMasterFilterState): number {
  let count = 0;
  if (state.mode === 'region' && state.regions.length > 0) count += 1;
  if (state.mode === 'project' && (state.projectIds.length > 0 || state.publicationIds.length > 0)) count += 1;
  if (state.mode === 'bbox' && parseBoundingBoxFromState(state) !== null) count += 1;
  if (state.mode === 'polygon' && sanitizePolygonRings(state.polygons).length > 0) count += 1;
  if (state.zones.length > 0) count += 1;
  if (state.subzones.length > 0) count += 1;
  if (parseYearInt(state.minYear) !== undefined || parseYearInt(state.maxYear) !== undefined) count += 1;
  if (state.successionalStatuses.length > 0) count += 1;
  if (state.structuralStages.length > 0) count += 1;
  if (state.inPublicationsOnly) count += 1;
  if (state.sitePlotQualities.length > 0) count += 1;
  if (state.vegPlotQualities.length > 0) count += 1;
  if (state.soilPlotQualities.length > 0) count += 1;
  if (state.locationAccuracy.trim().length > 0) count += 1;
  return count;
}

export function hasActiveFilterSelections(state: BECMasterFilterState): boolean {
  return countActiveFilters(state) > 0;
}

export function formatByteSize(bytes: number): string {
  if (!Number.isFinite(bytes) || bytes < 0) return '0 B';
  if (bytes < 1024) return `${Math.round(bytes)} B`;
  const kb = bytes / 1024;
  if (kb < 1024) return `${kb.toFixed(1)} KB`;
  const mb = kb / 1024;
  if (mb < 1024) return `${mb.toFixed(2)} MB`;
  return `${(mb / 1024).toFixed(2)} GB`;
}

function splitCsvParam(raw: string | null): string[] {
  if (!raw) return [];
  return raw
    .split(',')
    .map((s) => s.trim())
    .filter((s) => s.length > 0);
}

export function parseExplorerUrlState(search: string): WebExplorerUrlState {
  const params = new URLSearchParams(search.startsWith('?') ? search.slice(1) : search);
  const pick = (key: string): string | undefined => {
    const v = params.get(key)?.trim();
    return v ? v : undefined;
  };
  const rawTab = pick('tab') ?? pick('view');
  let tab: WebExplorerTabId | undefined;
  if (rawTab && VALID_EXPLORER_TABS.has(rawTab as WebExplorerTabId)) {
    tab = rawTab as WebExplorerTabId;
  }

  const filter: Partial<BECMasterFilterState> = {};
  const rawMode = pick('mode');
  if (
    rawMode === 'all' ||
    rawMode === 'region' ||
    rawMode === 'project' ||
    rawMode === 'bbox' ||
    rawMode === 'polygon'
  ) {
    filter.mode = rawMode;
  }

  const regions = splitCsvParam(params.get('regions'));
  if (regions.length > 0) {
    filter.regions = regions;
    if (!filter.mode) filter.mode = 'region';
  }
  const projectIds = splitCsvParam(params.get('projects'));
  if (projectIds.length > 0) {
    filter.projectIds = projectIds;
    if (!filter.mode) filter.mode = 'project';
  }
  const publicationIds = splitCsvParam(params.get('pubs'));
  if (publicationIds.length > 0) {
    filter.publicationIds = publicationIds;
    if (!filter.mode) filter.mode = 'project';
  }
  const rawBBox = pick('bbox');
  if (rawBBox) {
    const parts = rawBBox.split(',').map((p) => Number(p.trim()));
    if (parts.length === 4 && parts.every((n) => Number.isFinite(n))) {
      const norm = normalizeBoundingBox([parts[1], parts[0]], [parts[3], parts[2]]);
      filter.nwLat = String(norm.nwLat);
      filter.nwLon = String(norm.nwLon);
      filter.seLat = String(norm.seLat);
      filter.seLon = String(norm.seLon);
      if (!filter.mode) filter.mode = 'bbox';
    }
  }
  const rawPolys = pick('polys') ?? pick('poly');
  if (rawPolys) {
    const decoded = decodePolygonsFromUrl(rawPolys);
    if (decoded.length > 0) {
      filter.polygons = decoded;
      if (!filter.mode) filter.mode = 'polygon';
    }
  }

  const zones = splitCsvParam(params.get('zones'));
  if (zones.length > 0) filter.zones = zones;
  const subzones = splitCsvParam(params.get('subzones'));
  if (subzones.length > 0) filter.subzones = subzones;
  const minYear = pick('minYear');
  if (minYear && parseYearInt(minYear) !== undefined) filter.minYear = minYear;
  const maxYear = pick('maxYear');
  if (maxYear && parseYearInt(maxYear) !== undefined) filter.maxYear = maxYear;
  const succ = splitCsvParam(params.get('succ'));
  if (succ.length > 0) filter.successionalStatuses = succ;
  const stage = splitCsvParam(params.get('stage'));
  if (stage.length > 0) filter.structuralStages = stage;
  if (params.get('pubOnly') === '1' || params.get('pubOnly') === 'true') {
    filter.inPublicationsOnly = true;
  }
  const siteQ = splitCsvParam(params.get('siteQ'));
  if (siteQ.length > 0) filter.sitePlotQualities = siteQ;
  const vegQ = splitCsvParam(params.get('vegQ'));
  if (vegQ.length > 0) filter.vegPlotQualities = vegQ;
  const soilQ = splitCsvParam(params.get('soilQ'));
  if (soilQ.length > 0) filter.soilPlotQualities = soilQ;
  const acc = pick('acc');
  if (acc) filter.locationAccuracy = acc;

  return {
    tab,
    dataset: pick('dataset'),
    su: pick('su'),
    hierarchy: pick('hierarchy'),
    plot: pick('plot'),
    filter: Object.keys(filter).length > 0 ? filter : undefined,
  };
}

export function formatExplorerUrlQuery(state: WebExplorerUrlState): string {
  const params = new URLSearchParams();
  if (state.dataset?.trim()) params.set('dataset', state.dataset.trim());
  if (state.su?.trim() && state.su.trim() !== 'None') params.set('su', state.su.trim());
  if (state.hierarchy?.trim() && state.hierarchy.trim() !== 'None') params.set('hierarchy', state.hierarchy.trim());
  if (state.tab && state.tab !== 'map') params.set('tab', state.tab);
  if (state.plot?.trim()) params.set('plot', state.plot.trim());

  const f = state.filter;
  if (f) {
    if (f.mode === 'polygon') {
      const encodedPolys = encodePolygonsForUrl(f.polygons);
      if (encodedPolys) {
        params.set('mode', 'polygon');
        params.set('polys', encodedPolys);
      }
    } else if (f.mode && f.mode !== 'all') {
      params.set('mode', f.mode);
    }
    if (f.mode === 'region' && f.regions && f.regions.length > 0) {
      params.set('regions', f.regions.join(','));
    }
    if (f.mode === 'project' && f.projectIds && f.projectIds.length > 0) {
      params.set('projects', f.projectIds.join(','));
    }
    if (f.mode === 'project' && f.publicationIds && f.publicationIds.length > 0) {
      params.set('pubs', f.publicationIds.join(','));
    }
    if (f.mode === 'bbox' && f.nwLat && f.nwLon && f.seLat && f.seLon) {
      const bbox = parseBoundingBoxFromState({
        nwLat: f.nwLat,
        nwLon: f.nwLon,
        seLat: f.seLat,
        seLon: f.seLon,
      });
      if (bbox) {
        params.set('bbox', `${bbox.nwLat},${bbox.nwLon},${bbox.seLat},${bbox.seLon}`);
      }
    }
    if (f.zones && f.zones.length > 0) params.set('zones', f.zones.join(','));
    if (f.subzones && f.subzones.length > 0) params.set('subzones', f.subzones.join(','));
    if (f.minYear && parseYearInt(f.minYear) !== undefined) params.set('minYear', String(parseYearInt(f.minYear)));
    if (f.maxYear && parseYearInt(f.maxYear) !== undefined) params.set('maxYear', String(parseYearInt(f.maxYear)));
    if (f.successionalStatuses && f.successionalStatuses.length > 0) {
      params.set('succ', f.successionalStatuses.join(','));
    }
    if (f.structuralStages && f.structuralStages.length > 0) {
      params.set('stage', f.structuralStages.join(','));
    }
    if (f.inPublicationsOnly) params.set('pubOnly', '1');
    if (f.sitePlotQualities && f.sitePlotQualities.length > 0) params.set('siteQ', f.sitePlotQualities.join(','));
    if (f.vegPlotQualities && f.vegPlotQualities.length > 0) params.set('vegQ', f.vegPlotQualities.join(','));
    if (f.soilPlotQualities && f.soilPlotQualities.length > 0) params.set('soilQ', f.soilPlotQualities.join(','));
    if (f.locationAccuracy?.trim()) params.set('acc', f.locationAccuracy.trim());
  }

  const encoded = params.toString();
  return encoded ? `?${encoded}` : '';
}

export function syncExplorerUrlState(
  state: WebExplorerUrlState,
  win?: {
    location?: { pathname?: string; search?: string; hash?: string };
    history?: { replaceState?: (data: unknown, unused: string, url?: string | URL | null) => void };
  }
): string {
  const targetWin = win ?? (typeof globalThis.window !== 'undefined' ? globalThis.window : undefined);
  const nextSearch = formatExplorerUrlQuery(state);
  if (!targetWin?.location || typeof targetWin.history?.replaceState !== 'function') {
    return nextSearch;
  }
  const pathname = targetWin.location.pathname || '/';
  const hash = targetWin.location.hash || '';
  const currentSearch = targetWin.location.search || '';
  if (currentSearch === nextSearch) {
    return `${pathname}${nextSearch}${hash}`;
  }
  const nextUrl = `${pathname}${nextSearch}${hash}`;
  try {
    targetWin.history.replaceState(null, '', nextUrl);
  } catch {
    // Ignore history restrictions in sandboxed environments.
  }
  return nextUrl;
}
