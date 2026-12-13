export const GITHUB_REPO = 'Boostao/vpro';
export const GITHUB_ISSUES_NEW_URL = `https://github.com/${GITHUB_REPO}/issues/new`;
export const GITHUB_ISSUES_CHOOSE_URL = `https://github.com/${GITHUB_REPO}/issues/new/choose`;

export const BUG_ISSUE_TEMPLATE = '01-field-entry-and-access-parity.yml';
export const FEATURE_ISSUE_TEMPLATE = '04-roadmap-feature-proposal.yml';

export const MAX_GITHUB_FEEDBACK_URL_LENGTH = 3000;

export type FeedbackKind = 'bug' | 'feature';
export type FeedbackRuntimeMode = 'desktop' | 'web-readonly';

export const BUG_SUBSYSTEM_OPTIONS = [
  'FS882 Multi-Tab / Two-Page Entry',
  'SIVI / FS1333 Entry',
  'Universal Datasheet Grid',
  'SU & Hierarchy Explorer / Plot Profiling / Combine Species',
  'Project Admin (New, Save As, Splinter, Compare, 3-Way Merge, OptimizeVeg)',
  'Validation / LMH25 Rules / Species Code Check',
  'Access (.accdb/.mdb) Import or Scientific Interchange (TurboVeg 3, VENUS 5, RDS, GPKG, KML)',
  'Vegetation / Environment / Subzone Reports (.xlsx / Label PDF)',
  '3D MapLibre Geospatial Workbench',
  'BEC Diagnostic & Pairwise Synthesis',
  'Cloud BECMaster Sync',
  'Help Drawer / Guided Tours / UI Layout',
] as const;

export type BugSubsystemOption = (typeof BUG_SUBSYSTEM_OPTIONS)[number];

export const OS_PLATFORM_OPTIONS = [
  'Windows 11 (Desktop / Laptop)',
  'Windows 11 (Field Toughbook / Tablet)',
  'macOS (Universal App)',
  'Linux (deb / rpm / tar.gz)',
  'Browser / Server Mode',
] as const;

export type OsPlatformOption = (typeof OS_PLATFORM_OPTIONS)[number];

export const FEATURE_PERSONA_OPTIONS = [
  'Field Crew / Data-Entry Technician',
  'BEC Regional Ecologist / Project Lead',
  'Provincial Custodian / Cloud BECMaster Admin',
  'Quantitative / Climate Scientist (R SDK)',
] as const;

export type FeaturePersonaOption = (typeof FEATURE_PERSONA_OPTIONS)[number];

export const FEATURE_HORIZON_OPTIONS = [
  'Horizon 1 — Desktop & R SDK Hardening (v2.0)',
  'Horizon 2 — Provincial Cloud BECMaster & BECWeb 2.0 (v2.1–v2.2)',
  'Horizon 3 — Offline Field PWA, Card HTR/OCR & Companion Modules (VTrees/CWD/WHA)',
] as const;

export type FeatureHorizonOption = (typeof FEATURE_HORIZON_OPTIONS)[number];

export interface FeedbackAboutLike {
  appVersion?: string | null;
  buildMode?: string | null;
  gitCommit?: string | null;
  buildDate?: string | null;
  schemaVersion?: string | null;
  releaseChannel?: string | null;
  os?: string | null;
  arch?: string | null;
  libraryStamps?: {
    becVersion?: string | null;
    taxonomyVersion?: string | null;
    lmh25Edition?: string | null;
  } | null;
  // Explicitly tolerated on input so callers can pass AboutInfo directly,
  // but strictly ignored and never emitted in diagnostics.
  configPath?: string | null;
  dataDir?: string | null;
}

export interface FeedbackContextInput {
  runtimeMode?: FeedbackRuntimeMode;
  activeView?: string | null;
  activeSubTab?: string | null;
  subsystemOverride?: string | null;
  about?: FeedbackAboutLike | null;
  appVersion?: string | null;
  buildMode?: string | null;
  gitCommit?: string | null;
  releaseChannel?: string | null;
  schemaVersion?: string | null;
  os?: string | null;
  arch?: string | null;
  isToughbook?: boolean;
  becVersion?: string | null;
  taxonomyVersion?: string | null;
  lmh25Edition?: string | null;
  snapshotId?: string | null;
  publishedAt?: string | null;
  redacted?: boolean;
  viewportWidth?: number | null;
  viewportHeight?: number | null;
  recentErrorCount?: number | null;
  userAgent?: string | null;
  platformHint?: string | null;
  /** Optional local values (e.g. current project name) to scrub fail-closed if typed. Never emitted. */
  forbiddenTokens?: readonly string[] | null;
}

