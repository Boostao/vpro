import type { PMTilesManifest, ProjectState } from '../../bindings/github.com/boostao/vpro/app';
import type { ContextSelection } from '../../bindings/github.com/boostao/vpro/app/internal/vprocore/models';
import type { AuthSessionSummary } from '../shell/AuthSignInModal.svelte';
import {
  buildFilterRequestFromState,
  createEmptyBECMasterFilterState,
  fetchBECMasterFilterOptions,
  filterBECMasterPlots,
  hasActiveFilterSelections,
  type BECMasterFilterOptions,
  type BECMasterFilterState,
  type BECMasterMapPoint,
  type WebExplorerUrlState,
} from './webBECMasterFilter';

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
