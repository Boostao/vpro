// Pure TypeScript NAD83 (GRS80) Transverse Mercator projection (Krüger 6th-order series),
// matching app/internal/spatial/geodesy.go to sub-millimetre precision for Canadian/BC UTM zones.

const NAD83_SEMI_MAJOR = 6378137.0;
const NAD83_INV_FLATTENING = 298.257222101;
const NAD83_FLATTENING = 1.0 / NAD83_INV_FLATTENING;
const UTM_SCALE_FACTOR = 0.9996;
const UTM_FALSE_EASTING = 500000.0;
const UTM_FALSE_NORTHING = 0.0;

const DEG_TO_RAD = Math.PI / 180.0;
const RAD_TO_DEG = 180.0 / Math.PI;

const THIRD_N = NAD83_FLATTENING / (2.0 - NAD83_FLATTENING);
const E2 = 2.0 * NAD83_FLATTENING - NAD83_FLATTENING * NAD83_FLATTENING;
const E = Math.sqrt(E2);

const N1 = THIRD_N;
const N2 = N1 * N1;
const N3 = N2 * N1;
const N4 = N2 * N2;
const N5 = N4 * N1;
const N6 = N3 * N3;

const RECTIFYING_A = (NAD83_SEMI_MAJOR / (1.0 + N1)) * (1.0 + N2 / 4.0 + N4 / 64.0 + N6 / 256.0);

const ALPHA: readonly number[] = Object.freeze([
  0.5 * N1 -
    (2.0 / 3.0) * N2 +
    (5.0 / 16.0) * N3 +
    (41.0 / 180.0) * N4 -
    (127.0 / 288.0) * N5 +
    (7891.0 / 37800.0) * N6,
  (13.0 / 48.0) * N2 - (3.0 / 5.0) * N3 + (557.0 / 1440.0) * N4 + (281.0 / 630.0) * N5 - (1983433.0 / 1935360.0) * N6,
  (61.0 / 240.0) * N3 - (103.0 / 140.0) * N4 + (15061.0 / 26880.0) * N5 + (167603.0 / 181440.0) * N6,
  (49561.0 / 161280.0) * N4 - (179.0 / 168.0) * N5 + (6601661.0 / 7257600.0) * N6,
  (34729.0 / 80640.0) * N5 - (3418889.0 / 1995840.0) * N6,
  (212378941.0 / 319334400.0) * N6,
]);

const BETA: readonly number[] = Object.freeze([
  0.5 * N1 -
    (2.0 / 3.0) * N2 +
    (37.0 / 96.0) * N3 -
    (1.0 / 360.0) * N4 -
    (81.0 / 512.0) * N5 +
    (96199.0 / 604800.0) * N6,
  (1.0 / 48.0) * N2 + (1.0 / 15.0) * N3 - (437.0 / 1440.0) * N4 + (46.0 / 105.0) * N5 - (1118711.0 / 3870720.0) * N6,
  (17.0 / 480.0) * N3 - (37.0 / 840.0) * N4 - (209.0 / 4480.0) * N5 + (5569.0 / 90720.0) * N6,
  (4397.0 / 161280.0) * N4 - (11.0 / 504.0) * N5 - (830251.0 / 7257600.0) * N6,
  (4583.0 / 161280.0) * N5 - (108847.0 / 3991680.0) * N6,
  (20648693.0 / 638668800.0) * N6,
]);

const UTM_NORTH_BANDS = 'NPQRSTUVWX';

export interface NAD83UTMCoord {
  zone: number;
  hemisphere: 'N';
  band: string;
  easting: number;
  northing: number;
}

export interface LatLonCoord {
  lat: number;
  lon: number;
}

export interface ParsedCoordinateQuery {
  lat: number;
  lon: number;
  label: string;
  format: 'dd' | 'utm';
  utm?: NAD83UTMCoord;
}

export function utmCentralMeridianDeg(zone: number): number {
  return (zone - 1) * 6 - 177;
}

export function utmZoneBandLetter(lat: number): string {
  if (!Number.isFinite(lat) || lat < 0 || lat > 84.5) return 'N';
  if (lat >= 72) return 'X';
  const idx = Math.floor(lat / 8);
  return UTM_NORTH_BANDS[Math.max(0, Math.min(UTM_NORTH_BANDS.length - 1, idx))] ?? 'N';
}

