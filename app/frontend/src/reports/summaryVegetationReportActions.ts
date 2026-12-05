import type {
  SummaryVegetationPreferencesReview,
  VegetationReportService,
} from '../../bindings/github.com/boostao/vpro/app';
import { formatError, type CancellableRead, type ReadRequests } from '../shared/readRequests';
import type { SummaryVegetationPort } from './summaryVegetation';
import type {
  SummaryEnvironmentalLifeformSession,
  SummaryEnvironmentalNumericSession,
  SummaryEnvironmentalSession,
} from './summaryVegetationEnvironmental';
import {
  buildSummaryVegConfiguredPayload,
  type SummaryVegNotificationTracker,
  type SummaryVegToastSink,
} from './summaryVegetationReportModels';

export function createSummaryVegNotificationTracker(): SummaryVegNotificationTracker {
  return {
    lastViewError: '',
    lastPrefReadError: '',
    lastPrefError: '',
    notifiedPrefReceipts: 0,
    lastFieldListReadError: '',
  };
}

export function resolveEffectiveHierarchy(propHierarchy: string, stateHierarchy: string | undefined): string {
  return (
    (propHierarchy && propHierarchy !== 'None' ? propHierarchy : '') ||
    (stateHierarchy && stateHierarchy !== 'None' ? stateHierarchy : '') ||
    'None'
  );
}

export function resolveSummaryVegContextTag(project: string, getEffectiveHierarchy: () => string): string | undefined {
  if (typeof project === 'string' && project) return project;
  const h = getEffectiveHierarchy();
  return typeof h === 'string' && h !== 'None' ? h : undefined;
}

export function initSummaryVegEnvironmentalSession(
  owner: { contextId: string; project: string; projectPath: string; su: string; suPath: string },
  getEffectiveHierarchy: () => string,
  envDesk: {
    summaryEnvironmentalEnabled?: boolean;
    summaryEnvironmentalDesktop?: {
      session?: (owner: {
        contextId: string;
        project: string;
        projectPath: string;
        su: string;
        suPath: string;
      }) => SummaryEnvironmentalSession | SummaryEnvironmentalNumericSession | SummaryEnvironmentalLifeformSession;
    } | null;
  },
  sink: SummaryVegToastSink
): {
  canInspect: boolean;
  session:
    SummaryEnvironmentalSession | SummaryEnvironmentalNumericSession | SummaryEnvironmentalLifeformSession | null;
  error: string;
} {
  const envDesktop = envDesk?.summaryEnvironmentalDesktop ?? null;
  const canInspect = Boolean(
    envDesk?.summaryEnvironmentalEnabled &&
    envDesktop &&
    typeof envDesktop.session === 'function' &&
    owner.contextId &&
    owner.project &&
    owner.projectPath &&
    owner.su &&
    owner.su !== 'None' &&
    owner.su !== 'USysSuTableDynamic' &&
    owner.suPath
  );
  if (!canInspect || !envDesktop?.session) return { canInspect: false, session: null, error: '' };
  try {
    return { canInspect: true, session: envDesktop.session(owner), error: '' };
  } catch (cause) {
    const envErr = `Combined environmental inspection unavailable: ${formatError(cause)}`;
    sink.error('Summary Vegetation environmental inspection unavailable', envErr, {
      category: 'reports',
      source: 'Summary Vegetation',
      contextTag: resolveSummaryVegContextTag(owner.project, getEffectiveHierarchy),
    });
    return { canInspect: true, session: null, error: envErr };
  }
}

export function createSummaryVegServicePort(
  getContextId: () => string,
  reads: ReadRequests,
  vegSvc: Pick<
    typeof VegetationReportService,
    | 'PreviewSummaryVegetation'
    | 'PreviewSummaryVegetationClass'
    | 'PreviewSummaryVegetationGrouped'
    | 'PreviewSummaryVegetationGroupedDisplay'
    | 'PreviewSummaryVegetationConfigured'
    | 'PreviewSummaryVegetationWithPreferences'
  >
): SummaryVegetationPort {
  return {
    preview: (avg, disp) => reads.track(vegSvc.PreviewSummaryVegetation(getContextId(), avg, disp)),
    previewClass: (avg, disp, cls) => reads.track(vegSvc.PreviewSummaryVegetationClass(getContextId(), avg, disp, cls)),
    previewGrouped: (avg, grp) => reads.track(vegSvc.PreviewSummaryVegetationGrouped(getContextId(), avg, grp)),
    previewGroupedDisplay: (avg, grp, disp, cls) =>
      reads.track(vegSvc.PreviewSummaryVegetationGroupedDisplay(getContextId(), avg, grp, disp, cls)),
    previewConfigured: (reqJSON) => reads.track(vegSvc.PreviewSummaryVegetationConfigured(getContextId(), reqJSON)),
    previewWithPreferences: () => reads.track(vegSvc.PreviewSummaryVegetationWithPreferences(getContextId())),
    cancel: () => reads.cancelAll(),
    validationYield: () => new Promise((resolve) => setTimeout(resolve, 0)),
  };
}