export interface SanitizedDiagnostics {
  runtimeMode: FeedbackRuntimeMode;
  appVersion: string;
  buildMode: string;
  gitCommit: string;
  releaseChannel: string;
  schemaVersion: string;
  osLabel: string;
  osPlatform: OsPlatformOption;
  activeViewId: string;
  activeViewLabel: string;
  subsystem: BugSubsystemOption;
  becVersion: string;
  taxonomyVersion: string;
  lmh25Edition: string;
  snapshotId: string;
  publishedDate: string;
  redacted: boolean | null;
  viewport: string;
  recentErrorCount: number;
  versionStamp: string;
}

export interface FeedbackDraftInput {
  kind: FeedbackKind;
  title?: string;
  description?: string;
  persona?: FeaturePersonaOption;
  horizon?: FeatureHorizonOption;
  hasScreenshot?: boolean;
  context?: FeedbackContextInput;
  maxUrlLength?: number;
  nowIso?: string;
}

export interface FeedbackPayload {
  kind: FeedbackKind;
  template: string;
  url: string;
  truncated: boolean;
  redactedMatches: number;
  diagnostics: SanitizedDiagnostics;
  offlineMarkdown: string;
}

const VIEW_TO_SUBSYSTEM: Readonly<Record<string, BugSubsystemOption>> = {
  fs882: 'FS882 Multi-Tab / Two-Page Entry',
  'fs882-twopage': 'FS882 Multi-Tab / Two-Page Entry',
  sivi: 'SIVI / FS1333 Entry',
  datasheet: 'Universal Datasheet Grid',
  'classification-explorer': 'SU & Hierarchy Explorer / Plot Profiling / Combine Species',
  'plot-profiling': 'SU & Hierarchy Explorer / Plot Profiling / Combine Species',
  hierarchy: 'SU & Hierarchy Explorer / Plot Profiling / Combine Species',
  'lump-editor': 'SU & Hierarchy Explorer / Plot Profiling / Combine Species',
  'project-admin': 'Project Admin (New, Save As, Splinter, Compare, 3-Way Merge, OptimizeVeg)',
  'user-log': 'Project Admin (New, Save As, Splinter, Compare, 3-Way Merge, OptimizeVeg)',
  validation: 'Validation / LMH25 Rules / Species Code Check',
  'interchange-hub': 'Access (.accdb/.mdb) Import or Scientific Interchange (TurboVeg 3, VENUS 5, RDS, GPKG, KML)',
  'table-csv': 'Access (.accdb/.mdb) Import or Scientific Interchange (TurboVeg 3, VENUS 5, RDS, GPKG, KML)',
  'google-earth-review': 'Access (.accdb/.mdb) Import or Scientific Interchange (TurboVeg 3, VENUS 5, RDS, GPKG, KML)',
  'long-environment': 'Vegetation / Environment / Subzone Reports (.xlsx / Label PDF)',
  'summary-environment': 'Vegetation / Environment / Subzone Reports (.xlsx / Label PDF)',
  'long-vegetation': 'Vegetation / Environment / Subzone Reports (.xlsx / Label PDF)',
  'summary-vegetation': 'Vegetation / Environment / Subzone Reports (.xlsx / Label PDF)',
  'lifeform-summary': 'Vegetation / Environment / Subzone Reports (.xlsx / Label PDF)',
  'subzone-matrix': 'Vegetation / Environment / Subzone Reports (.xlsx / Label PDF)',
  'sus-with-plots': 'Vegetation / Environment / Subzone Reports (.xlsx / Label PDF)',
  'plot-label-preview': 'Vegetation / Environment / Subzone Reports (.xlsx / Label PDF)',
  'quarto-unit-report': 'Vegetation / Environment / Subzone Reports (.xlsx / Label PDF)',
  reports: 'Vegetation / Environment / Subzone Reports (.xlsx / Label PDF)',
  'geospatial-map': '3D MapLibre Geospatial Workbench',
  'plot-locations': '3D MapLibre Geospatial Workbench',
  map: '3D MapLibre Geospatial Workbench',
  'diagnostic-synthesis': 'BEC Diagnostic & Pairwise Synthesis',
  'r-sidecar': 'BEC Diagnostic & Pairwise Synthesis',
  analysis: 'BEC Diagnostic & Pairwise Synthesis',
  'cloud-sync': 'Cloud BECMaster Sync',
  home: 'Help Drawer / Guided Tours / UI Layout',
  plots: 'Help Drawer / Guided Tours / UI Layout',
  'picture-manager': 'Help Drawer / Guided Tours / UI Layout',
  settings: 'Help Drawer / Guided Tours / UI Layout',
};

