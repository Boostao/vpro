import { wellFormedUTF16 } from './qualityEditor';

/**
 * Access / VP08 physical UTF-16 character limits for FS882 header fields.
 * Enforced on edits without corrupting or falsely flagging unchanged historical records.
 */
export const FS882_ACCESS_TEXT_LIMITS = {
  plotNumber: 7,
  projectId: 50,
  fieldNo: 20,
  date: 25,
  surveyor: 30,
  enteredBy: 50,
  photo: 50,
  generalLocation: 255,
  fsRegionDistrict: 7,
  ecosection: 3,
  mapSheet: 15,
  utmZone: 3,
  airPhotoNum: 20,
  zone: 4,
  subZone: 8,
  siteSeries: 5,
  transition: 10,
  moistureRegime: 5,
  nutrientRegime: 5,
  becSiteUnit: 100,
  userSiteUnit: 100,
  realmClass: 5,
  mapUnit: 50,
  plotRepresenting: 255,
  mesoSlopePos: 10,
  surfaceShape: 10,
  structuralStage: 6,
  successional: 3,
  microtopType: 5,
  microtopSize: 5,
  exposure1: 2,
  exposure2: 2,
  siteDisturbance1: 8,
  siteDisturbance2: 8,
  siteDisturbance3: 8,
  sitePlotQuality: 15,
  vegPlotQuality: 15,
  soilPlotQuality: 15,
  soilSurveyor: 30,
  soilClassSubGroup: 4,
  soilClassGroup: 4,
  soilDrainage: 2,
  humusForm: 4,
  humusFormPhase: 50,
  rootRestrictingType: 1,
  rootZoneParticleSize: 6,
  waterSource: 5,
  floodingRegimeFreq: 7,
  floodingRegimeDur: 2,
  terrainTextureSurf: 3,
  surficialMaterialSurf: 6,
  surfaceExpSurf: 3,
  geoMorProSurf: 3,
  terrainTextureSubSurf: 3,
  surficialMaterialSubSurf: 6,
  surfaceExpSubSurf: 3,
  geoMorProSubSurf: 3,
  bedrockGeology1: 12,
  bedrockGeology2: 12,
  bedrockGeology3: 12,
  coarseFragLith1: 12,
  coarseFragLith2: 12,
  coarseFragLith3: 12,
  vegSurveyor: 30,
  snowCoverRegime: 1,
} as const;

const UTM_ZONE_RE = /^0*([1-9]|[1-5][0-9]|60)[Nn]?$/;
const DATE_MIDNIGHT_RE = /^(\d{4}-\d{2}-\d{2})(?:[T ]00:00:00(?:\.0+)?(?:Z)?)?$/;

export function validateHeaderTextConstraint(
  value: string | null,
  original: string | null | undefined,
  maxLen: number,
  label: string
): string | null {
  if (value === null || value === (original ?? null)) return null;
  if (value.includes('\u0000')) {
    return `${label} cannot contain NUL characters.`;
  }
  if (!wellFormedUTF16(value)) {
    return `${label} contains an incomplete Unicode character.`;
  }
  if (maxLen > 0 && value.length > maxLen) {
    return `${label} must be at most ${maxLen} characters.`;
  }
  return null;
}

export function validateUTMZoneConstraint(value: string | null, original: string | null | undefined): string | null {
  const base = validateHeaderTextConstraint(value, original, FS882_ACCESS_TEXT_LIMITS.utmZone, 'UTM Zone');
  if (base) return base;
  if (value === null || value === (original ?? null)) return null;
  if (!UTM_ZONE_RE.test(value.trim())) {
    return 'UTM Zone must be 1–60 (for example 9, 10, or 10N).';
  }
  return null;
}

export function validateUTMEastingConstraint(
  raw: string,
  original: number | null | undefined
): { value: number | null; error: string | null } {
  const trimmed = raw.trim();
  if (trimmed === '') return { value: null, error: null };
  const parsed = Number(trimmed);
  if (!Number.isFinite(parsed)) {
    return { value: null, error: 'UTM Easting must be a 6-digit number (e.g. 416900).' };
  }
  if (original != null && parsed === original) {
    return { value: parsed, error: null };
  }
  if (parsed < 0 || !/^\d{6}(?:\.\d+)?$/.test(trimmed)) {
    return { value: null, error: 'UTM Easting must be 6 digits (100000–999999).' };
  }
  return { value: parsed, error: null };
}

export function validateUTMNorthingConstraint(
  raw: string,
  original: number | null | undefined
): { value: number | null; error: string | null } {
  const trimmed = raw.trim();
  if (trimmed === '') return { value: null, error: null };
  const parsed = Number(trimmed);
  if (!Number.isFinite(parsed)) {
    return { value: null, error: 'UTM Northing must be a 7-digit number (e.g. 6028975).' };
  }
  if (original != null && parsed === original) {
    return { value: parsed, error: null };
  }
  if (parsed < 0 || !/^\d{7}(?:\.\d+)?$/.test(trimmed)) {
    return { value: null, error: 'UTM Northing must be 7 digits (1000000–9999999).' };
  }
  return { value: parsed, error: null };
}

/**
 * Formats stored survey date for clean display (strips trailing " 00:00:00" midnight timestamp)
 * without mutating the underlying stored value on untouched round-trip.
 */
export function formatDateForDisplay(raw: string | null | undefined): string {
  if (!raw) return '';
  const match = DATE_MIDNIGHT_RE.exec(raw.trim());
  return match ? match[1] : raw;
}

/**
 * Formats latitude/longitude for clean display (up to 6 decimal places, no 14-decimal IEEE noise)
 * while preserving the exact stored float when untouched.
 */
export function formatCoordForDisplay(val: number | null | undefined): string {
  if (val == null || !Number.isFinite(val)) return '';
  if (Object.is(val, -0)) return '0';
  const rounded = Number(val.toFixed(6));
  return String(rounded);
}
