/**
 * Pure spherical geodesic geometry metrics, axis-aligned rectangle detection,
 * and fast OR-union point-in-multi-polygon matching for VPro's map drawing suite.
 */

export type LonLat = [number, number];

export interface RectangleBBox {
  nwLat: number;
  nwLon: number;
  seLat: number;
  seLon: number;
}

export interface PointWithCoords {
  lat: number;
  lon: number;
}

export interface RingBounds {
  minLon: number;
  maxLon: number;
  minLat: number;
  maxLat: number;
}

export interface PreparedPolygonRing {
  ring: LonLat[];
  bounds: RingBounds;
}

export interface CircleMetrics {
  center: LonLat;
  radiusMeters: number;
  isCircleLike: boolean;
}

export interface PointMatchResult<T extends PointWithCoords> {
  matched: T[];
  matchedIndices: number[];
  count: number;
}

/** IUGG mean Earth radius in meters (GRS80 / WGS84). */
export const EARTH_RADIUS_METERS = 6_371_008.8;

const DEG_TO_RAD = Math.PI / 180;
const COORD_EPS = 1e-12;
const EDGE_EPS = 1e-11;

function isValidLonLat(coord: unknown): coord is LonLat {
  if (!Array.isArray(coord) || coord.length < 2) return false;
  const lon = Number(coord[0]);
  const lat = Number(coord[1]);
  return Number.isFinite(lon) && Number.isFinite(lat) && lon >= -180 && lon <= 180 && lat >= -90 && lat <= 90;
}

function sameCoord(a: LonLat, b: LonLat, eps = COORD_EPS): boolean {
  return Math.abs(a[0] - b[0]) <= eps && Math.abs(a[1] - b[1]) <= eps;
}

/** Removes invalid or consecutive duplicate vertices and strips a trailing closing vertex. */
export function stripClosingVertex(ring: ReadonlyArray<LonLat> | null | undefined): LonLat[] {
  if (!Array.isArray(ring) || ring.length === 0) return [];
  const open: LonLat[] = [];
  for (const raw of ring) {
    if (!isValidLonLat(raw)) continue;
    const pt: LonLat = [Number(raw[0]), Number(raw[1])];
    if (open.length === 0 || !sameCoord(open[open.length - 1], pt)) open.push(pt);
  }
  while (open.length > 1 && sameCoord(open[0], open[open.length - 1])) open.pop();
  return open;
}

/** Normalizes coordinates into a closed polygon ring; returns `[]` if `< 3` distinct vertices. */
export function normalizePolygonRing(ring: ReadonlyArray<LonLat> | null | undefined): LonLat[] {
  const open = stripClosingVertex(ring);
  return open.length < 3 ? [] : [...open, [open[0][0], open[0][1]]];
}

/** Computes tight longitude/latitude bounds for a coordinate sequence. */
export function computeRingBounds(coords: ReadonlyArray<LonLat>): RingBounds | null {
  let minLon = Infinity;
  let maxLon = -Infinity;
  let minLat = Infinity;
  let maxLat = -Infinity;
  for (const raw of coords) {
    if (!isValidLonLat(raw)) continue;
    const lon = Number(raw[0]);
    const lat = Number(raw[1]);
    if (lon < minLon) minLon = lon;
    if (lon > maxLon) maxLon = lon;
    if (lat < minLat) minLat = lat;
    if (lat > maxLat) maxLat = lat;
  }
  return minLon <= maxLon ? { minLon, maxLon, minLat, maxLat } : null;
}

/** Great-circle Haversine distance between two WGS84 `[lon, lat]` points in meters. */
export function computeHaversineMeters(a: LonLat, b: LonLat): number {
  if (!isValidLonLat(a) || !isValidLonLat(b)) return 0;
  const lat1 = a[1] * DEG_TO_RAD;
  const lat2 = b[1] * DEG_TO_RAD;
  const sinDLat = Math.sin(((b[1] - a[1]) * DEG_TO_RAD) / 2);
  const sinDLon = Math.sin(((b[0] - a[0]) * DEG_TO_RAD) / 2);
  const h = sinDLat * sinDLat + Math.cos(lat1) * Math.cos(lat2) * sinDLon * sinDLon;
  return EARTH_RADIUS_METERS * 2 * Math.atan2(Math.sqrt(Math.min(1, h)), Math.sqrt(Math.max(0, 1 - h)));
}