export function syncSummaryVegToastState(
  sink: SummaryVegToastSink,
  tracker: SummaryVegNotificationTracker,
  input: {
    viewError: string;
    prefView:
      | {
          receipts?: Array<
            | { kind: 'known'; outcome: { committed: boolean; changed: boolean; errorMessage: string } }
            | { kind: 'unknown'; errorMessage: string }
          >;
          readError?: string;
          error?: string;
        }
      | null
      | undefined;
    fieldListReadError: string;
    contextTag: string | undefined;
  }
): void {
  const opts = { category: 'reports' as const, source: 'Summary Vegetation', contextTag: input.contextTag };
  if (input.viewError && input.viewError !== tracker.lastViewError) {
    sink.error('Summary Vegetation preview failed', input.viewError, opts);
  }
  tracker.lastViewError = input.viewError;

  const pv = input.prefView;
  if (pv) {
    const receipts = pv.receipts ?? [];
    if (receipts.length < tracker.notifiedPrefReceipts) tracker.notifiedPrefReceipts = 0;
    for (let i = tracker.notifiedPrefReceipts; i < receipts.length; i++) {
      const r = receipts[i];
      if (r.kind === 'known') {
        if (r.outcome.committed && !r.outcome.errorMessage) {
          sink.success(
            'Summary Vegetation options saved',
            r.outcome.changed ? 'Saved summary options.' : 'No option changes.',
            opts
          );
        } else if (r.outcome.committed) {
          sink.warning('Summary Vegetation options saved with warning', r.outcome.errorMessage, opts);
          tracker.lastPrefError = r.outcome.errorMessage;
        } else if (r.outcome.errorMessage) {
          sink.error('Summary Vegetation options save failed', r.outcome.errorMessage, opts);
          tracker.lastPrefError = r.outcome.errorMessage;
        } else {
          sink.info('Summary Vegetation options unchanged', 'No option changes were needed.', opts);
        }
      }
    }
    tracker.notifiedPrefReceipts = receipts.length;
    const pvReadErr = pv.readError ?? '';
    if (pvReadErr && pvReadErr !== tracker.lastPrefReadError) {
      sink.error('Summary Vegetation options load failed', pvReadErr, opts);
    }
    tracker.lastPrefReadError = pvReadErr;
    const pvErr = pv.error ?? '';
    if (pvErr && pvErr !== tracker.lastPrefError) {
      sink.error('Summary Vegetation options failed', pvErr, opts);
    }
    tracker.lastPrefError = pvErr;
  }

  if (input.fieldListReadError && input.fieldListReadError !== tracker.lastFieldListReadError) {
    sink.error('Summary Vegetation field list failed', input.fieldListReadError, opts);
  }
  tracker.lastFieldListReadError = input.fieldListReadError;
}

export function normalizeExclusionSummaryPreviewData(raw: unknown): unknown {
  if (!raw || typeof raw !== 'object') return raw;
  const candidate = { ...(raw as Record<string, unknown>) };
  const hasRefs = !!candidate.references && typeof candidate.references === 'object';
  const refShowCommon = hasRefs && Boolean((candidate.references as Record<string, unknown>).showCommon);
  const grouped = typeof candidate.groupAndOrder === 'number' && candidate.groupAndOrder !== 11;
  if (hasRefs) {
    candidate.source = 'literal-normal-su-effective-references';
    candidate.ordering = refShowCommon
      ? 'literal-null-first-layer-species-common'
      : grouped
        ? 'literal-null-first-group-species'
        : 'literal-null-first-layer-species';
  } else {
    candidate.source = grouped ? 'literal-normal-su-grouped' : 'literal-normal-su-layer';
    candidate.ordering = grouped ? 'literal-null-first-group-species' : 'literal-null-first-layer-species';
  }
  return candidate;
}

