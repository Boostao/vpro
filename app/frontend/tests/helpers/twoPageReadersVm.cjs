let cachedTwoPageDeps = null;

function getTwoPageDeps(loadTypeScript) {
  if (cachedTwoPageDeps) return cachedTwoPageDeps;
  cachedTwoPageDeps = {
    ...loadTypeScript('entry/twoPageEntryOps.ts', {
      './twoPageEntrySession': { TwoPageEntrySession: class {} },
    }),
    twoPageEntryCell: (original, column) => {
      if (!original?.columns || !original?.rows?.[0]?.cells) {
        return original?.[column] ?? { storage: 'null', text: null, integer: null, real: null, blobHex: null };
      }
      const idx = original.columns.findIndex((c) => c.name === column);
      return idx >= 0
        ? original.rows[0].cells[idx]
        : { storage: 'null', text: null, integer: null, real: null, blobHex: null };
    },
  };
  return cachedTwoPageDeps;
}

function attachTwoPageReadersVm(context, values, formatError) {
  if (values && Object.prototype.hasOwnProperty.call(values, 'readers') && values.readers) return;
  const hasPeerError = () =>
    context.sessions
      ? [...context.sessions.values()].some((p) => Boolean(p?.view?.()?.error || p?.view?.()?.referenceError))
      : false;
  const getVegScope = () =>
    context.vegetationScope ?? {
      projectPath: context.sourceProjectPath ?? '',
      su: context.vegetationTableSU ?? '',
      suPath: context.vegetationTableSUPath ?? '',
    };
  const vegScopeInvalid = () => {
    const s = getVegScope();
    return !s.projectPath || !s.su || (s.su !== 'None' && !s.suPath);
  };
  const getDraft = () =>
    typeof context.actions?.getDraftState === 'function'
      ? context.actions.getDraftState()
      : typeof context.getDraftState === 'function'
        ? context.getDraftState()
        : (context.close ?? { unsaved: false, busy: false, blocked: false, error: null });
  const draftOrChildBlocked = () => {
    const d = getDraft();
    return Boolean(
      context.sourceBlocked ||
        context.childBlocked ||
        d.unsaved ||
        d.busy ||
        d.blocked ||
        d.error ||
        hasPeerError()
    );
  };
  const assertParentFree = (mode) => {
    const suffix =
      mode === 'operation'
        ? ''
        : mode === 'field'
          ? ' owns the parent; no field was staged.'
          : mode === 'project'
            ? ' owns the parent; no ProjectID was staged.'
            : ' owns the parent; no literal draft was acknowledged.';
    if (mode === 'operation') {
      if (context.profilingOpen) throw new Error('Finish the owned profile review before parent operations.');
      if (context.projectMetadataOpen) throw new Error('Finish the owned project metadata review before parent operations.');
      if (context.environmentTableOpen) throw new Error('Finish the owned environment table review before parent operations.');
      if (context.vegetationTableOpen) throw new Error('Finish the owned vegetation table review before parent operations.');
      if (context.googleEarthOpen) throw new Error('Finish the owned saved-plot KML review before parent operations.');
      if (context.auditOpen) throw new Error('Finish the owned source audit review before parent operations.');
      if (context.externalOpen) throw new Error('Finish the retained source transfer and explicit refresh before parent operations.');
      return;
    }
    if (context.profilingOpen) throw new Error(`Plot Profiling${suffix}`);
    if (context.projectMetadataOpen) throw new Error(`Project metadata${suffix}`);
    if (context.environmentTableOpen) throw new Error(`Environment table${suffix}`);
    if (context.vegetationTableOpen) throw new Error(`Vegetation table${suffix}`);
    if (context.googleEarthOpen) throw new Error(`Saved-plot KML${suffix}`);
    if (context.auditOpen) throw new Error(`Source audit${suffix}`);
    if (context.externalOpen) throw new Error(`Source transfer${suffix}`);
  };

  context.readers = {
    get externalOpen() { return Boolean(context.externalOpen); },
    set externalOpen(v) { context.externalOpen = v; },
    get auditOpen() { return Boolean(context.auditOpen); },
    set auditOpen(v) { context.auditOpen = v; },
    get auditBusy() { return Boolean(context.auditBusy); },
    set auditBusy(v) { context.auditBusy = v; },
    get googleEarthOpen() { return Boolean(context.googleEarthOpen); },
    set googleEarthOpen(v) { context.googleEarthOpen = v; },
    get googleEarthBusy() { return Boolean(context.googleEarthBusy); },
    set googleEarthBusy(v) { context.googleEarthBusy = v; },
    get vegetationTableOpen() { return Boolean(context.vegetationTableOpen); },
    set vegetationTableOpen(v) { context.vegetationTableOpen = v; },
    get vegetationTableBusy() { return Boolean(context.vegetationTableBusy); },
    set vegetationTableBusy(v) { context.vegetationTableBusy = v; },
    get environmentTableOpen() { return Boolean(context.environmentTableOpen); },
    set environmentTableOpen(v) { context.environmentTableOpen = v; },
    get environmentTableBusy() { return Boolean(context.environmentTableBusy); },
    set environmentTableBusy(v) { context.environmentTableBusy = v; },
    get projectMetadataOpen() { return context.projectMetadataOpen ?? null; },
    set projectMetadataOpen(v) { context.projectMetadataOpen = v; },
    get projectMetadataBusy() { return Boolean(context.projectMetadataBusy); },
    set projectMetadataBusy(v) { context.projectMetadataBusy = v; },
    get profilingOpen() { return Boolean(context.profilingOpen); },
    set profilingOpen(v) { context.profilingOpen = v; },
    get profilingBusy() { return Boolean(context.profilingBusy); },
    set profilingBusy(v) { context.profilingBusy = v; },
    get sourceRefreshing() { return Boolean(context.sourceRefreshing); },
    set sourceRefreshing(v) { context.sourceRefreshing = v; },
    get metadataEditor() { return context.metadataEditor; },
    set metadataEditor(v) { context.metadataEditor = v; },
    get externalEditor() { return context.externalEditor; },
    set externalEditor(v) { context.externalEditor = v; },
    get metadataClient() { return context.metadataClient ?? context.projectMetadataClient; },
    get anyOpen() {
      return Boolean(
        context.externalOpen ||
          context.auditOpen ||
          context.googleEarthOpen ||
          context.vegetationTableOpen ||
          context.environmentTableOpen ||
          context.projectMetadataOpen ||
          context.profilingOpen
      );
    },
    get anyBusy() {
      return Boolean(
        context.sourceRefreshing ||
          context.auditBusy ||
          context.googleEarthBusy ||
          context.vegetationTableBusy ||
          context.environmentTableBusy ||
          context.projectMetadataBusy ||
          context.profilingBusy
      );
    },
    assertParentFree,
    openProfiling() {
      const ps = context.profileSource ?? context.profilingSource;
      if (!context.profilingReaderAvailable || !ps?.name || ps.name === 'None' || !ps.path || vegScopeInvalid() || draftOrChildBlocked()) {
        context.error = 'Resolve source-variant and linked-child drafts, references and retained outcomes; select an explicit owned profile before Plot Profiling.';
        return;
      }
      context.error = null; context.profilingOpen = true; context.onchange?.();
    },
    returnFromProfiling() {
      if (context.profilingBusy) { context.error = 'Wait for or cancel the owned profile read before returning to the source form.'; return; }
      context.profilingOpen = false; context.error = null; context.onchange?.();
    },
    openProjectMetadata() {
      if (!context.projectMetadataReaderAvailable || vegScopeInvalid() || draftOrChildBlocked()) {
        context.error = 'Resolve all source-variant and linked-child drafts, references and retained outcomes before project metadata review.';
        return;
      }
      context.error = null; context.projectMetadataOpen = 'read'; context.onchange?.();
    },
    returnFromProjectMetadata() {
      if (context.projectMetadataOpen !== 'read') { context.error = 'Return is limited to saved-data metadata review; finish editing in its owned editor.'; return; }
      if (context.projectMetadataBusy) { context.error = 'Wait for or cancel the owned project metadata read before returning to the source form.'; return; }
      context.projectMetadataOpen = null; context.error = null; context.onchange?.();
    },
    openEnvironmentTable() {
      if (!context.environmentTableReaderAvailable || vegScopeInvalid() || draftOrChildBlocked()) {
        context.error = 'Resolve all source-variant and linked-child drafts, references and retained outcomes before View Env Table.';
        return;
      }
      context.error = null; context.environmentTableOpen = true; context.onchange?.();
    },
    returnFromEnvironmentTable() {
      if (context.environmentTableBusy) { context.error = 'Wait for or cancel the owned environment table read before returning to the source form.'; return; }
      context.environmentTableOpen = false; context.error = null; context.onchange?.();
    },
    openVegetationTable() {
      if (!context.vegetationTableReaderAvailable || vegScopeInvalid() || draftOrChildBlocked()) {
        context.error = 'Resolve all source-variant and linked-child drafts, references and retained outcomes before View Veg Table.';
        return;
      }
      context.error = null; context.vegetationTableOpen = true; context.onchange?.();
    },
    returnFromVegetationTable() {
      if (context.vegetationTableBusy) { context.error = 'Wait for or cancel the owned vegetation table read before returning to the source form.'; return; }
      context.vegetationTableOpen = false; context.error = null; context.onchange?.();
    },
    openGoogleEarth() {
      const gp = context.googleEarthPath ?? context.sourceProjectPath;
      if (!context.googleEarthReaderAvailable || !gp || draftOrChildBlocked()) {
        context.error = 'Resolve all source-variant and linked-child drafts, references and retained outcomes before saved-plot KML.';
        return;
      }
      context.error = null; context.googleEarthOpen = true; context.onchange?.();
    },
    returnFromGoogleEarth() {
      if (context.googleEarthBusy) { context.error = 'Wait for or cancel the owned saved-plot read before returning to the source form.'; return; }
      context.googleEarthOpen = false; context.error = null; context.onchange?.();
    },
    openAudit() {
      if (!context.auditReaderAvailable || draftOrChildBlocked()) {
        context.error = 'Resolve all source-variant and linked-child drafts, references and retained outcomes before Audit.';
        return;
      }
      context.error = null; context.auditOpen = true; context.onchange?.();
    },
    returnFromAudit() {
      if (context.auditBusy) { context.error = 'Wait for or cancel the owned audit read before returning to the source form.'; return; }
      context.auditOpen = false; context.error = null; context.onchange?.();
    },
    openExternalTransfer() {
      const s = context.sourceScope ?? context.externalScope;
      const ext = context.externalSession;
      if (!ext || !s?.projectPath || !s.suPath || s.contextId !== context.owner?.contextId || s.project !== context.owner?.project || draftOrChildBlocked()) {
        context.error = 'Resolve all source-variant and linked-child drafts, references and retained outcomes before SU Into Env.';
        return;
      }
      try {
        ext.reviewSourceForm(context.form);
        context.error = null; context.externalOpen = true; context.onchange?.();
      } catch (cause) {
        context.error = `Source reverse transfer unavailable; owned state retained: ${formatError(cause)}`;
      }
    },
    async returnFromExternalTransfer() {
      if (context.sourceRefreshing || !context.externalEditor || context.externalEditor.getCloseState().unsaved || context.externalEditor.getCloseState().busy) {
        context.error = 'Finish the retained transfer before refreshing the source form; never replay.';
        return;
      }
      context.sourceRefreshing = true; context.error = null; context.onchange?.();
      try {
        await context.oncommitted?.();
        const active = context.session;
        for (const peer of context.sessions?.values?.() ?? []) {
          if (peer !== active && !peer.view().original) continue;
          const st = peer.closeState();
          if (st.unsaved || st.busy || st.blocked || !(await peer.load())) {
            throw new Error(peer.view().error ?? peer.view().referenceError ?? 'A complete-entry source variant could not refresh.');
          }
        }
        context.externalOpen = false;
      } catch (cause) {
        context.error = `Source refresh failed; retain the immutable transfer receipt and retry Return, never replay: ${formatError(cause)}`;
      } finally {
        context.sourceRefreshing = false; context.onchange?.();
      }
    },
  };
}

module.exports = {
  getTwoPageDeps,
  attachTwoPageReadersVm,
};