const VIEW_LABELS: Readonly<Record<string, string>> = {
  home: 'Workspace Home',
  plots: 'Plot Register',
  fs882: 'FS882 Field Form',
  'fs882-twopage': 'FS882 Two-Page Form',
  sivi: 'SIVI / FS1333 Form',
  datasheet: 'Universal Datasheet Grid',
  'classification-explorer': 'SU & Hierarchy Explorer',
  'plot-profiling': 'Plot Profiling',
  hierarchy: 'Hierarchy Table',
  'lump-editor': 'Lumping Presets & Rules',
  'project-admin': 'Project Administration',
  'user-log': 'User Log',
  validation: 'Plot Validation & LMH25 Checks',
  'interchange-hub': 'Import & Export Hub',
  'table-csv': 'Table CSV Export',
  'google-earth-review': 'Google Earth KML Export',
  'long-environment': 'Long Environment Report',
  'summary-environment': 'Site Unit Summary (Env)',
  'long-vegetation': 'Long Vegetation Report',
  'summary-vegetation': 'Summary Vegetation Report',
  'lifeform-summary': 'Lifeform & Species Attributes',
  'subzone-matrix': 'Subzone Matrix Report',
  'sus-with-plots': 'Table of SUs with Plots',
  'plot-label-preview': 'Plot Label Preview',
  'quarto-unit-report': 'Quarto Unit Report',
  'geospatial-map': '3D Map',
  'plot-locations': 'Plot Locations',
  'diagnostic-synthesis': 'BEC Diagnostic Synthesis',
  'r-sidecar': 'R Analysis & Guides',
  'cloud-sync': 'Cloud BECMaster Sync',
  'picture-manager': 'Plot Pictures',
  settings: 'Preferences',
  map: 'Map & Filter (Web Explorer)',
  reports: 'Reports (Web Explorer)',
  analysis: 'Analysis (Web Explorer)',
};

const SUBSYSTEM_SET: ReadonlySet<string> = new Set(BUG_SUBSYSTEM_OPTIONS);
const PERSONA_SET: ReadonlySet<string> = new Set(FEATURE_PERSONA_OPTIONS);
const HORIZON_SET: ReadonlySet<string> = new Set(FEATURE_HORIZON_OPTIONS);

const TRUNCATION_NOTICE = '\n\n[Trimmed to fit browser link limit — use Copy Report in VPro for full details]';

function escapeRegExp(literal: string): string {
  return literal.replace(/[.*+?^${}()|[\]\\]/g, '\\$&');
}

function cleanShortToken(value: unknown, maxLen = 64): string {
  const text = String(value ?? '')
    .replace(/[\r\n\t]+/g, ' ')
    .replace(/\s{2,}/g, ' ')
    .trim();
  if (!text) return '';
  return text.length > maxLen ? text.slice(0, maxLen).trim() : text;
}

function formatShortCommit(raw: unknown): string {
  const token = cleanShortToken(raw, 40);
  if (!token) return '';
  if (/^[0-9a-f]{7,40}$/i.test(token)) {
    return token.slice(0, 7).toLowerCase();
  }
  return '';
}

function normalizeIsoDate(raw: unknown): string {
  const token = cleanShortToken(raw, 32);
  const match = token.match(/^(\d{4}-\d{2}-\d{2})/);
  return match ? match[1] : '';
}

function normalizeNonNegInt(raw: unknown): number {
  const n = typeof raw === 'number' ? raw : Number(raw);
  return Number.isFinite(n) && n >= 0 ? Math.floor(n) : 0;
}

function normalizePositiveViewport(width: unknown, height: unknown): string {
  const w = normalizeNonNegInt(width);
  const h = normalizeNonNegInt(height);
  if (w > 0 && h > 0 && w <= 16000 && h <= 16000) {
    return `${w}x${h}`;
  }
  return '';
}

export function mapViewToBugSubsystem(activeView?: string | null, override?: string | null): BugSubsystemOption {
  const explicit = cleanShortToken(override, 120);
  if (explicit && SUBSYSTEM_SET.has(explicit)) {
    return explicit as BugSubsystemOption;
  }
  const key = cleanShortToken(activeView, 64).toLowerCase();
  if (key && Object.hasOwn(VIEW_TO_SUBSYSTEM, key)) {
    return VIEW_TO_SUBSYSTEM[key];
  }
  return 'Help Drawer / Guided Tours / UI Layout';
}

export function formatViewDisplayLabel(activeView?: string | null, activeSubTab?: string | null): string {
  const key = cleanShortToken(activeView, 64).toLowerCase();
  const base = (key && Object.hasOwn(VIEW_LABELS, key) ? VIEW_LABELS[key] : '') || 'VPro Workspace';
  const subKey = cleanShortToken(activeSubTab, 64).toLowerCase();
  if (subKey && /^[a-z0-9-]+$/.test(subKey)) {
    const subLabel = Object.hasOwn(VIEW_LABELS, subKey) ? VIEW_LABELS[subKey] : subKey;
    return `${base} / ${subLabel}`;
  }
  return base;
}