export function utmZoneForLon(lon: number): number | null {
  if (!Number.isFinite(lon) || lon < -180 || lon > 180) return null;
  if (lon === -114.0) return 11;
  if (lon === 180.0) return 60;
  const zone = Math.floor((lon + 180.0) / 6.0) + 1;
  if (zone < 1 || zone > 60) return null;
  return zone;
}

/**
 * Projects NAD83 (GRS80) decimal degrees into Northern Hemisphere NAD83 UTM coordinates.
 * Accurate to < 1 mm across Canadian/BC UTM zones (7..12+) and general Northern Hemisphere [0..84.5°N].
 */
export function latLonToNAD83UTM(lat: number, lon: number, forcedZone?: number): NAD83UTMCoord | null {
  if (!Number.isFinite(lat) || !Number.isFinite(lon)) return null;
  if (lat < 0.0 || lat > 84.5 || lon < -180.0 || lon > 180.0) return null;

  const zone = forcedZone !== undefined ? Math.trunc(forcedZone) : utmZoneForLon(lon);
  if (zone === null || !Number.isInteger(zone) || zone < 1 || zone > 60) return null;

  const lon0 = utmCentralMeridianDeg(zone);
  let dLonDeg = lon - lon0;
  if (dLonDeg > 180) dLonDeg -= 360;
  if (dLonDeg < -180) dLonDeg += 360;
  if (Math.abs(dLonDeg) > 30.0) return null;

  const phi = lat * DEG_TO_RAD;
  const dLam = dLonDeg * DEG_TO_RAD;

  const tau = Math.tan(phi);
  const sigma = Math.sinh(E * Math.atanh((E * tau) / Math.hypot(1.0, tau)));
  const tauPrime = tau * Math.hypot(1.0, sigma) - sigma * Math.hypot(1.0, tau);

  const cosDLam = Math.cos(dLam);
  const sinDLam = Math.sin(dLam);
  const xiPrime = Math.atan2(tauPrime, cosDLam);
  const etaPrime = Math.asinh(sinDLam / Math.hypot(tauPrime, cosDLam));

  let xi = xiPrime;
  let eta = etaPrime;
  for (let j = 1; j <= 6; j += 1) {
    const jf = 2.0 * j;
    const a = ALPHA[j - 1];
    xi += a * Math.sin(jf * xiPrime) * Math.cosh(jf * etaPrime);
    eta += a * Math.cos(jf * xiPrime) * Math.sinh(jf * etaPrime);
  }

  const easting = UTM_FALSE_EASTING + UTM_SCALE_FACTOR * RECTIFYING_A * eta;
  const northing = UTM_FALSE_NORTHING + UTM_SCALE_FACTOR * RECTIFYING_A * xi;
  return {
    zone,
    hemisphere: 'N',
    band: utmZoneBandLetter(lat),
    easting,
    northing,
  };
}

/**
 * Projects Northern Hemisphere NAD83 UTM coordinates back to NAD83 (GRS80) decimal degrees.
 */
