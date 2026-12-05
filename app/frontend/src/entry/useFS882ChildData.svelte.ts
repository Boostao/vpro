import {
  ContextService,
  type HumusRecord,
  type MineralRecord,
  type OrdinaryAuditReadEntry,
  type OtherRecord,
  type VegRecord,
} from '../../bindings/github.com/boostao/vpro/app';
import type { PlotBundle } from '../../bindings/github.com/boostao/vpro/app/internal/vprocore/models';
import { formatError } from '../shared/readRequests';
import { invalidatePlotBundle } from './entryReferenceCache';
import { childOperationImpl } from './fs882FormChildren';
import { buildDirectSourceChildWrite, projectSourceRows, type FS882ChildCapabilities } from './fs882FormHelpers';
import { executeChildDataLoad, normalizePlotBundleChildren } from './fs882FormLoadSave';
import { createChildImpl } from './fs882FormVegDrafts';
import type { FS882ChildWorkflowsDeps } from './fs882ChildWorkflowsApi';

export function createFS882ChildData(
  deps: FS882ChildWorkflowsDeps,
  bridge: {
    getOtherEditingDisabled: () => boolean;
    getOtherUnsaved: () => boolean;
    getSoilEditingDisabled: () => boolean;
    getSoilUnsaved: () => boolean;
  }
) {
  const ordinarySoilUnavailable: string | null = null;
  const ordinaryVegetationUnavailable: string | null = null;

  let auditRequest = 0;

  let vegList = $state<VegRecord[]>([]);
  let humusList = $state<HumusRecord[]>([]);
  let mineralList = $state<MineralRecord[]>([]);
  let otherList = $state<OtherRecord[]>([]);
  let auditList = $state<OrdinaryAuditReadEntry[]>([]);
  let auditLoadedForPlot = $state<string | null>(null);
  let auditBusy = $state(false);
  let vegetationReadUnavailable = $state<string | null>(null);
  let historicalSoilUnavailable = $state<string | null>(null);
  let childCapabilities = $state<FS882ChildCapabilities>({ Veg: {}, Humus: {}, Mineral: {}, Other: {} });
  let childRevision = $state(0);
  let newChild = $state<'humus' | 'mineral' | 'other' | null>(null);

  const totalTreeCover = $derived(
    vegetationReadUnavailable
      ? null
      : Math.min(
          99,
          vegList.reduce(
            (s, r) =>
              s + Math.min(99, r.totalA != null ? r.totalA : (r.cover1 || 0) + (r.cover2 || 0) + (r.cover3 || 0)),
            0
          )
        )
  );
  const totalShrubCover = $derived(
    vegetationReadUnavailable
      ? null
      : Math.min(
          99,
          vegList.reduce(
            (s, r) =>
              s +
              Math.min(
                99,
                r.totalB != null
                  ? r.totalB
                  : (r.cover4 || 0) + (r.cover5 || 0) + (r.cover5a || 0) + (r.cover5b || 0) + (r.cover5c || 0)
              ),
            0
          )
        )
  );
  const totalHerbCover = $derived(
    vegetationReadUnavailable
      ? null
      : Math.min(
          99,
          vegList.reduce((s, r) => s + Math.min(99, r.cover6 || 0), 0)
        )
  );
  const totalMossCover = $derived(
    vegetationReadUnavailable
      ? null
      : Math.min(
          99,
          vegList.reduce((s, r) => s + Math.min(99, r.cover7 || 0), 0)
        )
  );

  function sourceRows(name: string) {
    return projectSourceRows(name, { vegList, humusList, mineralList, otherList, childCapabilities });
  }

  function applyBundleChildren(bundle: PlotBundle, cachedChildCaps?: FS882ChildCapabilities): FS882ChildCapabilities {
    const outcome = normalizePlotBundleChildren(bundle, {
      ordinaryVegetationUnavailable,
      ordinarySoilUnavailable,
      cachedChildCapabilities: cachedChildCaps,
    });
    childCapabilities = outcome.childCapabilities;
    vegList = outcome.vegList;
    vegetationReadUnavailable = outcome.vegetationReadUnavailable;
    historicalSoilUnavailable = outcome.historicalSoilUnavailable;
    humusList = outcome.humusList;
    mineralList = outcome.mineralList;
    otherList = outcome.otherList;
    auditList = [];
    auditLoadedForPlot = null;
    childRevision += 1;
    return outcome.childCapabilities;
  }

  function invalidateAuditForPlot() {
    auditLoadedForPlot = null;
  }

  function bumpChildRevision() {
    childRevision += 1;
  }

  async function loadAuditEntries(p: string, force = false) {
    if (!p) return;
    if (!force && auditLoadedForPlot === p) return;
    const request = deps.getLoadRequest();
    const currentAuditReq = ++auditRequest;
    auditBusy = true;
    try {
      const rows = await deps.reads.track(deps.plotService.ListAuditReadEntries(p));
      if (request !== deps.getLoadRequest() || currentAuditReq !== auditRequest) return;
      auditList = rows ?? [];
      auditLoadedForPlot = p;
      childRevision += 1;
    } catch (e) {
      if (request === deps.getLoadRequest() && currentAuditReq === auditRequest) {
        deps.setError(`Audit trail could not be loaded: ${formatError(e)}`);
      }
    } finally {
      if (request === deps.getLoadRequest() && currentAuditReq === auditRequest) {
        auditBusy = false;
      }
    }
  }

  async function loadChildData(p: string, opts?: { includeAudit?: boolean }) {
    const request = deps.getLoadRequest();
    const includeAudit = opts?.includeAudit ?? Boolean(deps.isAuditTabActive?.());
    const outcome = await executeChildDataLoad({
      ordinaryVegetationUnavailable,
      ordinarySoilUnavailable,
      siviIdentityEnabled: true,
      includeAudit,
      readVegetationAvailability: () =>
        deps.reads.track(ContextService.GetVegetationReadAvailability(deps.contextId, p)),
      listVegRecords: () => deps.reads.track(deps.plotService.ListVegRecords(p)),
      listHumusRecords: () => deps.reads.track(deps.plotService.ListHumusRecords(p)),
      listMineralRecords: () => deps.reads.track(deps.plotService.ListMineralRecords(p)),
      listOtherRecords: () => deps.reads.track(deps.plotService.ListOtherRecords(p)),
      listAuditReadEntries: () => deps.reads.track(deps.plotService.ListAuditReadEntries(p)),
      getVegCaps: () => deps.reads.track(deps.plotService.GetChildCapabilities('Veg')),
      getHumusCaps: () => deps.reads.track(deps.plotService.GetChildCapabilities('Humus')),
      getMineralCaps: () => deps.reads.track(deps.plotService.GetChildCapabilities('Mineral')),
      getOtherCaps: () => deps.reads.track(deps.plotService.GetChildCapabilities('Other')),
    });
    if (request !== deps.getLoadRequest()) return;
    childCapabilities = outcome.childCapabilities;
    vegList = outcome.vegList;
    vegetationReadUnavailable = outcome.vegetationReadUnavailable;
    historicalSoilUnavailable = outcome.historicalSoilUnavailable;
    humusList = outcome.humusList;
    mineralList = outcome.mineralList;
    otherList = outcome.otherList;
    auditList = outcome.auditList;
    auditLoadedForPlot = includeAudit ? p : null;
    childRevision += 1;
  }

  function noteChildWrite(plot: string) {
    invalidatePlotBundle(deps.contextId, plot);
    auditLoadedForPlot = null;
    deps.onChildWrite?.(plot);
  }

  function childOperation(operation: () => Promise<void>) {
    const plot = deps.getDraft().plotNumber;
    return childOperationImpl(
      {
        busy: deps.getBusy(),
        headerWorkflowBusy: deps.getHeaderWorkflowBusy(),
        capabilitiesReady: deps.getCapabilitiesReady(),
        locked: deps.getDraft().locked,
        hasOriginal: Boolean(deps.getOriginal()),
        plotNumber: plot,
        dirty: deps.getDirty(),
        childUnsaved: deps.getChildUnsaved(),
        setBusy: deps.setBusy,
        setError: deps.setError,
        appendError: deps.appendError,
        setSuccess: deps.setSuccess,
        invalidateCapabilities: deps.invalidateCapabilities,
        loadChildData,
      },
      async () => {
        await operation();
        noteChildWrite(plot);
      }
    );
  }

  async function editSourceChild(name: string, id: number, column: string, raw: string) {
    if (ordinaryVegetationUnavailable && name.startsWith('SubVeg')) {
      deps.setError(ordinaryVegetationUnavailable);
      return;
    }
    const soilUnavailable = ordinarySoilUnavailable ?? historicalSoilUnavailable;
    if (soilUnavailable && (name === 'SoilHumusXL' || name === 'SoilMineralXL')) {
      deps.setError(soilUnavailable);
      return;
    }
    try {
      if (name.startsWith('SubVeg') && column.toLowerCase() === 'species') {
        throw new Error(
          'Species requires the source-list draft workflow; unrestricted source-grid edits are unavailable.'
        );
      }
      await childOperation(
        buildDirectSourceChildWrite(
          name,
          id,
          column,
          raw,
          { vegList, humusList, mineralList, otherList },
          deps.plotService
        )
      );
    } catch (cause) {
      deps.setError(`Child input failed: ${formatError(cause)}`);
    }
  }

  function openNewChild(kind: 'humus' | 'mineral' | 'other') {
    if (
      kind === 'other'
        ? bridge.getOtherEditingDisabled() || bridge.getOtherUnsaved()
        : bridge.getSoilEditingDisabled() || bridge.getSoilUnsaved()
    ) {
      deps.setError('Save or cancel drafts and wait for an unlocked, available child workflow before adding a row.');
      return;
    }
    deps.setError(null);
    newChild = kind;
  }

  async function deleteSourceChild(name: string, id: number) {
    const childEditingDisabled = deps.getChildParentDisabled() || deps.getChildUnsaved();
    if (childEditingDisabled || (name.startsWith('Soil') && bridge.getSoilEditingDisabled())) {
      deps.setError('Save or cancel drafts and wait for an unlocked, available child workflow before deleting a row.');
      return;
    }
    if (!window.confirm(`Delete this ${name} record?`)) return;
    const plot = deps.getDraft().plotNumber;
    if (name.startsWith('SubVeg')) await childOperation(() => deps.plotService.DeleteVegRecord(plot, id));
    else if (name === 'SoilHumusXL') await childOperation(() => deps.plotService.DeleteHumusRecord(plot, id));
    else if (name === 'SoilMineralXL') await childOperation(() => deps.plotService.DeleteMineralRecord(plot, id));
    else if (name === 'SubOtherXL') await childOperation(() => deps.plotService.DeleteOtherRecord(plot, id));
    else deps.setError(`Deletion is not migrated for ${name}.`);
  }

  async function createChild(first: string, second: string) {
    const soilUnavailable = ordinarySoilUnavailable ?? historicalSoilUnavailable;
    await createChildImpl({
      kind: newChild,
      first,
      second,
      plotNumber: deps.getDraft().plotNumber,
      soilUnavailable,
      setError: deps.setError,
      clearNewChild: () => {
        newChild = null;
      },
      childOperation,
      SaveHumusRecord: (r) => deps.plotService.SaveHumusRecord(r),
      SaveMineralRecord: (r) => deps.plotService.SaveMineralRecord(r),
      SaveOtherRecord: (r) => deps.plotService.SaveOtherRecord(r),
    });
  }

  function resetForPlot() {
    newChild = null;
    vegList = [];
    vegetationReadUnavailable = null;
    historicalSoilUnavailable = null;
    humusList = [];
    mineralList = [];
    otherList = [];
    auditList = [];
    auditLoadedForPlot = null;
    auditBusy = false;
    auditRequest += 1;
  }

  function disposeAll() {
    auditRequest += 1;
  }

  return {
    ordinarySoilUnavailable,
    ordinaryVegetationUnavailable,
    get vegList() {
      return vegList;
    },
    set vegList(v: VegRecord[]) {
      vegList = v;
    },
    get humusList() {
      return humusList;
    },
    get mineralList() {
      return mineralList;
    },
    get otherList() {
      return otherList;
    },
    get auditList() {
      return auditList;
    },
    get auditBusy() {
      return auditBusy;
    },
    get auditLoadedForPlot() {
      return auditLoadedForPlot;
    },
    get childCapabilities() {
      return childCapabilities;
    },
    get childRevision() {
      return childRevision;
    },
    set childRevision(v: number) {
      childRevision = v;
    },
    get vegetationReadUnavailable() {
      return vegetationReadUnavailable;
    },
    get historicalSoilUnavailable() {
      return historicalSoilUnavailable;
    },
    set historicalSoilUnavailable(v: string | null) {
      historicalSoilUnavailable = v;
    },
    get newChild() {
      return newChild;
    },
    set newChild(v: 'humus' | 'mineral' | 'other' | null) {
      newChild = v;
    },
    get totalTreeCover() {
      return totalTreeCover;
    },
    get totalShrubCover() {
      return totalShrubCover;
    },
    get totalHerbCover() {
      return totalHerbCover;
    },
    get totalMossCover() {
      return totalMossCover;
    },
    sourceRows,
    applyBundleChildren,
    invalidateAuditForPlot,
    bumpChildRevision,
    loadAuditEntries,
    loadChildData,
    noteChildWrite,
    childOperation,
    editSourceChild,
    openNewChild,
    deleteSourceChild,
    createChild,
    resetForPlot,
    disposeAll,
  };
}

export type FS882ChildDataController = ReturnType<typeof createFS882ChildData>;
