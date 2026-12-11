import { Call as WailsCall, Dialogs } from '@wailsio/runtime';
import {
  SpatialService,
  type GoogleEarthDescriptionFields,
  type GoogleEarthKMLExportOutcome,
  type GoogleEarthKMLExportReview,
  type GoogleEarthPreferencesReview,
} from '../../bindings/github.com/boostao/vpro/app';
import { formatError } from '../shared/readRequests';
import { defaultWebExportFilename } from '../shell/webReadOnlyShell';
import { googleEarthXMLText } from './googleEarthKMLReview';

export interface SpatialSaveFileOptions {
  title: string;
  defaultFilename: string;
  defaultExt: '.kml' | '.gpkg';
  filterDisplayName: string;
  filterPattern: string;
  directory?: string;
}

export interface SpatialExportDialogsPort {
  saveFile(options: SpatialSaveFileOptions): Promise<string>;
  openPath?(path: string): Promise<boolean>;
}

export interface OneStepKmlExportPort {
  getPreferences?: (contextId: string) => Promise<GoogleEarthPreferencesReview | null>;
  getDescriptionFields?: (contextId: string) => Promise<GoogleEarthDescriptionFields | null>;
  getExportReview: (contextId: string, requestJSON: string) => Promise<GoogleEarthKMLExportReview | null>;
  exportReviewedKML: (contextId: string, requestJSON: string) => Promise<GoogleEarthKMLExportOutcome | null>;
  chooseSaveFile?: (options: SpatialSaveFileOptions) => Promise<string>;
  openFile?: (path: string) => Promise<boolean> | Promise<void> | void;
}

export interface OneStepKmlExportInput {
  contextId: string;
  project: string;
  su: string;
  isWebReadOnly: boolean;
  placeName?: string;
  descriptionField?: string;
  destinationPath?: string;
  defaultDirectory?: string;
  openAfterExport?: boolean;
  now?: Date;
  port?: OneStepKmlExportPort;
}

export interface OneStepKmlExportResult {
  status: 'exported' | 'cancelled' | 'error';
  path: string;
  placemarkCount: number;
  byteCount: number;
  title: string;
  descriptionField: string;
  opened: boolean;
  note: string;
  errorMessage: string;
}

function sanitizeFileSegment(raw: string, fallback: string): string {
  const cleaned = (raw ?? '')
    .trim()
    .replace(/[^A-Za-z0-9_-]+/g, '_')
    .replace(/^_+|_+$/g, '');
  return cleaned || fallback;
}

function formatCompactTimestamp(now: Date): string {
  const pad = (n: number) => String(n).padStart(2, '0');
  return `${now.getFullYear()}${pad(now.getMonth() + 1)}${pad(now.getDate())}-${pad(now.getHours())}${pad(
    now.getMinutes()
  )}${pad(now.getSeconds())}`;
}

function ensureExtension(filePath: string, ext: '.kml' | '.gpkg'): string {
  const trimmed = (filePath ?? '').trim();
  if (!trimmed) return '';
  return trimmed.toLowerCase().endsWith(ext) ? trimmed : `${trimmed}${ext}`;
}

export function buildDefaultKmlFilename(project: string, su?: string, now?: Date): string {
  const safeProject = sanitizeFileSegment(project, 'vpro');
  const activeSu = (su ?? '').trim();
  const hasSu = Boolean(activeSu && activeSu.toLowerCase() !== 'none');
  const scopePart = hasSu ? `${safeProject}_${sanitizeFileSegment(activeSu, 'SU')}` : safeProject;
  const stamp = now ? `_${formatCompactTimestamp(now)}` : '';
  return `${scopePart}_plots${stamp}.kml`;
}

export function buildDefaultGpkgFilename(project: string, su?: string): string {
  const safeProject = sanitizeFileSegment(project, 'vpro');
  const activeSu = (su ?? '').trim();
  const hasSu = Boolean(activeSu && activeSu.toLowerCase() !== 'none');
  return hasSu ? `${safeProject}_${sanitizeFileSegment(activeSu, 'SU')}_plots.gpkg` : `${safeProject}_plots.gpkg`;
}