export function mapOsToPlatformOption(input: {
  runtimeMode?: FeedbackRuntimeMode;
  os?: string | null;
  isToughbook?: boolean;
  userAgent?: string | null;
  platformHint?: string | null;
}): OsPlatformOption {
  if (input.runtimeMode === 'web-readonly') {
    return 'Browser / Server Mode';
  }
  const rawOs = cleanShortToken(input.os, 32).toLowerCase();
  const fallbackSignal = [cleanShortToken(input.platformHint, 64), cleanShortToken(input.userAgent, 180)]
    .filter(Boolean)
    .join(' ')
    .toLowerCase();
  const signal = rawOs || fallbackSignal;

  if (/^(?:win|windows|win32|win64)$/.test(rawOs) || /\b(?:windows|win32|win64|wow64)\b/.test(signal)) {
    return input.isToughbook ? 'Windows 11 (Field Toughbook / Tablet)' : 'Windows 11 (Desktop / Laptop)';
  }
  if (/^(?:darwin|mac|macos)$/.test(rawOs) || /\b(?:macintosh|mac os x|macintel|darwin)\b/.test(signal)) {
    return 'macOS (Universal App)';
  }
  if (/^(?:linux|freebsd|openbsd)$/.test(rawOs) || /\b(?:linux|x11)\b/.test(signal)) {
    return 'Linux (deb / rpm / tar.gz)';
  }
  return 'Windows 11 (Desktop / Laptop)';
}

function normalizeOsArchLabel(input: {
  runtimeMode: FeedbackRuntimeMode;
  os?: string | null;
  arch?: string | null;
  osPlatform: OsPlatformOption;
}): string {
  if (input.runtimeMode === 'web-readonly') {
    return 'Browser / Server Mode';
  }
  const os = cleanShortToken(input.os, 24).toLowerCase();
  const arch = cleanShortToken(input.arch, 24).toLowerCase();
  const safeOs = /^(?:windows|darwin|linux)$/.test(os) ? os : '';
  const safeArch = /^(?:amd64|arm64|universal|x64|x86_64)$/.test(arch) ? arch : '';
  if (safeOs && safeArch) return `${safeOs}/${safeArch}`;
  if (safeOs) return safeOs;
  return input.osPlatform;
}