/** Total geodesic distance along an open polyline in meters. */
export function computePathDistanceMeters(coords: ReadonlyArray<LonLat> | null | undefined): number {
  if (!Array.isArray(coords) || coords.length < 2) return 0;
  let total = 0;
  let prev: LonLat | null = null;
  for (const raw of coords) {
    if (!isValidLonLat(raw)) continue;
    const cur: LonLat = [Number(raw[0]), Number(raw[1])];
    if (prev !== null) total += computeHaversineMeters(prev, cur);
    prev = cur;
  }
  return total;
}

/** Total geodesic perimeter around a polygon ring in meters. */
export function computeRingPerimeterMeters(ring: ReadonlyArray<LonLat> | null | undefined): number {
  const closed = normalizePolygonRing(ring);
  return closed.length < 4 ? 0 : computePathDistanceMeters(closed);
}

/** Spherical polygon area in square meters (Chamberlain-Duquette spherical excess integral). */
export function computeRingAreaSquareMeters(ring: ReadonlyArray<LonLat> | null | undefined): number {
  const closed = normalizePolygonRing(ring);
  if (closed.length < 4) return 0;
  let acc = 0;
  for (let i = 0; i < closed.length - 1; i++) {
    const p1 = closed[i];
    const p2 = closed[i + 1];
    let dLonDeg = p2[0] - p1[0];
    if (dLonDeg > 180) dLonDeg -= 360;
    else if (dLonDeg < -180) dLonDeg += 360;
    acc += dLonDeg * DEG_TO_RAD * (Math.sin(p1[1] * DEG_TO_RAD) + Math.sin(p2[1] * DEG_TO_RAD));
  }
  return Math.abs((acc * EARTH_RADIUS_METERS * EARTH_RADIUS_METERS) / 2);
}

/** Spherical area of a single polygon ring in square kilometers (`km²`). */
export function computeRingAreaKm2(ring: ReadonlyArray<LonLat> | null | undefined): number {
  return computeRingAreaSquareMeters(ring) / 1_000_000;
}

/** Summed spherical area across multiple polygon rings in square kilometers (`km²`). */
export function computeMultiPolygonAreaKm2(
  rings: ReadonlyArray<ReadonlyArray<LonLat>> | null | undefined,
): number {
  if (!Array.isArray(rings) || rings.length === 0) return 0;
  let total = 0;
  for (const ring of rings) total += computeRingAreaKm2(ring);
  return total;
}

/** Estimates circle center and mean geodesic radius (in meters) from a polygon ring. */
export function estimateCircleMetrics(ring: ReadonlyArray<LonLat> | null | undefined): CircleMetrics | null {
  const open = stripClosingVertex(ring);
  if (open.length < 3) return null;
  let sumLon = 0;
  let sumLat = 0;
  for (const [lon, lat] of open) {
    sumLon += lon;
    sumLat += lat;
  }
  const center: LonLat = [sumLon / open.length, sumLat / open.length];
  let sumR = 0;
  let minR = Infinity;
  let maxR = -Infinity;
  for (const pt of open) {
    const r = computeHaversineMeters(center, pt);
    sumR += r;
    if (r < minR) minR = r;
    if (r > maxR) maxR = r;
  }
  const radiusMeters = sumR / open.length;
  const spread = radiusMeters > 0 ? (maxR - minR) / radiusMeters : Infinity;
  return { center, radiusMeters, isCircleLike: open.length >= 16 && radiusMeters > 0 && spread <= 0.15 };
}

/** Estimates the mean geodesic radius of a circle polygon ring in meters. */
export function estimateCircleRadiusMeters(ring: ReadonlyArray<LonLat> | null | undefined): number {
  return estimateCircleMetrics(ring)?.radiusMeters ?? 0;
}

/** Formats an area in `km²` cleanly as hectares (`ha`) below `1 km²` or `km²` at/above `1 km²`. */
export function formatArea(areaKm2: number | null | undefined): string {
  if (typeof areaKm2 !== 'number' || !Number.isFinite(areaKm2) || areaKm2 <= 0) return '';
  if (areaKm2 < 1) {
    const ha = areaKm2 * 100;
    return ha < 10 ? `${ha.toFixed(2)} ha` : `${ha.toFixed(1)} ha`;
  }
  if (areaKm2 < 100) return `${areaKm2.toFixed(2)} km²`;
  if (areaKm2 < 1000) return `${areaKm2.toFixed(1)} km²`;
  return `${Math.round(areaKm2).toLocaleString('en-US')} km²`;
}