export function nad83UTMToLatLon(zone: number, easting: number, northing: number): LatLonCoord | null {
  if (!Number.isInteger(zone) || zone < 1 || zone > 60) return null;
  if (!Number.isFinite(easting) || !Number.isFinite(northing)) return null;
  if (easting < 100000.0 || easting > 900000.0) return null;
  if (northing < 0.0 || northing > 10000000.0) return null;

  const xi = (northing - UTM_FALSE_NORTHING) / (UTM_SCALE_FACTOR * RECTIFYING_A);
  const eta = (easting - UTM_FALSE_EASTING) / (UTM_SCALE_FACTOR * RECTIFYING_A);

  let xiPrime = xi;
  let etaPrime = eta;
  for (let j = 1; j <= 6; j += 1) {
    const jf = 2.0 * j;
    const b = BETA[j - 1];
    xiPrime -= b * Math.sin(jf * xi) * Math.cosh(jf * eta);
    etaPrime -= b * Math.cos(jf * xi) * Math.sinh(jf * eta);
  }

  const sinhEtaPrime = Math.sinh(etaPrime);
  const cosXiPrime = Math.cos(xiPrime);
  const sinXiPrime = Math.sin(xiPrime);
  const tauPrime = sinXiPrime / Math.hypot(sinhEtaPrime, cosXiPrime);

  let tau = tauPrime;
  const oneMinusE2 = 1.0 - E2;
  for (let iter = 0; iter < 8; iter += 1) {
    const sigma = Math.sinh(E * Math.atanh((E * tau) / Math.hypot(1.0, tau)));
    const tauI = tau * Math.hypot(1.0, sigma) - sigma * Math.hypot(1.0, tau);
    const dTau =
      ((tauPrime - tauI) / Math.hypot(1.0, tauI)) *
      ((1.0 + oneMinusE2 * tau * tau) / (oneMinusE2 * Math.hypot(1.0, tau)));
    tau += dTau;
    if (Math.abs(dTau) < 1e-14) break;
  }

  const lat = Math.atan(tau) * RAD_TO_DEG;
  const lon = utmCentralMeridianDeg(zone) + Math.atan2(sinhEtaPrime, cosXiPrime) * RAD_TO_DEG;
  if (!Number.isFinite(lat) || !Number.isFinite(lon) || lat < -90 || lat > 90 || lon < -180 || lon > 180) {
    return null;
  }
  return { lat, lon };
}

export function formatLatLonDD(lat: number, lon: number, decimals = 4): string {
  const latDir = lat >= 0 ? 'N' : 'S';
  const lonDir = lon >= 0 ? 'E' : 'W';
  return `${Math.abs(lat).toFixed(decimals)}° ${latDir}, ${Math.abs(lon).toFixed(decimals)}° ${lonDir}`;
}

export function formatNAD83UTM(coord: NAD83UTMCoord | null | undefined): string {
  if (!coord) return '';
  const band = coord.band || 'N';
  return `${coord.zone}${band} ${Math.round(coord.easting)} E ${Math.round(coord.northing)} N`;
}

function parseUTMQuery(raw: string): ParsedCoordinateQuery | null {
  const cleaned = raw.trim().replace(/,/g, ' ').replace(/\s+/g, ' ');
  // Matches forms such as:
  // "10U 456789 5987654", "Zone 10 456789 5987654", "UTM 10N 456789E 5987654N",
  // "10 456789 5987654", "Z10 456789 E 5987654 N", "10U 5987654N 456789E"
  const utmRegex =
    /^(?:(?:utm|nad83)\s+)?(?:(?:zone|z)\s*)?0?([1-9]|[1-5][0-9]|60)\s*([C-HJ-NP-X])?[\s,:/-]+(?:([EN])\s*)?(\d{6,7}(?:\.\d+)?)\s*([EN])?[\s,;/]+(?:([EN])\s*)?(\d{6,7}(?:\.\d+)?)\s*([EN])?$/i;

  const m = cleaned.match(utmRegex);
  if (!m) return null;

  const zone = Number.parseInt(m[1], 10);
  const bandRaw = (m[2] ?? '').toUpperCase();
  const label1 = (m[3] || m[5] || '').toUpperCase();
  const num1 = Number.parseFloat(m[4]);
  const label2 = (m[6] || m[8] || '').toUpperCase();
  const num2 = Number.parseFloat(m[7]);

  if (!Number.isFinite(num1) || !Number.isFinite(num2)) return null;

  let easting = num1;
  let northing = num2;
  if (label1 === 'N' && label2 === 'E') {
    northing = num1;
    easting = num2;
  } else if (label1 === 'N' && !label2 && num1 >= 1000000 && num2 < 1000000) {
    northing = num1;
    easting = num2;
  } else if (!label1 && label2 === 'E' && num1 >= 1000000 && num2 < 1000000) {
    northing = num1;
    easting = num2;
  }

  const ll = nad83UTMToLatLon(zone, easting, northing);
  if (!ll) return null;

  const lat = Math.round(ll.lat * 1e6) / 1e6;
  const lon = Math.round(ll.lon * 1e6) / 1e6;
  const band = bandRaw && bandRaw !== 'N' ? bandRaw : utmZoneBandLetter(lat);
  const utm: NAD83UTMCoord = { zone, hemisphere: 'N', band, easting, northing };
  return {
    lat,
    lon,
    format: 'utm',
    utm,
    label: `UTM ${formatNAD83UTM(utm)} (${formatLatLonDD(lat, lon)})`,
  };
}