export async function dispatchSummaryVegPreview(input: {
  sink: SummaryVegToastSink;
  contextTag: string | undefined;
  session: {
    show: (port: SummaryVegetationPort) => Promise<void>;
    showConfigured: (port: SummaryVegetationPort, req: string) => Promise<void>;
    view: () => { error: string };
  };
  port: SummaryVegetationPort;
  unitScope: 'su' | 'hierarchy' | 'none' | 'field';
  unitField: string;
  breakpointPolicy: 'lowest' | 'highest';
  combineVariants: boolean;
  lumpTable: string;
  includeGoldstreamMetadata: boolean;
  viewState: { average: number; display: number; showClass: number; groupAndOrder: number };
  presentationDraft:
    | {
        hierarchyHeader?: boolean;
        combineVariants?: boolean;
        showCommon?: boolean;
        showGuide?: boolean;
        constancy?: boolean;
      }
    | null
    | undefined;
  presentationInitialized: boolean;
  qualityEnforce: boolean;
}): Promise<void> {
  const hierarchyHeaderEnabled = !!input.presentationDraft?.hierarchyHeader;
  const effectiveCombineVariants = input.combineVariants || !!input.presentationDraft?.combineVariants;
  const workbookConstancy = input.presentationInitialized && input.presentationDraft?.constancy === true;
  const useConfigured =
    input.unitScope !== 'su' ||
    hierarchyHeaderEnabled ||
    effectiveCombineVariants ||
    input.lumpTable !== '' ||
    input.includeGoldstreamMetadata ||
    input.qualityEnforce;
  const payload = useConfigured
    ? buildSummaryVegConfiguredPayload({
        unitScope: input.unitScope,
        unitField: input.unitField,
        hierarchyHeaderEnabled,
        breakpointPolicy: input.breakpointPolicy,
        effectiveCombineVariants,
        lumpTable: input.lumpTable,
        average: input.viewState.average,
        display: input.viewState.display,
        showClass: input.viewState.showClass,
        groupAndOrder: input.viewState.groupAndOrder,
        showCommon: !!input.presentationDraft?.showCommon,
        showGuide: !!input.presentationDraft?.showGuide,
        workbookConstancy,
        includeGoldstreamMetadata: input.includeGoldstreamMetadata,
      })
    : '';
  await runSummaryVegPreviewAction(
    input.sink,
    input.contextTag,
    () => (!useConfigured ? input.session.show(input.port) : input.session.showConfigured(input.port, payload)),
    () => input.session.view().error
  );
}

export function syncSummaryVegPrefDraft(
  preferenceView:
    | { initialized?: boolean; draft: { groupBy: string; average: string; display: string; showClass: string } }
    | null
    | undefined,
  viewState: { busy: boolean; groupAndOrder: number; average: number; display: number; showClass: number },
  session: { edit: (avg: number, disp: number, show: number, group: number) => void }
): void {
  if (!preferenceView?.initialized || viewState.busy) return;
  const d = preferenceView.draft;
  const [group, average, display, show] = [
    Number(d.groupBy) + 10,
    Number(d.average),
    Number(d.display),
    Number(d.showClass),
  ];
  if (
    viewState.groupAndOrder !== group ||
    viewState.average !== average ||
    viewState.display !== display ||
    viewState.showClass !== show
  ) {
    session.edit(average, display, show, group);
  }
}

export async function runSummaryVegPrefLoad(input: {
  reads: ReadRequests;
  fetchPrefs: () => CancellableRead<SummaryVegetationPreferencesReview | null>;
  isCurrent: () => boolean;
  applyLoaded: (value: SummaryVegetationPreferencesReview | null) => void;
  rejectRead: (cause: unknown) => void;
  onSyncNotifications: () => void;
  onDone: () => void;
}): Promise<void> {
  try {
    const value = await input.reads.track(input.fetchPrefs());
    if (!input.isCurrent()) return;
    input.applyLoaded(value);
  } catch (cause) {
    if (input.isCurrent()) {
      input.rejectRead(cause);
      input.onSyncNotifications();
    }
  } finally {
    if (input.isCurrent()) input.onDone();
  }
}

export async function discoverSummaryVegLumpNames(
  reads: ReadRequests,
  discover: () => CancellableRead<Array<{ name?: string }> | null | undefined>,
  onNames: (names: string[]) => void,
  onError: (msg: string) => void
): Promise<void> {
  try {
    const discovered = await reads.track(discover());
    onNames(
      Array.from(
        new Set(
          (discovered ?? []).map((item: { name?: string }) => (item?.name ?? '').trim()).filter((n: string) => !!n)
        )
      )
    );
  } catch (cause) {
    onError(formatError(cause));
  }
}

export async function runSummaryVegPreviewAction(
  sink: SummaryVegToastSink,
  contextTag: string | undefined,
  run: () => Promise<void>,
  readError: () => string
): Promise<void> {
  const opts = { category: 'reports' as const, source: 'Summary Vegetation', contextTag };
  try {
    await run();
    const err = readError();
    if (err) sink.error('Summary Vegetation preview failed', err, opts);
  } catch (cause) {
    sink.error('Summary Vegetation preview failed', formatError(cause), opts);
  }
}