/** Formats a geodesic distance in meters cleanly as `m` (< 1 km) or `km`. */
export function formatDistance(meters: number | null | undefined): string {
  if (typeof meters !== 'number' || !Number.isFinite(meters) || meters <= 0) return '';
  if (meters < 1000) return `${Math.round(meters)} m`;
  const km = meters / 1000;
  return km < 100 ? `${km.toFixed(2)} km` : `${km.toFixed(1)} km`;
}

/**
 * Detects whether a polygon ring is an exact axis-aligned rectangle (EPSG:4326)
 * and returns its `{ nwLat, nwLon, seLat, seLon }` bounding box, or `null` otherwise.
 */
export function extractRectangleBBox(
  ring: ReadonlyArray<LonLat> | null | undefined,
  toleranceDeg = 1e-5,
): RectangleBBox | null {
  const open = stripClosingVertex(ring);
  if (open.length !== 4) return null;
  const bounds = computeRingBounds(open);
  if (!bounds) return null;
  const { minLon, maxLon, minLat, maxLat } = bounds;
  if (maxLon - minLon <= toleranceDeg || maxLat - minLat <= toleranceDeg) return null;

  let cornerMask = 0;
  for (let i = 0; i < 4; i++) {
    const [lon, lat] = open[i];
    const atWest = Math.abs(lon - minLon) <= toleranceDeg;
    const atEast = Math.abs(lon - maxLon) <= toleranceDeg;
    const atSouth = Math.abs(lat - minLat) <= toleranceDeg;
    const atNorth = Math.abs(lat - maxLat) <= toleranceDeg;
    if (!(atWest || atEast) || !(atSouth || atNorth)) return null;
    cornerMask |= 1 << ((atEast ? 1 : 0) | (atNorth ? 2 : 0));

    const next = open[(i + 1) % 4];
    if (Math.abs(lon - next[0]) > toleranceDeg && Math.abs(lat - next[1]) > toleranceDeg) return null;
  }
  return cornerMask === 0b1111 ? { nwLat: maxLat, nwLon: minLon, seLat: minLat, seLon: maxLon } : null;
}

/** Converts a `{ nwLat, nwLon, seLat, seLon }` bounding box into a closed 5-vertex GeoJSON ring. */
export function bboxToPolygonRing(bbox: RectangleBBox | null | undefined): LonLat[] {
  if (!bbox) return [];
  const { nwLat, nwLon, seLat, seLon } = bbox;
  if (![nwLat, nwLon, seLat, seLon].every(Number.isFinite)) return [];
  const north = Math.max(nwLat, seLat);
  const south = Math.min(nwLat, seLat);
  const west = Math.min(nwLon, seLon);
  const east = Math.max(nwLon, seLon);
  if (north <= south || east <= west || north > 90 || south < -90 || west < -180 || east > 180) {
    return [];
  }
  return [
    [west, north],
    [east, north],
    [east, south],
    [west, south],
    [west, north],
  ];
}

function pointOnSegment(lon: number, lat: number, ax: number, ay: number, bx: number, by: number): boolean {
  if (
    lon < Math.min(ax, bx) - EDGE_EPS ||
    lon > Math.max(ax, bx) + EDGE_EPS ||
    lat < Math.min(ay, by) - EDGE_EPS ||
    lat > Math.max(ay, by) + EDGE_EPS
  ) {
    return false;
  }
  const dx = bx - ax;
  const dy = by - ay;
  const lenSq = dx * dx + dy * dy;
  if (lenSq <= EDGE_EPS * EDGE_EPS) {
    return Math.abs(lon - ax) <= EDGE_EPS && Math.abs(lat - ay) <= EDGE_EPS;
  }
  return Math.abs((lon - ax) * dy - (lat - ay) * dx) <= EDGE_EPS * Math.sqrt(lenSq);
}

