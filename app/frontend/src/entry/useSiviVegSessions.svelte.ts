import { ContextService, PlotEntryService } from '../../bindings/github.com/boostao/vpro/app';
import { ReadRequests } from '../shared/readRequests';
import { firstMatch } from './fs882FormHelpers';
import { SIVICollectedSession } from './siviCollectedSession';
import { SIVICombinedSession } from './siviCombinedSession';
import { SIVICoverSession } from './siviCoverSession';
import { SIVIHeightSession } from './siviHeightSession';
import { SIVIIdentitySession } from './siviIdentitySession';
import type { SiviSessionsDeps } from './siviSessionsApi';
import { SIVISpeciesSession } from './siviSpeciesSession';
import { createSiviVegSessionOps } from './siviVegSessionOps';

export type SiviVegEditorOwner = 'height' | 'cover' | 'combined' | 'collected' | 'species' | 'identity';

export function createSiviVegSessions(
  deps: SiviSessionsDeps,
  bridge: {
    getAnyParentUnsaved: () => boolean;
    refreshChildEditors: (plot: string, owner: SiviVegEditorOwner) => Promise<void>;
  }
) {
  const heightReads = new ReadRequests();
  const coverReads = new ReadRequests();
  const combinedReads = new ReadRequests();
  const collectedReads = new ReadRequests();
  const speciesReads = new ReadRequests();
  const identityReads = new ReadRequests();

  let heightSession: SIVIHeightSession | null = null;
  let heightVer = $state(0);
  let heightPanelOpen = $state(false);
  let coverSession: SIVICoverSession | null = null;
  let coverVer = $state(0);
  let coverPanelOpen = $state(false);
  let coverReading = $state(false);
  let combinedSession: SIVICombinedSession | null = null;
  let combinedVer = $state(0);
  let combinedPanelOpen = $state(false);
  let combinedReading = $state(false);
  let collectedSession: SIVICollectedSession | null = null;
  let collectedVer = $state(0);
  let collectedPanelOpen = $state(false);
  let collectedReading = $state(false);
  let speciesSession: SIVISpeciesSession | null = null;
  let speciesVer = $state(0);
  let speciesPanelOpen = $state(false);
  let speciesReading = $state(false);
  let identitySession: SIVIIdentitySession | null = null;
  let identityVer = $state(0);
  let identityPanelOpen = $state(false);
  let identityReading = $state(false);

  const heightView = $derived.by(() => {
    void heightVer;
    return heightSession?.view() ?? null;
  });
  const heightClose = $derived.by(() => {
    void heightVer;
    return heightSession?.closeState() ?? null;
  });
  const heightUnsaved = $derived(heightClose?.unsaved ?? false);
  const heightBusy = $derived(heightClose?.busy ?? false);
  const coverView = $derived.by(() => {
    void coverVer;
    return coverSession?.view() ?? null;
  });
  const coverClose = $derived.by(() => {
    void coverVer;
    return coverSession?.closeState() ?? null;
  });
  const coverUnsaved = $derived(coverClose?.unsaved ?? false);
  const coverBusy = $derived(coverClose?.busy ?? false);
  const combinedView = $derived.by(() => {
    void combinedVer;
    return combinedSession?.view() ?? null;
  });
  const combinedClose = $derived.by(() => {
    void combinedVer;
    return combinedSession?.closeState() ?? null;
  });
  const combinedUnsaved = $derived(combinedClose?.unsaved ?? false);
  const combinedBusy = $derived(combinedClose?.busy ?? false);
  const collectedView = $derived.by(() => {
    void collectedVer;
    return collectedSession?.view() ?? null;
  });
  const collectedClose = $derived.by(() => {
    void collectedVer;
    return collectedSession?.closeState() ?? null;
  });
  const collectedUnsaved = $derived(collectedClose?.unsaved ?? false);
  const collectedBusy = $derived(collectedClose?.busy ?? false);
  const speciesView = $derived.by(() => {
    void speciesVer;
    return speciesSession?.view() ?? null;
  });
  const speciesClose = $derived.by(() => {
    void speciesVer;
    return speciesSession?.closeState() ?? null;
  });
  const speciesUnsaved = $derived(speciesClose?.unsaved ?? false);
  const speciesBusy = $derived(speciesClose?.busy ?? false);
  const identityView = $derived.by(() => {
    void identityVer;
    return identitySession?.view() ?? null;
  });
  const identityClose = $derived.by(() => {
    void identityVer;
    return identitySession?.closeState() ?? null;
  });
  const identityUnsaved = $derived(identityClose?.unsaved ?? false);
  const identityBusy = $derived(identityClose?.busy ?? false);

  const anyChildUnsaved = $derived(
    heightUnsaved || coverUnsaved || combinedUnsaved || collectedUnsaved || speciesUnsaved || identityUnsaved
  );
  const anyVegBusy = $derived(heightBusy || combinedBusy || coverBusy || collectedBusy || speciesBusy || identityBusy);

  function childPanelDisabled(peerSiviUnsaved: boolean, viewBlocked: boolean): boolean {
    return (
      deps.getChildParentDisabled() ||
      peerSiviUnsaved ||
      deps.getOrdinaryChildPeerUnsaved() ||
      deps.getHeaderValidationCount() > 0 ||
      viewBlocked
    );
  }
  const heightEditingDisabled = $derived(
    childPanelDisabled(
      coverUnsaved || combinedUnsaved || collectedUnsaved || speciesUnsaved || identityUnsaved,
      heightView?.blocked ?? false
    )
  );
  const coverEditingDisabled = $derived(
    childPanelDisabled(
      heightUnsaved || combinedUnsaved || collectedUnsaved || speciesUnsaved || identityUnsaved,
      coverView?.blocked ?? false
    )
  );
  const combinedEditingDisabled = $derived(
    childPanelDisabled(
      heightUnsaved || coverUnsaved || collectedUnsaved || speciesUnsaved || identityUnsaved,
      combinedView?.blocked ?? false
    )
  );
  const collectedEditingDisabled = $derived(
    childPanelDisabled(
      heightUnsaved || coverUnsaved || combinedUnsaved || speciesUnsaved || identityUnsaved,
      collectedView?.blocked ?? false
    )
  );
  const speciesEditingDisabled = $derived(
    childPanelDisabled(
      heightUnsaved || coverUnsaved || combinedUnsaved || collectedUnsaved || identityUnsaved,
      speciesView?.blocked ?? false
    )
  );
  const identityEditingDisabled = $derived(
    childPanelDisabled(
      heightUnsaved || coverUnsaved || combinedUnsaved || collectedUnsaved || speciesUnsaved,
      identityView?.blocked ?? false
    )
  );

  function setPresentation(extended: boolean) {
    for (const s of [heightSession, coverSession, combinedSession, collectedSession, speciesSession, identitySession]) {
      s?.presentation(extended);
    }
  }

  function closeOtherVegPanels(keep: SiviVegEditorOwner) {
    heightPanelOpen = keep === 'height';
    coverPanelOpen = keep === 'cover';
    combinedPanelOpen = keep === 'combined';
    collectedPanelOpen = keep === 'collected';
    speciesPanelOpen = keep === 'species';
    identityPanelOpen = keep === 'identity';
  }

  const ops = createSiviVegSessionOps({
    deps,
    getAnyParentUnsaved: bridge.getAnyParentUnsaved,
    closeOtherVegPanels,
    getHeightSession: () => heightSession,
    getHeightPanelOpen: () => heightPanelOpen,
    setHeightPanelOpen: (v) => {
      heightPanelOpen = v;
    },
    getHeightView: () => heightView,
    getHeightUnsaved: () => heightUnsaved,
    getHeightEditingDisabled: () => heightEditingDisabled,
    getCoverSession: () => coverSession,
    getCoverPanelOpen: () => coverPanelOpen,
    setCoverPanelOpen: (v) => {
      coverPanelOpen = v;
    },
    setCoverReading: (v) => {
      coverReading = v;
    },
    getCoverView: () => coverView,
    getCoverUnsaved: () => coverUnsaved,
    getCoverEditingDisabled: () => coverEditingDisabled,
    getCombinedSession: () => combinedSession,
    getCombinedPanelOpen: () => combinedPanelOpen,
    setCombinedPanelOpen: (v) => {
      combinedPanelOpen = v;
    },
    setCombinedReading: (v) => {
      combinedReading = v;
    },
    getCombinedView: () => combinedView,
    getCombinedUnsaved: () => combinedUnsaved,
    getCombinedEditingDisabled: () => combinedEditingDisabled,
    getCollectedSession: () => collectedSession,
    getCollectedPanelOpen: () => collectedPanelOpen,
    setCollectedPanelOpen: (v) => {
      collectedPanelOpen = v;
    },
    setCollectedReading: (v) => {
      collectedReading = v;
    },
    getCollectedView: () => collectedView,
    getCollectedUnsaved: () => collectedUnsaved,
    getCollectedEditingDisabled: () => collectedEditingDisabled,
    getSpeciesSession: () => speciesSession,
    getSpeciesPanelOpen: () => speciesPanelOpen,
    setSpeciesPanelOpen: (v) => {
      speciesPanelOpen = v;
    },
    setSpeciesReading: (v) => {
      speciesReading = v;
    },
    getSpeciesView: () => speciesView,
    getSpeciesUnsaved: () => speciesUnsaved,
    getSpeciesEditingDisabled: () => speciesEditingDisabled,
    getIdentitySession: () => identitySession,
    getIdentityPanelOpen: () => identityPanelOpen,
    setIdentityPanelOpen: (v) => {
      identityPanelOpen = v;
    },
    setIdentityReading: (v) => {
      identityReading = v;
    },
    getIdentityView: () => identityView,
    getIdentityUnsaved: () => identityUnsaved,
    getIdentityEditingDisabled: () => identityEditingDisabled,
  });
  const {
    heightOperation,
    coverOperation,
    combinedOperation,
    collectedOperation,
    speciesOperation,
    identityOperation,
  } = ops;

  function blockedLoadReason(): string | null {
    return firstMatch<string>([
      [
        () => Boolean(heightSession && (heightSession.closeState().unsaved || heightSession.closeState().busy)),
        'SIVI drafts or operations must finish or be explicitly undone before replacing their plot owner.',
      ],
      [
        () => Boolean(coverSession && (coverSession.closeState().unsaved || coverSession.closeState().busy)),
        'SIVI cover drafts or operations must finish or be explicitly undone before replacing their plot owner.',
      ],
      [
        () => Boolean(combinedSession && (combinedSession.closeState().unsaved || combinedSession.closeState().busy)),
        'Combined SIVI drafts or operations must finish or be explicitly undone before replacing their plot owner.',
      ],
      [
        () =>
          Boolean(collectedSession && (collectedSession.closeState().unsaved || collectedSession.closeState().busy)),
        'SIVI Collected drafts or operations must finish or be explicitly undone before replacing their plot owner.',
      ],
      [
        () => Boolean(speciesSession && (speciesSession.closeState().unsaved || speciesSession.closeState().busy)),
        'SIVI Species drafts or operations must finish or be explicitly undone before replacing their plot owner.',
      ],
      [
        () => Boolean(identitySession && (identitySession.closeState().unsaved || identitySession.closeState().busy)),
        'SIVI ID drafts or operations must finish or be explicitly undone before replacing their plot owner.',
      ],
    ]);
  }

  function resetForPlot() {
    for (const s of [heightSession, coverSession, combinedSession, collectedSession, speciesSession, identitySession]) {
      s?.dispose();
    }
    heightSession = null;
    coverSession = null;
    combinedSession = null;
    collectedSession = null;
    speciesSession = null;
    identitySession = null;
    for (const r of [heightReads, coverReads, combinedReads, collectedReads, speciesReads, identityReads])
      r.cancelAll();
    heightVer += 1;
    coverVer += 1;
    combinedVer += 1;
    collectedVer += 1;
    speciesVer += 1;
    identityVer += 1;
    heightPanelOpen = false;
    coverPanelOpen = false;
    combinedPanelOpen = false;
    collectedPanelOpen = false;
    speciesPanelOpen = false;
    identityPanelOpen = false;
  }

  function initForLoadedPlot(plot: string, extendedShrubs: boolean) {
    const cid = deps.contextId;
    heightSession = new SIVIHeightSession(
      plot,
      {
        read: (ext) => heightReads.track(ContextService.GetSIVIVegetation(cid, plot, ext)),
        save: (ext, rev, ed) => ContextService.SaveSIVIHeights(cid, plot, ext, rev, ed),
        restore: (hId, act) => ContextService.RestoreSIVIHeights(cid, plot, hId, act),
        refreshParent: () => bridge.refreshChildEditors(plot, 'height'),
      },
      () => {
        heightVer += 1;
      },
      extendedShrubs,
      true
    );
    coverSession = new SIVICoverSession(
      plot,
      {
        read: (ext) => coverReads.track(PlotEntryService.GetSIVICoverOriginal(cid, plot, ext)),
        save: (ext, req) => PlotEntryService.SaveSIVICoverReviewed(cid, plot, ext, req),
        restore: (hId, act) => PlotEntryService.RestoreSIVICoverReviewed(cid, plot, hId, act),
        refreshParent: () => bridge.refreshChildEditors(plot, 'cover'),
      },
      () => {
        coverVer += 1;
      },
      extendedShrubs,
      true
    );
    combinedSession = new SIVICombinedSession(
      plot,
      {
        read: (ext) => combinedReads.track(PlotEntryService.GetSIVICombinedOriginal(cid, plot, ext)),
        save: (ext, req) => PlotEntryService.SaveSIVICombinedReviewed(cid, plot, ext, req),
        restore: (hId, act) => PlotEntryService.RestoreSIVICombinedReviewed(cid, plot, hId, act),
        refreshParent: () => bridge.refreshChildEditors(plot, 'combined'),
      },
      () => {
        combinedVer += 1;
      },
      extendedShrubs,
      true
    );
    collectedSession = new SIVICollectedSession(
      plot,
      {
        read: (ext) => collectedReads.track(PlotEntryService.GetSIVICollectedOriginal(cid, plot, ext)),
        save: (ext, req) => PlotEntryService.SaveSIVICollectedReviewed(cid, plot, ext, req),
        restore: (hId, act) => PlotEntryService.RestoreSIVICollectedReviewed(cid, plot, hId, act),
        refreshParent: () => bridge.refreshChildEditors(plot, 'collected'),
      },
      () => {
        collectedVer += 1;
      },
      extendedShrubs,
      true
    );
    const project = deps.getActiveProject();
    if (!project) throw new Error('SIVI Species requires the active owned project before creating its editor.');
    speciesSession = new SIVISpeciesSession(
      { contextId: cid, project, plot },
      {
        read: async (ext) => {
          const [orig, refs] = await Promise.all([
            speciesReads.track(PlotEntryService.GetSIVISpeciesOriginal(cid, plot, ext)),
            speciesReads.track(PlotEntryService.GetSIVISpeciesReferences(cid, plot)),
          ]);
          return { original: orig, references: refs };
        },
        save: (ext, req) => PlotEntryService.SaveSIVISpeciesReviewed(cid, plot, ext, req),
        restore: (hId, act) => PlotEntryService.RestoreSIVISpeciesReviewed(cid, plot, hId, act),
        refreshParent: () => bridge.refreshChildEditors(plot, 'species'),
      },
      () => {
        speciesVer += 1;
      },
      extendedShrubs,
      true
    );
    identitySession = new SIVIIdentitySession(
      plot,
      {
        read: (ext) => identityReads.track(PlotEntryService.GetSIVIIdentityOriginal(cid, plot, ext)),
        save: (ext, req) => PlotEntryService.SaveSIVIIdentityReviewed(cid, plot, ext, req),
        restore: (hId, act) => PlotEntryService.RestoreSIVIIdentityReviewed(cid, plot, hId, act),
        refreshParent: () => bridge.refreshChildEditors(plot, 'identity'),
      },
      () => {
        identityVer += 1;
      },
      extendedShrubs,
      true
    );
    heightVer += 1;
    coverVer += 1;
    combinedVer += 1;
    collectedVer += 1;
    speciesVer += 1;
    identityVer += 1;
  }

  function saveDraftHandler(): (() => Promise<void | boolean>) | null {
    return firstMatch<() => Promise<void | boolean>>([
      [() => heightUnsaved, () => heightOperation('save')],
      [() => coverUnsaved, () => coverOperation('save')],
      [() => combinedUnsaved, () => combinedOperation('save')],
      [() => collectedUnsaved, () => collectedOperation('save')],
      [() => speciesUnsaved, () => speciesOperation('save')],
      [() => identityUnsaved, () => identityOperation('save')],
    ]);
  }

  function undoDraftHandler(): (() => void) | null {
    return firstMatch<() => void>([
      [() => heightUnsaved, () => void heightOperation('undo')],
      [() => coverUnsaved, () => void coverOperation('undo')],
      [() => combinedUnsaved, () => void combinedOperation('undo')],
      [() => collectedUnsaved, () => void collectedOperation('undo')],
      [() => speciesUnsaved, () => void speciesOperation('undo')],
      [() => identityUnsaved, () => void identityOperation('undo')],
    ]);
  }

  function lockBlockedReason(): string | null {
    return firstMatch<string>([
      [
        () => heightUnsaved,
        'SIVI heights or unresolved acknowledgements must be saved or explicitly undone before changing the plot lock.',
      ],
      [
        () => coverUnsaved,
        'SIVI covers or unresolved acknowledgements must be saved or explicitly undone before changing the plot lock.',
      ],
      [
        () => combinedUnsaved,
        'Combined SIVI drafts or unresolved acknowledgements must be saved or explicitly undone before changing the plot lock.',
      ],
      [
        () => collectedUnsaved,
        'SIVI Collected or unresolved acknowledgements must be saved or explicitly undone before changing the plot lock.',
      ],
      [
        () => speciesUnsaved,
        'SIVI Species or unresolved acknowledgements must be saved or explicitly undone before changing the plot lock.',
      ],
      [
        () => identityUnsaved,
        'SIVI IDs or unresolved acknowledgements must be saved or explicitly undone before changing the plot lock.',
      ],
    ]);
  }

  function getSessions() {
    return {
      height: heightSession,
      cover: coverSession,
      combined: combinedSession,
      collected: collectedSession,
      species: speciesSession,
      identity: identitySession,
    };
  }

  function getDisposeParts() {
    return {
      sessions: {
        siviSession: heightSession,
        siviCoverSession: coverSession,
        siviCombinedSession: combinedSession,
        siviCollectedSession: collectedSession,
        siviSpeciesSession: speciesSession,
        siviIdentitySession: identitySession,
      },
      reads: {
        siviReads: heightReads,
        siviCoverReads: coverReads,
        siviCombinedReads: combinedReads,
        siviCollectedReads: collectedReads,
        siviSpeciesReads: speciesReads,
        siviIdentityReads: identityReads,
      },
    };
  }

  return {
    get heightPanelOpen() {
      return heightPanelOpen;
    },
    get heightView() {
      return heightView;
    },
    get heightClose() {
      return heightClose;
    },
    get heightUnsaved() {
      return heightUnsaved;
    },
    get heightEditingDisabled() {
      return heightEditingDisabled;
    },
    get coverPanelOpen() {
      return coverPanelOpen;
    },
    get coverView() {
      return coverView;
    },
    get coverClose() {
      return coverClose;
    },
    get coverUnsaved() {
      return coverUnsaved;
    },
    get coverBusy() {
      return coverBusy;
    },
    get coverReading() {
      return coverReading;
    },
    get coverEditingDisabled() {
      return coverEditingDisabled;
    },
    get combinedPanelOpen() {
      return combinedPanelOpen;
    },
    get combinedView() {
      return combinedView;
    },
    get combinedClose() {
      return combinedClose;
    },
    get combinedUnsaved() {
      return combinedUnsaved;
    },
    get combinedBusy() {
      return combinedBusy;
    },
    get combinedReading() {
      return combinedReading;
    },
    get combinedEditingDisabled() {
      return combinedEditingDisabled;
    },
    get collectedPanelOpen() {
      return collectedPanelOpen;
    },
    get collectedView() {
      return collectedView;
    },
    get collectedClose() {
      return collectedClose;
    },
    get collectedUnsaved() {
      return collectedUnsaved;
    },
    get collectedBusy() {
      return collectedBusy;
    },
    get collectedReading() {
      return collectedReading;
    },
    get collectedEditingDisabled() {
      return collectedEditingDisabled;
    },
    get speciesPanelOpen() {
      return speciesPanelOpen;
    },
    get speciesView() {
      return speciesView;
    },
    get speciesClose() {
      return speciesClose;
    },
    get speciesUnsaved() {
      return speciesUnsaved;
    },
    get speciesBusy() {
      return speciesBusy;
    },
    get speciesReading() {
      return speciesReading;
    },
    get speciesEditingDisabled() {
      return speciesEditingDisabled;
    },
    get identityPanelOpen() {
      return identityPanelOpen;
    },
    get identityView() {
      return identityView;
    },
    get identityClose() {
      return identityClose;
    },
    get identityUnsaved() {
      return identityUnsaved;
    },
    get identityBusy() {
      return identityBusy;
    },
    get identityReading() {
      return identityReading;
    },
    get identityEditingDisabled() {
      return identityEditingDisabled;
    },
    get anyChildUnsaved() {
      return anyChildUnsaved;
    },
    get anyVegBusy() {
      return anyVegBusy;
    },
    setPresentation,
    ...ops,
    cancelCoverRead: () => coverReads.cancelAll(),
    cancelCombinedRead: () => combinedReads.cancelAll(),
    cancelCollectedRead: () => collectedReads.cancelAll(),
    cancelSpeciesRead: () => speciesReads.cancelAll(),
    cancelIdentityRead: () => identityReads.cancelAll(),
    blockedLoadReason,
    resetForPlot,
    initForLoadedPlot,
    saveDraftHandler,
    undoDraftHandler,
    lockBlockedReason,
    getSessions,
    getDisposeParts,
  };
}

export type SiviVegSessionsController = ReturnType<typeof createSiviVegSessions>;
