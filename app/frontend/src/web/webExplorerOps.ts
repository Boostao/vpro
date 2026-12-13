import type { PMTilesManifest, ProjectState } from '../../bindings/github.com/boostao/vpro/app';
import type { ContextSelection } from '../../bindings/github.com/boostao/vpro/app/internal/vprocore/models';
import type { AuthSessionSummary } from '../shell/AuthSignInModal.svelte';
import type { DrawControllerState, DrawToolMode } from '../spatial/draw/drawKit';
import {
  buildFilterRequestFromState,
  createEmptyBECMasterFilterState,
  fetchBECMasterFilterOptions,
  filterBECMasterPlots,
  hasActiveFilterSelections,
  sanitizePolygonRings,
  type BECMasterBoundingBox,
  type BECMasterFilterOptions,
  type BECMasterFilterState,
  type BECMasterLonLat,
  type BECMasterMapPoint,
  type WebExplorerUrlState,
} from './webBECMasterFilter';

export interface WebMapCanvasHandle {
  fitToPoints?: (pts?: readonly BECMasterMapPoint[]) => void;
  setDrawMode?: (mode: DrawToolMode) => void;
  loadRectangleBBox?: (bbox: BECMasterBoundingBox) => void;
  loadPolygons?: (rings: ReadonlyArray<ReadonlyArray<BECMasterLonLat>>) => void;
  clearDrawShapes?: () => void;
}

export interface StandardReportProps {
  contextId: string;
  project: string;
  projectPath: string;
  su: string;
  suPath: string;
  hierarchy: string;
  hierarchyPath: string;
  onBusyChange: (busy: boolean) => void;
  onOpenPlot?: (plotNumber: string) => void;
}

export function isWebCustodianSession(session: AuthSessionSummary | null | undefined): boolean {
  return Boolean(
    session?.signedIn && (session.canManageUsers || (session.role || '').trim().toLowerCase() === 'custodian')
  );
}

export function formatWebAuthRoleShortLabel(role?: string | null): string {
  switch ((role || '').trim().toLowerCase()) {
    case 'custodian':
      return 'Direct Edit & Admin';
    case 'contributor':
      return 'Staging';
    case 'regional_ecologist':
      return 'Regional Ecologist';
    case 'viewer':
    default:
      return 'Read-only';
  }
}

export function buildWebContextSelection(
  ctxState: ProjectState,
  partial: { project?: string; su?: string; hierarchy?: string }
): ContextSelection {
  const availableProjects = ctxState.projects ?? [];
  const availableSUs = ctxState.sus ?? [];
  const availableHierarchies = ctxState.hierarchies ?? [];

  const targetProjectName = partial.project ?? ctxState.activeProject;
  const projEntry = availableProjects.find((p) => p.name === targetProjectName || p.file === targetProjectName);
  const targetSUName = partial.su ?? ctxState.activeSU ?? 'None';
  const suEntry = availableSUs.find((s) => s.name === targetSUName);
  const targetHierName = partial.hierarchy ?? ctxState.activeHierarchy ?? 'None';
  const hierEntry = availableHierarchies.find((h) => h.name === targetHierName);

  return {
    project: projEntry?.name ?? targetProjectName,
    projectPath: projEntry?.path ?? ctxState.projectPath ?? '',
    su: targetSUName === 'None' ? 'None' : (suEntry?.name ?? targetSUName),
    suPath: targetSUName === 'None' ? '' : (suEntry?.path ?? ctxState.suPath ?? ''),
    hierarchy: targetHierName === 'None' ? 'None' : (hierEntry?.name ?? targetHierName),
    hierarchyPath: targetHierName === 'None' ? '' : (hierEntry?.path ?? ctxState.hierarchyPath ?? ''),
  };
}

export function resolveInitialUrlContextSwitch(
  initialState: ProjectState | null | undefined,
  urlState: WebExplorerUrlState
): ContextSelection | null {
  if (!initialState?.contextId) return null;
  const wantsSwitch = Boolean(
    (urlState.dataset && urlState.dataset !== initialState.activeProject) ||
    (urlState.su && urlState.su !== initialState.activeSU) ||
    (urlState.hierarchy && urlState.hierarchy !== initialState.activeHierarchy)
  );
  if (!wantsSwitch) return null;

  const targetProj = urlState.dataset
    ? initialState.projects?.find((p) => p.name === urlState.dataset || p.file === urlState.dataset)
    : initialState.projects?.find((p) => p.name === initialState.activeProject);
  const targetSU = urlState.su ? initialState.sus?.find((s) => s.name === urlState.su) : undefined;
  const targetHier = urlState.hierarchy
    ? initialState.hierarchies?.find((h) => h.name === urlState.hierarchy)
    : undefined;

  return {
    project: targetProj?.name ?? initialState.activeProject,
    projectPath: targetProj?.path ?? initialState.projectPath ?? '',
    su: urlState.su ? (targetSU?.name ?? urlState.su) : initialState.activeSU,
    suPath: urlState.su ? (targetSU?.path ?? '') : (initialState.suPath ?? ''),
    hierarchy: urlState.hierarchy ? (targetHier?.name ?? urlState.hierarchy) : initialState.activeHierarchy,
    hierarchyPath: urlState.hierarchy ? (targetHier?.path ?? '') : (initialState.hierarchyPath ?? ''),
  };
}