/** Ray-casting point-in-polygon (inclusive of edges and vertices) against one exterior ring. */
export function pointInPolygonRing(lon: number, lat: number, ring: ReadonlyArray<LonLat>): boolean {
  const n = ring.length;
  if (n < 3) return false;
  let inside = false;
  for (let i = 0, j = n - 1; i < n; j = i++) {
    const [xi, yi] = ring[i];
    const [xj, yj] = ring[j];
    if (pointOnSegment(lon, lat, xi, yi, xj, yj)) return true;
    if (yi > lat !== yj > lat && lon < ((xj - xi) * (lat - yi)) / (yj - yi) + xi) inside = !inside;
  }
  return inside;
}

/** Pre-normalizes polygon rings and attaches per-ring bounding boxes for fast bulk queries. */
export function preparePolygonRings(
  polygons: ReadonlyArray<ReadonlyArray<LonLat>> | null | undefined,
): PreparedPolygonRing[] {
  if (!Array.isArray(polygons) || polygons.length === 0) return [];
  const prepared: PreparedPolygonRing[] = [];
  for (const raw of polygons) {
    const ring = normalizePolygonRing(raw);
    if (ring.length < 4) continue;
    const bounds = computeRingBounds(ring);
    if (bounds) prepared.push({ ring, bounds });
  }
  return prepared;
}

function computeUnionBounds(prepared: readonly PreparedPolygonRing[]): RingBounds {
  let minLon = Infinity;
  let maxLon = -Infinity;
  let minLat = Infinity;
  let maxLat = -Infinity;
  for (let i = 0; i < prepared.length; i++) {
    const b = prepared[i].bounds;
    if (b.minLon < minLon) minLon = b.minLon;
    if (b.maxLon > maxLon) maxLon = b.maxLon;
    if (b.minLat < minLat) minLat = b.minLat;
    if (b.maxLat > maxLat) maxLat = b.maxLat;
  }
  return { minLon, maxLon, minLat, maxLat };
}

function pointMatchesUnion(
  lon: number,
  lat: number,
  union: RingBounds,
  prepared: readonly PreparedPolygonRing[],
): boolean {
  if (
    !Number.isFinite(lon) ||
    !Number.isFinite(lat) ||
    lon < union.minLon - EDGE_EPS ||
    lon > union.maxLon + EDGE_EPS ||
    lat < union.minLat - EDGE_EPS ||
    lat > union.maxLat + EDGE_EPS
  ) {
    return false;
  }
  for (let r = 0; r < prepared.length; r++) {
    const { ring, bounds } = prepared[r];
    if (
      lon >= bounds.minLon - EDGE_EPS &&
      lon <= bounds.maxLon + EDGE_EPS &&
      lat >= bounds.minLat - EDGE_EPS &&
      lat <= bounds.maxLat + EDGE_EPS &&
      pointInPolygonRing(lon, lat, ring)
    ) {
      return true;
    }
  }
  return false;
}

/**
 * Fast OR-union point-in-multi-polygon matcher with union and per-ring bbox pre-filters.
 * A point matches if it falls inside (or on the boundary of) ANY polygon ring (never XOR).
 */
export function matchPointsInPolygons<T extends PointWithCoords>(
  points: readonly T[],
  polygons: ReadonlyArray<ReadonlyArray<LonLat>> | null | undefined,
): PointMatchResult<T> {
  const prepared = preparePolygonRings(polygons);
  if (!Array.isArray(points) || points.length === 0 || prepared.length === 0) {
    return { matched: [], matchedIndices: [], count: 0 };
  }
  const union = computeUnionBounds(prepared);
  const matched: T[] = [];
  const matchedIndices: number[] = [];
  for (let i = 0; i < points.length; i++) {
    const pt = points[i];
    if (pointMatchesUnion(pt.lon, pt.lat, union, prepared)) {
      matched.push(pt);
      matchedIndices.push(i);
    }
  }
  return { matched, matchedIndices, count: matched.length };
}

/** Counts how many points fall inside ANY polygon ring using OR-union semantics. */
export function countPointsInPolygons(
  points: readonly PointWithCoords[],
  polygons: ReadonlyArray<ReadonlyArray<LonLat>> | null | undefined,
): number {
  const prepared = preparePolygonRings(polygons);
  if (!Array.isArray(points) || points.length === 0 || prepared.length === 0) return 0;
  const union = computeUnionBounds(prepared);
  let count = 0;
  for (let i = 0; i < points.length; i++) {
    if (pointMatchesUnion(points[i].lon, points[i].lat, union, prepared)) count++;
  }
  return count;
}