function parseDecimalDegreesQuery(raw: string): ParsedCoordinateQuery | null {
  const cleaned = raw.trim().replace(/[°º]/g, ' ').replace(/\s+/g, ' ');
  // Matches two signed/unsigned decimal numbers with optional leading or trailing N/S/E/W indicators:
  // "54.2345, -124.8123", "54.2345 -124.8123", "54.2345N 124.8123W", "N54.2345 W124.8123"
  const ddRegex =
    /^(?:([NSEW])\s*)?([+-]?\d{1,3}(?:\.\d+)?)\s*([NSEW])?\s*(?:[,;/]|\s)\s*(?:([NSEW])\s*)?([+-]?\d{1,3}(?:\.\d+)?)\s*([NSEW])?$/i;

  const m = cleaned.match(ddRegex);
  if (!m) return null;

  const dir1 = (m[1] || m[3] || '').toUpperCase();
  const dir2 = (m[4] || m[6] || '').toUpperCase();
  // Reject conflicting double-hemisphere markers on one value (e.g. "N54S")
  if (m[1] && m[3]) return null;
  if (m[4] && m[6]) return null;

  let val1 = Number.parseFloat(m[2]);
  let val2 = Number.parseFloat(m[5]);
  if (!Number.isFinite(val1) || !Number.isFinite(val2)) return null;

  // Reject single-looking integer pairs that aren't plausibly coordinates? Allow integer coords like "54, -125"
  let lat: number;
  let lon: number;
  let explicitLonDir = '';

  const isLatDir = (d: string) => d === 'N' || d === 'S';
  const isLonDir = (d: string) => d === 'E' || d === 'W';

  if (dir1 || dir2) {
    if ((isLatDir(dir1) && isLatDir(dir2)) || (isLonDir(dir1) && isLonDir(dir2))) return null;
    if (isLonDir(dir1) || isLatDir(dir2)) {
      lon = dir1 === 'W' ? -Math.abs(val1) : dir1 === 'E' ? Math.abs(val1) : val1;
      lat = dir2 === 'S' ? -Math.abs(val2) : dir2 === 'N' ? Math.abs(val2) : val2;
      explicitLonDir = dir1;
    } else {
      lat = dir1 === 'S' ? -Math.abs(val1) : dir1 === 'N' ? Math.abs(val1) : val1;
      lon = dir2 === 'W' ? -Math.abs(val2) : dir2 === 'E' ? Math.abs(val2) : val2;
      explicitLonDir = dir2;
    }
  } else if (Math.abs(val1) > 90 && Math.abs(val1) <= 180 && Math.abs(val2) <= 90) {
    // Unlabeled lon, lat order (e.g. "-124.8123, 54.2345")
    lon = val1;
    lat = val2;
  } else {
    lat = val1;
    lon = val2;
  }

  // Auto-handle unsigned Western Canada / BC longitudes (e.g. "54.2345, 124.8123" -> -124.8123)
  if (!explicitLonDir && lat >= 45.0 && lat <= 85.0 && lon >= 100.0 && lon <= 170.0) {
    lon = -lon;
  }

  if (lat < -90 || lat > 90 || lon < -180 || lon > 180) return null;
  if (lat === 0 && lon === 0) return null;

  const normLat = Math.round(lat * 1e6) / 1e6;
  const normLon = Math.round(lon * 1e6) / 1e6;
  const utm = latLonToNAD83UTM(normLat, normLon) ?? undefined;
  return {
    lat: normLat,
    lon: normLon,
    format: 'dd',
    ...(utm ? { utm } : {}),
    label: formatLatLonDD(normLat, normLon),
  };
}

/**
 * Parses user-typed decimal degree or NAD83 UTM coordinate strings into a normalized lat/lon jump target.
 */
export function parseCoordinateQuery(raw: string): ParsedCoordinateQuery | null {
  if (typeof raw !== 'string') return null;
  const trimmed = raw.trim();
  if (trimmed.length < 4 || trimmed.length > 80) return null;

  const utmHit = parseUTMQuery(trimmed);
  if (utmHit) return utmHit;

  return parseDecimalDegreesQuery(trimmed);
}