const REDACTION_RULES: ReadonlyArray<readonly [RegExp, string]> = [
  // Email addresses
  [/\b[A-Za-z0-9._%+-]+@[A-Za-z0-9.-]+\.[A-Za-z]{2,}\b/g, '[redacted-email]'],
  // BC Government IDIR / BCeID credentials and labeled usernames
  [/\b(?:IDIR|BCEID)\\[A-Za-z0-9._-]+\b/gi, '[redacted-idir]'],
  [/\b(?:idir|bceid)\s*[:=]\s*['"`]?[A-Za-z0-9._-]{2,40}['"`]?/gi, '[redacted-idir]'],
  // Windows drive paths & UNC network shares (both backslash and forward-slash forms)
  [/\\\\[A-Za-z0-9._-]+\\[^\s"'<>|]+/g, '[redacted-path]'],
  [/\b[A-Za-z]:[\\/][^\s"'<>|]+/g, '[redacted-path]'],
  // Unix home and filesystem paths
  [/(?:~\/|\/(?:Users|home|var|tmp|opt|etc|mnt|Volumes|private|root|srv)\/)[^\s"'<>|]+/g, '[redacted-path]'],
  // Structured JSON/key-value database row fragments containing sensitive plot/coordinate/user fields
  [
    /"(?:PlotNumber|Plot|Latitude|Longitude|UTMEasting|UTMNorthing|ProjectID|Surveyor|Email|IDIR|dataDir|configPath)"\s*:\s*(?:"[^"]*"|-?\d+(?:\.\d+)?)/gi,
    '"[redacted-field]"',
  ],
  // SQL dump statements that may expose table/row data
  [/\b(?:INSERT\s+INTO|UPDATE\s+\S+\s+SET|DELETE\s+FROM)\b[^\n]{0,240}/gi, '[redacted-row]'],
  // Labeled geographic coordinates (Latitude/Longitude)
  [/\b(?:lat(?:itude)?|lon(?:gitude)?)\s*[:=]\s*-?\d{1,3}(?:\.\d+)?(?:\s*[NSEW])?/gi, '[redacted-coords]'],
  // Degrees-Minutes-Seconds coordinates
  [/\b\d{1,3}\s*°\s*\d{1,2}\s*['′]\s*(?:\d{1,2}(?:\.\d+)?\s*["″]\s*)?[NSEW]\b/gi, '[redacted-coords]'],
  // Unlabeled decimal degree coordinate pairs (3+ decimals each, e.g. 54.4017, -130.2800)
  [/(?<!\d)-?[1-8]?\d\.\d{3,}\s*[,;/\s]\s*-?1?\d{2}\.\d{3,}(?!\d)/g, '[redacted-coords]'],
  // Labeled UTM / Easting / Northing values
  [
    /\b(?:utm(?:\s*(?:zone|easting|northing|e|n))?|easting|northing)\s*[:=#]?\s*(?:\d{1,2}[A-Za-z]\s+)?\d{5,7}(?:\.\d+)?(?:\s*[,/\s]\s*\d{6,7}(?:\.\d+)?)?/gi,
    '[redacted-coords]',
  ],
  // Unlabeled BC/North-America UTM Easting (6 digits) + Northing (7 digits starting 4-7) pairs
  [/\b[1-9]\d{5}\s*[,/\s]\s*[4-7]\d{6}\b/g, '[redacted-coords]'],
  // Explicit PlotNumber references (with delimiter :=# or containing a digit)
  [
    /\b(?:plot(?:\s*number|\s*id|\s*#)?|plot_number|plotnumber)\s*(?:[:=#]\s*['"`]?[A-Za-z0-9_-]{2,14}['"`]?|\s+['"`]?(?=[A-Za-z0-9_-]*\d)[A-Za-z0-9_-]{2,14}['"`]?)/gi,
    'PlotNumber [redacted-plot]',
  ],
  // Project / database / export filenames with a basename before the extension
  [
    /\b[A-Za-z0-9_-][A-Za-z0-9_.-]*\.(?:accdb|mdb|db|sqlite|sqlite3|gpkg|kml|kmz|rds|xlsx|xls|csv|tsv)\b/gi,
    '[redacted-file]',
  ],
];

export interface RedactionResult {
  text: string;
  redactedCount: number;
}

export function redactSensitiveFeedbackText(raw: string, forbiddenTokens?: readonly string[] | null): RedactionResult {
  let text = String(raw ?? '');
  let redactedCount = 0;

  if (Array.isArray(forbiddenTokens)) {
    for (const rawToken of forbiddenTokens) {
      const token = String(rawToken ?? '').trim();
      if (token.length < 3) continue;
      const re = new RegExp(`(?<![A-Za-z0-9_])${escapeRegExp(token)}(?![A-Za-z0-9_])`, 'gi');
      text = text.replace(re, () => {
        redactedCount += 1;
        return '[redacted]';
      });
    }
  }

  for (const [pattern, replacement] of REDACTION_RULES) {
    text = text.replace(pattern, () => {
      redactedCount += 1;
      return replacement;
    });
  }

  return { text, redactedCount };
}

function sanitizeDiagnosticField(raw: unknown, maxLen = 72): string {
  const compact = cleanShortToken(raw, maxLen);
  if (!compact) return '';
  const { text, redactedCount } = redactSensitiveFeedbackText(compact);
  return redactedCount > 0 ? '' : text;
}

export function buildSanitizedDiagnostics(context: FeedbackContextInput = {}): SanitizedDiagnostics {
  const runtimeMode: FeedbackRuntimeMode = context.runtimeMode === 'web-readonly' ? 'web-readonly' : 'desktop';
  const about = context.about ?? null;

  const rawVersion = cleanShortToken(context.appVersion ?? about?.appVersion, 48).replace(/^v/i, '');
  const appVersion = rawVersion && /^[0-9A-Za-z.+_-]+$/.test(rawVersion) ? rawVersion : '';

  const rawBuildMode = cleanShortToken(context.buildMode ?? about?.buildMode, 24).toLowerCase();
  const buildMode = /^(?:dev|alpha|beta|rc|preview|release)$/.test(rawBuildMode) ? rawBuildMode : '';

  const gitCommit = formatShortCommit(context.gitCommit ?? about?.gitCommit);

  const rawChannel = cleanShortToken(context.releaseChannel ?? about?.releaseChannel, 24).toLowerCase();
  const releaseChannel = /^(?:stable|experimental|preview|dev)$/.test(rawChannel) ? rawChannel : '';

  const rawSchema = cleanShortToken(context.schemaVersion ?? about?.schemaVersion, 16);
  const schemaVersion = /^VP\d{2}$/i.test(rawSchema) ? rawSchema.toUpperCase() : '';

  const osPlatform = mapOsToPlatformOption({
    runtimeMode,
    os: context.os ?? about?.os,
    isToughbook: context.isToughbook,
    userAgent: context.userAgent,
    platformHint: context.platformHint,
  });

  const osLabel = normalizeOsArchLabel({
    runtimeMode,
    os: context.os ?? about?.os,
    arch: context.arch ?? about?.arch,
    osPlatform,
  });

  const activeViewId =
    cleanShortToken(context.activeView, 64).toLowerCase() || (runtimeMode === 'web-readonly' ? 'map' : 'home');
  const activeViewLabel = formatViewDisplayLabel(activeViewId, context.activeSubTab);
  const subsystem = mapViewToBugSubsystem(activeViewId, context.subsystemOverride);

  const becVersion = sanitizeDiagnosticField(context.becVersion ?? about?.libraryStamps?.becVersion, 48);
  const taxonomyVersion = sanitizeDiagnosticField(context.taxonomyVersion ?? about?.libraryStamps?.taxonomyVersion, 48);
  const lmh25Edition = sanitizeDiagnosticField(context.lmh25Edition ?? about?.libraryStamps?.lmh25Edition, 48);

  const rawSnapshot = cleanShortToken(context.snapshotId, 64);
  const snapshotId =
    runtimeMode === 'web-readonly' && rawSnapshot && /^[A-Za-z0-9 ._()-]+$/.test(rawSnapshot)
      ? sanitizeDiagnosticField(rawSnapshot, 64)
      : '';
  const publishedDate = runtimeMode === 'web-readonly' ? normalizeIsoDate(context.publishedAt) : '';
  const redacted = runtimeMode === 'web-readonly' && typeof context.redacted === 'boolean' ? context.redacted : null;
  const viewport = normalizePositiveViewport(context.viewportWidth, context.viewportHeight);
  const recentErrorCount = normalizeNonNegInt(context.recentErrorCount);

  const stampParts: string[] = [];
  if (runtimeMode === 'web-readonly') {
    const snapBits = [snapshotId, publishedDate].filter(Boolean).join(' · ');
    stampParts.push(snapBits ? `VPro Web Explorer (${snapBits})` : 'VPro Web Explorer');
  } else {
    const verLabel = appVersion ? `v${appVersion}` : 'VPro Desktop';
    const buildBits = [buildMode, gitCommit].filter(Boolean).join(' · ');
    stampParts.push(buildBits ? `${verLabel} (${buildBits})` : verLabel);
    if (osLabel) stampParts.push(osLabel);
  }
  if (becVersion) stampParts.push(becVersion);
  if (taxonomyVersion) stampParts.push(taxonomyVersion);
  if (schemaVersion) stampParts.push(schemaVersion);

  const versionStamp = stampParts.join(', ');

  return {
    runtimeMode,
    appVersion,
    buildMode,
    gitCommit,
    releaseChannel,
    schemaVersion,
    osLabel,
    osPlatform,
    activeViewId,
    activeViewLabel,
    subsystem,
    becVersion,
    taxonomyVersion,
    lmh25Edition,
    snapshotId,
    publishedDate,
    redacted,
    viewport,
    recentErrorCount,
    versionStamp,
  };
}

function buildDiagnosticsBulletLines(diag: SanitizedDiagnostics): string[] {
  const lines: string[] = [];
  lines.push(`- Mode: ${diag.runtimeMode === 'web-readonly' ? 'Web Explorer (Read-Only)' : 'VPro Desktop'}`);
  if (diag.appVersion) {
    const buildMeta = [diag.buildMode, diag.gitCommit].filter(Boolean).join(' · ');
    lines.push(`- Version: v${diag.appVersion}${buildMeta ? ` (${buildMeta})` : ''}`);
  }
  if (diag.releaseChannel) {
    lines.push(`- Release channel: ${diag.releaseChannel}`);
  }
  if (diag.schemaVersion) {
    lines.push(`- Schema: ${diag.schemaVersion}`);
  }
  lines.push(`- Platform: ${diag.osLabel}`);
  lines.push(`- Active screen: ${diag.activeViewLabel}`);
  if (diag.snapshotId || diag.publishedDate) {
    const snap = [diag.snapshotId, diag.publishedDate].filter(Boolean).join(' · ');
    lines.push(`- Published snapshot: ${snap}`);
  }
  if (diag.viewport) {
    lines.push(`- Window size: ${diag.viewport}`);
  }
  const stdParts = [diag.becVersion, diag.taxonomyVersion, diag.lmh25Edition].filter(Boolean);
  if (stdParts.length > 0) {
    lines.push(`- Standards: ${stdParts.join(' · ')}`);
  }
  lines.push(`- Recent error notifications: ${diag.recentErrorCount}`);
  return lines;
}

function sliceSafelyByCodePoints(text: string, maxChars: number): string {
  if (maxChars <= 0) return '';
  if (text.length <= maxChars) return text;
  let end = maxChars;
  // Avoid splitting a UTF-16 surrogate pair at the boundary.
  const code = text.charCodeAt(end - 1);
  if (code >= 0xd800 && code <= 0xdbff) {
    end -= 1;
  }
  return text.slice(0, Math.max(0, end)).trimEnd();
}

export function formatOfflineFeedbackMarkdown(input: {
  kind: FeedbackKind;
  title: string;
  description: string;
  persona?: FeaturePersonaOption;
  horizon?: FeatureHorizonOption;
  hasScreenshot?: boolean;
  diagnostics: SanitizedDiagnostics;
  nowIso?: string;
}): string {
  const { kind, title, description, persona, horizon, hasScreenshot, diagnostics } = input;
  const heading = kind === 'bug' ? '# VPro Bug Report' : '# VPro Feature / Improvement Suggestion';
  const reportedDate = normalizeIsoDate(input.nowIso) || new Date().toISOString().slice(0, 10);

  const lines: string[] = [heading, ''];
  if (title) {
    lines.push(`**Summary:** ${title}`);
  }
  if (kind === 'bug') {
    lines.push(`**Active Screen:** ${diagnostics.activeViewLabel}`);
    lines.push(`**Operating System:** ${diagnostics.osPlatform}`);
    lines.push(`**VPro Version:** ${diagnostics.versionStamp}`);
  } else {
    if (persona) lines.push(`**Role / Beneficiary:** ${persona}`);
    if (horizon) lines.push(`**Target Horizon:** ${horizon}`);
    lines.push(`**VPro Version:** ${diagnostics.versionStamp}`);
  }
  lines.push(`**Prepared On:** ${reportedDate}`);
  lines.push('');
  lines.push(kind === 'bug' ? '## What Happened vs. Expected' : '## Problem & Proposed Improvement');
  lines.push('');
  lines.push(description || '_Add details here._');
  lines.push('');
  lines.push('## App Diagnostics (Sanitized)');
  lines.push('_No plot numbers, coordinates, file paths, database rows, or email addresses are included._');
  lines.push('');
  lines.push(...buildDiagnosticsBulletLines(diagnostics));
  if (hasScreenshot) {
    lines.push('');
    lines.push('## Screenshot');
    lines.push('_Attach or paste the captured PNG screenshot alongside this report._');
  }
  return lines.join('\n');
}

function fitUrlWithinLimit(
  baseUrl: string,
  fixedParams: ReadonlyArray<readonly [string, string]>,
  bodyParamKey: string,
  userBodySection: string,
  diagnosticsSection: string,
  maxUrlLength: number
): { url: string; truncated: boolean } {
  const buildWithBody = (bodyValue: string): string => {
    const u = new URL(baseUrl);
    for (const [key, val] of fixedParams) {
      if (val) u.searchParams.set(key, val);
    }
    if (bodyValue) {
      u.searchParams.set(bodyParamKey, bodyValue);
    }
    return u.href;
  };

  const fullBody = [userBodySection, diagnosticsSection].filter(Boolean).join('\n\n');
  const initialHref = buildWithBody(fullBody);
  if (initialHref.length <= maxUrlLength) {
    return { url: initialHref, truncated: false };
  }

  // First try trimming only the user description while keeping sanitized diagnostics intact.
  const suffixWithDiag = `${TRUNCATION_NOTICE}${diagnosticsSection ? `\n\n${diagnosticsSection}` : ''}`;
  const minWithDiagHref = buildWithBody(suffixWithDiag);
  if (minWithDiagHref.length <= maxUrlLength && userBodySection.length > 0) {
    let lo = 0;
    let hi = userBodySection.length;
    let best = minWithDiagHref;
    while (lo <= hi) {
      const mid = Math.floor((lo + hi) / 2);
      const candidateBody = `${sliceSafelyByCodePoints(userBodySection, mid)}${suffixWithDiag}`;
      const candidateHref = buildWithBody(candidateBody);
      if (candidateHref.length <= maxUrlLength) {
        best = candidateHref;
        lo = mid + 1;
      } else {
        hi = mid - 1;
      }
    }
    return { url: best, truncated: true };
  }

  // Fallback: trim combined body to fit strictly inside maxUrlLength.
  const withoutBodyHref = buildWithBody('');
  if (withoutBodyHref.length >= maxUrlLength) {
    // Even fixed params exceed budget; trim title and app_version if needed.
    const trimmedFixed = fixedParams.map(([k, v]) => {
      if (k === 'title') return [k, sliceSafelyByCodePoints(v, 80)] as const;
      if (k === 'app_version') return [k, sliceSafelyByCodePoints(v, 96)] as const;
      return [k, v] as const;
    });
    const u = new URL(baseUrl);
    for (const [key, val] of trimmedFixed) {
      if (val) u.searchParams.set(key, val);
    }
    return { url: u.href.slice(0, maxUrlLength), truncated: true };
  }

  let lo = 0;
  let hi = fullBody.length;
  let best = withoutBodyHref;
  while (lo <= hi) {
    const mid = Math.floor((lo + hi) / 2);
    const body = `${sliceSafelyByCodePoints(fullBody, mid)}${TRUNCATION_NOTICE}`;
    const href = buildWithBody(body);
    if (href.length <= maxUrlLength) {
      best = href;
      lo = mid + 1;
    } else {
      hi = mid - 1;
    }
  }
  return { url: best, truncated: true };
}

export function buildFeedbackPayload(input: FeedbackDraftInput): FeedbackPayload {
  const kind: FeedbackKind = input.kind === 'feature' ? 'feature' : 'bug';
  const diagnostics = buildSanitizedDiagnostics(input.context);
  const forbiddenTokens = input.context?.forbiddenTokens;

  const titleRedaction = redactSensitiveFeedbackText(cleanShortToken(input.title, 140), forbiddenTokens);
  const descRedaction = redactSensitiveFeedbackText(String(input.description ?? '').trim(), forbiddenTokens);
  const redactedMatches = titleRedaction.redactedCount + descRedaction.redactedCount;

  const cleanTitle = titleRedaction.text.trim();
  const cleanDescription = descRedaction.text.trim();
  const maxUrlLength = Math.max(500, normalizeNonNegInt(input.maxUrlLength) || MAX_GITHUB_FEEDBACK_URL_LENGTH);

  const diagnosticsLines = ['### App Diagnostics (Sanitized)', ...buildDiagnosticsBulletLines(diagnostics)];
  if (input.hasScreenshot) {
    diagnosticsLines.push('- Screenshot: Captured in VPro (paste with Ctrl+V or drag PNG here)');
  }
  const diagnosticsSection = diagnosticsLines.join('\n');

  const template = kind === 'bug' ? BUG_ISSUE_TEMPLATE : FEATURE_ISSUE_TEMPLATE;
  const resolvedPersona: FeaturePersonaOption =
    input.persona && PERSONA_SET.has(input.persona) ? input.persona : 'BEC Regional Ecologist / Project Lead';
  const resolvedHorizon: FeatureHorizonOption =
    input.horizon && HORIZON_SET.has(input.horizon)
      ? input.horizon
      : diagnostics.runtimeMode === 'web-readonly'
        ? 'Horizon 2 — Provincial Cloud BECMaster & BECWeb 2.0 (v2.1–v2.2)'
        : 'Horizon 1 — Desktop & R SDK Hardening (v2.0)';

  const defaultTitlePrefix =
    kind === 'bug'
      ? diagnostics.runtimeMode === 'web-readonly'
        ? '[Web Explorer] '
        : '[Desktop Parity] '
      : '[Roadmap] ';
  const resolvedTitle = cleanTitle ? cleanTitle : `${defaultTitlePrefix}${diagnostics.activeViewLabel}`;

  const fixedParams: Array<readonly [string, string]> =
    kind === 'bug'
      ? [
          ['template', BUG_ISSUE_TEMPLATE],
          ['title', resolvedTitle],
          ['subsystem', diagnostics.subsystem],
          ['os_platform', diagnostics.osPlatform],
          ['app_version', diagnostics.versionStamp],
        ]
      : [
          ['template', FEATURE_ISSUE_TEMPLATE],
          ['title', resolvedTitle],
          ['persona', resolvedPersona],
          ['horizon', resolvedHorizon],
        ];

  const bodyParamKey = kind === 'bug' ? 'expected_vs_actual' : 'problem_and_outcome';
  const { url, truncated } = fitUrlWithinLimit(
    GITHUB_ISSUES_NEW_URL,
    fixedParams,
    bodyParamKey,
    cleanDescription,
    diagnosticsSection,
    maxUrlLength
  );

  const offlineMarkdown = formatOfflineFeedbackMarkdown({
    kind,
    title: resolvedTitle,
    description: cleanDescription,
    persona: kind === 'feature' ? resolvedPersona : undefined,
    horizon: kind === 'feature' ? resolvedHorizon : undefined,
    hasScreenshot: input.hasScreenshot,
    diagnostics,
    nowIso: input.nowIso,
  });

  return {
    kind,
    template,
    url,
    truncated,
    redactedMatches,
    diagnostics,
    offlineMarkdown,
  };
}