export function buildDefaultKmlPlaceName(project: string, su?: string): string {
  const proj = (project ?? '').trim() || 'VPro Plot Locations';
  const activeSu = (su ?? '').trim();
  const candidate = activeSu && activeSu.toLowerCase() !== 'none' ? `${proj} (${activeSu})` : proj;
  return googleEarthXMLText(candidate) ? candidate : 'VPro Plot Locations';
}

export function extractParentDirectory(filePath?: string | null): string {
  const raw = (filePath ?? '').trim().replace(/[\\/]+$/, '');
  if (!raw) return '';
  const idx = Math.max(raw.lastIndexOf('/'), raw.lastIndexOf('\\'));
  if (idx <= 0) return '';
  return raw.slice(0, idx);
}

export async function chooseSpatialSaveFile(options: SpatialSaveFileOptions): Promise<string> {
  if (typeof Dialogs?.SaveFile !== 'function') return '';
  const selected = await Dialogs.SaveFile({
    Title: options.title,
    Filename: options.defaultFilename,
    ...(options.directory ? { Directory: options.directory } : {}),
    Filters: [{ DisplayName: options.filterDisplayName, Pattern: options.filterPattern }],
  });
  return ensureExtension(typeof selected === 'string' ? selected : '', options.defaultExt);
}

const OPTIONAL_OPEN_FILE_RPCS = [
  'github.com/boostao/vpro/app.SpatialService.OpenFileWithOSDefault',
  'github.com/boostao/vpro/app.LifecycleService.OpenFileWithOSDefault',
] as const;

export async function openExportedKmlFile(
  filePath: string,
  customOpener?: (path: string) => Promise<boolean> | Promise<void> | void
): Promise<{ opened: boolean; note: string }> {
  const target = (filePath ?? '').trim();
  if (!target) {
    return { opened: false, note: 'No exported KML file path is available to open.' };
  }
  if (typeof customOpener === 'function') {
    try {
      const outcome = await customOpener(target);
      if (outcome === false) {
        return {
          opened: false,
          note: 'Saved KML file. Double-click the saved .kml file to open it in Google Earth.',
        };
      }
      return { opened: true, note: 'Opened exported KML in Google Earth.' };
    } catch (cause) {
      return {
        opened: false,
        note: `Saved KML file, but could not launch Google Earth automatically (${formatError(cause)}).`,
      };
    }
  }

  const spatialAny = SpatialService as unknown as Record<string, unknown>;
  if (typeof spatialAny?.OpenFileWithOSDefault === 'function') {
    try {
      await (spatialAny.OpenFileWithOSDefault as (path: string) => Promise<unknown>)(target);
      return { opened: true, note: 'Opened exported KML in Google Earth.' };
    } catch (cause) {
      return {
        opened: false,
        note: `Saved KML file, but could not launch Google Earth automatically (${formatError(cause)}).`,
      };
    }
  }

  if (typeof WailsCall?.ByName === 'function') {
    for (const rpcName of OPTIONAL_OPEN_FILE_RPCS) {
      try {
        await WailsCall.ByName(rpcName, target);
        return { opened: true, note: 'Opened exported KML in Google Earth.' };
      } catch {
        // Optional backend opener may not be wired in this runtime; try next candidate cleanly.
      }
    }
  }

  return {
    opened: false,
    note: 'Saved KML file. Open the saved .kml file directly to launch it in Google Earth.',
  };
}

function resolvePreferredDescriptionField(
  requestedField: string | undefined,
  savedField: string | undefined,
  availableFields: readonly string[]
): string {
  const availSet = new Set(availableFields);
  const candidates = [requestedField, savedField, 'PlotRepresenting', 'SiteSeries', 'Zone', 'PlotNumber'];
  for (const raw of candidates) {
    const trimmed = (raw ?? '').trim();
    if (!trimmed) continue;
    if (availSet.size === 0 || availSet.has(trimmed)) {
      return trimmed;
    }
  }
  return availableFields[0] || 'PlotNumber';
}