export interface LoadedDatasetFilterSnapshot {
  filterOptions: BECMasterFilterOptions;
  manifest: PMTilesManifest | null;
  allPoints: BECMasterMapPoint[];
  totalPlots: number;
  matchedPoints: BECMasterMapPoint[];
  matchedPlotNumbers: string[];
  matchedCount: number;
  appliedFilter: BECMasterFilterState;
}

export async function loadWebDatasetFilterSnapshot(opts: {
  ctxId: string;
  initialFilter: BECMasterFilterState;
  signal: AbortSignal;
  getPMTilesManifest: () => Promise<PMTilesManifest | null>;
  isStillCurrent: () => boolean;
}): Promise<LoadedDatasetFilterSnapshot | null> {
  const { ctxId, initialFilter, signal, getPMTilesManifest, isStillCurrent } = opts;
  const [filterOptions, allRes, manifest] = await Promise.all([
    fetchBECMasterFilterOptions(ctxId, { signal }),
    filterBECMasterPlots(ctxId, { mode: 'all' }, { signal }),
    getPMTilesManifest().catch(() => null),
  ]);
  if (!isStillCurrent()) return null;

  const allPoints = allRes.points ?? [];
  const totalPlots = allRes.totalPlots ?? filterOptions.totalPlots ?? allPoints.length;

  if (hasActiveFilterSelections(initialFilter)) {
    const filteredRes = await filterBECMasterPlots(ctxId, buildFilterRequestFromState(initialFilter), { signal });
    if (!isStillCurrent()) return null;
    const matchedPlotNumbers = filteredRes.plotNumbers ?? [];
    return {
      filterOptions,
      manifest,
      allPoints,
      totalPlots,
      matchedPoints: filteredRes.points ?? [],
      matchedPlotNumbers,
      matchedCount: filteredRes.matchedCount ?? matchedPlotNumbers.length,
      appliedFilter: structuredClone(initialFilter),
    };
  }

  const matchedPlotNumbers = allRes.plotNumbers ?? [];
  return {
    filterOptions,
    manifest,
    allPoints,
    totalPlots,
    matchedPoints: allRes.points ?? [],
    matchedPlotNumbers,
    matchedCount: allRes.matchedCount ?? matchedPlotNumbers.length,
    appliedFilter: createEmptyBECMasterFilterState(),
  };
}

function roundWebCoordString(val: number): string {
  return String(Math.round(val * 100000) / 100000);
}

/**
 * Maps live Terra Draw selection geometry into the Web BECMaster filter state:
 * - 1 axis-aligned rectangle -> mode 'bbox' with rounded NW/SE inputs
 * - polygon, circle, freehand lasso, or multiple shapes -> mode 'polygon' with OR-union rings
 * - clearing the last selection shape -> resets only spatial coordinates/rings
 * - non-selection tools (pin, distance ruler) -> leaves existing filter state untouched
 */
export function applyDrawStateToWebFilter(
  current: BECMasterFilterState,
  next: DrawControllerState,
  prevSelectionShapeCount: number
): BECMasterFilterState {
  if (next.selectionShapeCount === 1 && next.isRectangleOnly && next.rectangleBBox) {
    return {
      ...current,
      mode: 'bbox',
      nwLat: roundWebCoordString(next.rectangleBBox.nwLat),
      nwLon: roundWebCoordString(next.rectangleBBox.nwLon),
      seLat: roundWebCoordString(next.rectangleBBox.seLat),
      seLon: roundWebCoordString(next.rectangleBBox.seLon),
      polygons: [],
    };
  }
  if (next.selectionShapeCount > 0 && next.selectionPolygons.length > 0) {
    return {
      ...current,
      mode: 'polygon',
      polygons: sanitizePolygonRings(next.selectionPolygons),
      nwLat: '',
      nwLon: '',
      seLat: '',
      seLon: '',
    };
  }
  if (prevSelectionShapeCount > 0 && next.selectionShapeCount === 0) {
    if (current.mode === 'polygon') {
      return { ...current, polygons: [] };
    }
    if (current.mode === 'bbox') {
      return { ...current, nwLat: '', nwLon: '', seLat: '', seLon: '' };
    }
  }
  return current;
}