export async function runOneStepKmlExport(input: OneStepKmlExportInput): Promise<OneStepKmlExportResult> {
  const port: OneStepKmlExportPort = input.port ?? {
    getPreferences: (cid) => SpatialService.GetGoogleEarthPreferences(cid),
    getDescriptionFields: (cid) => SpatialService.GetGoogleEarthDescriptionFields(cid),
    getExportReview: (cid, payload) => SpatialService.GetGoogleEarthKMLExportReview(cid, payload),
    exportReviewedKML: (cid, payload) => SpatialService.ExportReviewedGoogleEarthKML(cid, payload),
    chooseSaveFile: chooseSpatialSaveFile,
  };

  let savedField = '';
  let savedTitle = '';
  let fieldNames: string[] = [];

  if (typeof port.getPreferences === 'function') {
    try {
      const prefs = await port.getPreferences(input.contextId);
      savedField = (prefs?.values?.descriptionField ?? '').trim();
      savedTitle = (prefs?.values?.title ?? '').trim();
    } catch {
      // Fall back cleanly to project defaults
    }
  }

  if (typeof port.getDescriptionFields === 'function') {
    try {
      const desc = await port.getDescriptionFields(input.contextId);
      fieldNames = (desc?.fields ?? []).map((f) => f.name).filter(Boolean);
    } catch {
      // Fall back cleanly to canonical Env fields
    }
  }

  const rawTitle = (input.placeName ?? '').trim() || savedTitle || buildDefaultKmlPlaceName(input.project, input.su);
  const title = googleEarthXMLText(rawTitle) ? rawTitle : buildDefaultKmlPlaceName(input.project, input.su);
  const descriptionField = resolvePreferredDescriptionField(input.descriptionField, savedField, fieldNames);

  let destination = (input.destinationPath ?? '').trim();
  if (input.isWebReadOnly) {
    if (!destination) {
      const baseName = buildDefaultKmlFilename(input.project, input.su).replace(/\.kml$/i, '');
      destination =
        typeof defaultWebExportFilename === 'function' ? defaultWebExportFilename(baseName, '.kml') : `${baseName}.kml`;
    }
  } else if (!destination) {
    const picker = port.chooseSaveFile ?? chooseSpatialSaveFile;
    const defaultFilename = buildDefaultKmlFilename(input.project, input.su, input.now ?? new Date());
    const chosen = await picker({
      title: 'Export Google Earth KML',
      defaultFilename,
      defaultExt: '.kml',
      filterDisplayName: 'Google Earth KML (*.kml)',
      filterPattern: '*.kml',
      directory: input.defaultDirectory || undefined,
    });
    destination = ensureExtension(chosen, '.kml');
    if (!destination) {
      return {
        status: 'cancelled',
        path: '',
        placemarkCount: 0,
        byteCount: 0,
        title,
        descriptionField,
        opened: false,
        note: '',
        errorMessage: '',
      };
    }
  } else {
    destination = ensureExtension(destination, '.kml');
  }

  try {
    const review = await port.getExportReview(input.contextId, JSON.stringify({ descriptionField, title }));
    if (!review || !review.approvalHash || !review.review) {
      throw new Error('Could not prepare Google Earth KML export review for the current scope.');
    }

    const outcome = await port.exportReviewedKML(
      input.contextId,
      JSON.stringify({
        descriptionField: review.review.descriptionField,
        title: review.review.title,
        approvalHash: review.approvalHash,
        destination,
      })
    );
    if (!outcome) {
      throw new Error('Google Earth KML export returned no confirmation.');
    }
    if (outcome.status !== 'published') {
      return {
        status: 'error',
        path: outcome.path || destination,
        placemarkCount: review.review.placemarkCount ?? 0,
        byteCount: review.review.byteCount ?? 0,
        title: review.review.title,
        descriptionField: review.review.descriptionField,
        opened: false,
        note: '',
        errorMessage: outcome.errorMessage || 'Google Earth KML export could not be completed.',
      };
    }

    const finalPath = outcome.path || destination;
    let opened = false;
    let note = '';
    if (input.openAfterExport && !input.isWebReadOnly) {
      const launch = await openExportedKmlFile(finalPath, port.openFile);
      opened = launch.opened;
      note = launch.note;
    }

    return {
      status: 'exported',
      path: finalPath,
      placemarkCount: review.review.placemarkCount ?? 0,
      byteCount: review.review.byteCount ?? 0,
      title: review.review.title,
      descriptionField: review.review.descriptionField,
      opened,
      note,
      errorMessage: '',
    };
  } catch (cause) {
    return {
      status: 'error',
      path: destination,
      placemarkCount: 0,
      byteCount: 0,
      title,
      descriptionField,
      opened: false,
      note: '',
      errorMessage: formatError(cause),
    };
  }
}
