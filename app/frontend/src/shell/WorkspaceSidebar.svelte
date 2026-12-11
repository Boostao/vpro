<script lang="ts">
  import { onDestroy } from 'svelte';
  import { FolderOpen } from '@lucide/svelte';
  import {
    ContextService,
    ImportExportService,
    type AttachableFileInspection,
  } from '../../bindings/github.com/boostao/vpro/app';
  import type { VPro64ExportOutcome } from '../../bindings/github.com/boostao/vpro/app/internal/interchange/models';
  import type { ContextSelection } from '../../bindings/github.com/boostao/vpro/app/internal/vprocore/models';
  import type { AccessImportProgressPayload } from '../interchange/interchangeHub';
  import { ReadRequests } from '../shared/readRequests';
  import { projectState, webShellRuntime } from '../shared/state';
  import { IS_WEB_READONLY } from '../web/runtimeMode';
  import { notifications } from './notificationService.svelte';
  import type { ShellViewId } from './shellPlotOps';
  import WorkspaceNewRemoveForms from './WorkspaceNewRemoveForms.svelte';
  import WorkspaceResourceActions from './WorkspaceResourceActions.svelte';
  import WorkspaceSidebarFooter from './WorkspaceSidebarFooter.svelte';
  import {
    buildCreateWorkspaceResourceRequest,
    chooseNewResourceDestinationOp,
    computeAccessProgressPercent,
    createInitialNewResourceDraft,
    extractAttachCandidates,
    extractStandaloneMensurationCandidates,
    formatSidebarErrorOp,
    isCancelledAccessErrorOp,
    requiresAccessConversion,
    runAttachWorkspaceResourceOp,
    runCreateWorkspaceResourceOp,
    runExportVPro64Op,
    runImportStandaloneMensurationOp,
    runUnattachWorkspaceResourceOp,
    workspaceKindLabel,
    type AttachCandidateItem,
    type PendingNewResourceDraft,
    type PendingRemoveResource,
    type StandaloneMensurationCandidateItem,
    type WorkspaceResourceKind,
  } from './workspaceSidebarOps';

  let {
    busy,
    editorBusy,
    companionPanelBusy,
    transitionWorking,
    requestTransition,
    switchContext,
    onAccessActivated,
    subscribeAccessProgress,
  }: {
    busy: boolean;
    editorBusy: boolean;
    companionPanelBusy: boolean;
    transitionWorking: boolean;
    requestTransition: (run: (contextId: string) => Promise<void>) => Promise<void>;
    switchContext: (contextId: string, selection: ContextSelection, next?: ShellViewId) => Promise<void>;
    onAccessActivated: () => Promise<void>;
    subscribeAccessProgress?: (
      handler: (progress: AccessImportProgressPayload) => void
    ) => Promise<() => void> | (() => void);
  } = $props();

  let workspaceWorking = $state(false);
  let sidebarError = $state('');
  let sidebarNotice = $state('');

  // Unified Attach state (handles .db, .accdb/.mdb auto-convert, standalone SU/Hierarchy, and tree-only mensuration)
  let pendingAttach = $state<{
    kind: WorkspaceResourceKind;
    inspection: AttachableFileInspection;
    candidates: AttachCandidateItem[];
    selectedName: string;
    requiresConvert: boolean;
    mensurationOnly?: boolean;
    mensurationCandidates?: StandaloneMensurationCandidateItem[];
    replaceExistingMensuration?: boolean;
  } | null>(null);
  let attachProgressMessage = $state('');
  let attachProgressPhase = $state('');
  let attachProgressRows = $state(0);
  let attachProgressExpectedRows = $state(0);
  let attachElapsedSeconds = $state(0);
  let attachGeneration = 0;
  const attachRequests = new ReadRequests();
  let stopAttachProgress: (() => void) | null = null;
  let attachTimer: ReturnType<typeof setInterval> | null = null;
  const attachProgressPercent = $derived(
    computeAccessProgressPercent(workspaceWorking, attachProgressPhase, attachProgressRows, attachProgressExpectedRows)
  );

  let pendingRemove = $state<PendingRemoveResource | null>(null);
  let pendingNew = $state<PendingNewResourceDraft | null>(null);

  let exportingVPro64 = $state(false);
  let lastVPro64Export = $state<VPro64ExportOutcome | null>(null);

  const controlsDisabled = $derived(
    busy || editorBusy || companionPanelBusy || transitionWorking || workspaceWorking || exportingVPro64
  );

  const activeProjectIndex = $derived(
    $projectState?.projects?.findIndex(
      (p) => p.name === $projectState?.activeProject && p.path === $projectState?.projectPath
    ) ?? -1
  );
  const activeSUIndex = $derived(
    $projectState?.sus?.findIndex((su) => su.name === $projectState?.activeSU && su.path === $projectState?.suPath) ??
      -1
  );
  const activeHierarchyIndex = $derived(
    $projectState?.hierarchies?.findIndex(
      (h) => h.name === $projectState?.activeHierarchy && h.path === $projectState?.hierarchyPath
    ) ?? -1
  );

  const activeProjectEntry = $derived(
    activeProjectIndex >= 0 ? ($projectState?.projects?.[activeProjectIndex] ?? null) : null
  );
  const activeSUEntry = $derived(activeSUIndex >= 0 ? ($projectState?.sus?.[activeSUIndex] ?? null) : null);
  const activeHierarchyEntry = $derived(
    activeHierarchyIndex >= 0 ? ($projectState?.hierarchies?.[activeHierarchyIndex] ?? null) : null
  );

  function clearAttachProgress() {
    if (typeof stopAttachProgress === 'function') {
      const stop = stopAttachProgress;
      stopAttachProgress = null;
      stop();
    }
    if (attachTimer !== null) {
      clearInterval(attachTimer);
      attachTimer = null;
    }
    attachElapsedSeconds = 0;
    attachProgressMessage = '';
    attachProgressPhase = '';
    attachProgressRows = 0;
    attachProgressExpectedRows = 0;
  }

  function cancelAttachOperation(silent = false) {
    const wasWorking = workspaceWorking;
    attachGeneration++;
    attachRequests.cancelAll();
    clearAttachProgress();
    workspaceWorking = false;
    if (!silent && wasWorking) {
      sidebarError = '';
      sidebarNotice = 'File inspection or conversion cancelled.';
    }
  }

  async function startAttachProgress(contextId: string, reqGen: number, expectedRows = 0) {
    clearAttachProgress();
    attachProgressPhase = 'starting';
    attachProgressExpectedRows = expectedRows;
    attachProgressMessage = 'Converting Microsoft Access database to VPro (.db)…';
    if (typeof globalThis.setInterval === 'function') {
      const started = Date.now();
      attachTimer = globalThis.setInterval(() => {
        attachElapsedSeconds = Math.max(1, Math.floor((Date.now() - started) / 1000));
      }, 1000);
    }
    const handler = (raw: AccessImportProgressPayload) => {
      if (!raw || reqGen !== attachGeneration) return;
      if (raw.contextId && raw.contextId !== contextId) return;
      if (typeof raw.phase === 'string') attachProgressPhase = raw.phase;
      if (typeof raw.message === 'string' && raw.message.trim()) {
        attachProgressMessage = raw.message.trim();
      }
      const rows = Number(raw.totalRowsProcessed ?? raw.tableRowsProcessed ?? 0);
      if (Number.isFinite(rows) && rows >= 0) attachProgressRows = rows;
    };
    try {
      if (typeof subscribeAccessProgress === 'function') {
        const off = await subscribeAccessProgress(handler);
        if (reqGen !== attachGeneration) {
          off?.();
          return;
        }
        stopAttachProgress = off;
        return;
      }
      const mod = await import('../interchange/interchangeHub');
      if (reqGen === attachGeneration && typeof mod?.subscribeWailsAccessImportProgress === 'function') {
        stopAttachProgress = mod.subscribeWailsAccessImportProgress(handler);
      }
    } catch {
      // Headless tests may run without runtime event listeners.
    }
  }

  function selectedContext(): ContextSelection {
    const state = $projectState;
    if (!state?.projectPath) throw new Error('The active project file identity is unavailable.');
    return {
      project: state.activeProject,
      projectPath: state.projectPath,
      su: state.activeSU,
      suPath: state.suPath ?? '',
      hierarchy: state.activeHierarchy,
      hierarchyPath: state.hierarchyPath ?? '',
    };
  }

  async function chooseProject(event: Event) {
    const select = event.currentTarget as HTMLSelectElement;
    const chosen = $projectState?.projects?.[Number(select.value)];
    select.value = String(activeProjectIndex);
    if (!chosen) return;
    await requestTransition(async (contextId) => {
      if (!chosen.path) throw new Error('Choose a project with an explicit file identity.');
      await switchContext(contextId, {
        ...selectedContext(),
        project: chosen.name,
        projectPath: chosen.path,
        su: 'None',
        suPath: '',
      });
    });
  }

  async function chooseSU(event: Event) {
    const select = event.currentTarget as HTMLSelectElement;
    const chosen = $projectState?.sus?.[Number(select.value)];
    select.value = String(activeSUIndex);
    await requestTransition(async (contextId) => {
      await switchContext(contextId, {
        ...selectedContext(),
        su: chosen?.name ?? 'None',
        suPath: chosen?.path ?? '',
      });
    });
  }

  async function chooseHierarchy(event: Event) {
    const select = event.currentTarget as HTMLSelectElement;
    const chosen = $projectState?.hierarchies?.[Number(select.value)];
    select.value = String(activeHierarchyIndex);
    await requestTransition(async (contextId) => {
      await switchContext(contextId, {
        ...selectedContext(),
        hierarchy: chosen?.name ?? 'None',
        hierarchyPath: chosen?.path ?? '',
      });
    });
  }

  async function revealInExplorer(target: 'root' | 'projects' | 'project' | 'su' | 'hierarchy') {
    const contextId = $projectState?.contextId;
    if (!contextId) return;
    try {
      const opened = await ContextService.RevealInFileExplorer(contextId, target);
      notifications.push({
        severity: 'info',
        category: 'general',
        source: 'File Explorer',
        title: 'Opened in File Explorer',
        message: opened,
        toast: true,
      });
    } catch (cause) {
      const msg = await formatSidebarErrorOp(cause);
      notifications.push({
        severity: 'error',
        category: 'general',
        source: 'File Explorer',
        title: 'Could not open File Explorer',
        message: msg,
        toast: true,
      });
    }
  }

  async function inspectAttachFile(kind: WorkspaceResourceKind, chosenPath: string) {
    const contextId = $projectState?.contextId;
    if (!contextId || !chosenPath) return;
    attachRequests.cancelAll();
    const reqGen = ++attachGeneration;
    workspaceWorking = true;
    sidebarError = '';
    sidebarNotice = '';
    try {
      const rawRpc = ContextService.InspectAttachableFile(contextId, chosenPath);
      const inspection =
        rawRpc && typeof (rawRpc as { cancel?: unknown }).cancel === 'function'
          ? await attachRequests.track(rawRpc)
          : await rawRpc;
      if (reqGen !== attachGeneration) return;
      const candidates = extractAttachCandidates(kind, inspection);
      const needsConvert = requiresAccessConversion(inspection);
      const compatible = candidates.filter((c) => c.compatible);
      const defaultChoice = compatible[0]?.name ?? candidates[0]?.name ?? '';

      if (compatible.length === 0) {
        if (needsConvert && kind === 'project') {
          const mensurationCandidates = extractStandaloneMensurationCandidates(inspection);
          if (mensurationCandidates.length > 0) {
            pendingAttach = {
              kind,
              inspection,
              candidates: [],
              selectedName: mensurationCandidates[0].sourceProject,
              requiresConvert: true,
              mensurationOnly: true,
              mensurationCandidates,
              replaceExistingMensuration: false,
            };
            return;
          }
        }
        if (!needsConvert) {
          sidebarError = `No compatible ${workspaceKindLabel(kind)} table was found in the selected file.`;
          return;
        }
      }

      if (!needsConvert && compatible.length === 1) {
        workspaceWorking = false;
        await executeAttach(kind, inspection.selectedPath, compatible[0].name, false);
        return;
      }

      pendingAttach = {
        kind,
        inspection,
        candidates,
        selectedName: defaultChoice,
        requiresConvert: needsConvert,
      };
    } catch (cause) {
      if (reqGen !== attachGeneration || isCancelledAccessErrorOp(cause)) return;
      sidebarError = `Could not inspect file to attach: ${await formatSidebarErrorOp(cause)}`;
    } finally {
      if (reqGen === attachGeneration) workspaceWorking = false;
    }
  }

  async function startAttach(kind: WorkspaceResourceKind) {
    const contextId = $projectState?.contextId;
    if (!contextId || controlsDisabled) return;
    sidebarError = '';
    sidebarNotice = '';
    pendingRemove = null;
    pendingNew = null;
    try {
      const chosenPath = await ContextService.ChooseAttachableFile(contextId, kind);
      if (!chosenPath) return;
      await inspectAttachFile(kind, chosenPath);
    } catch (cause) {
      sidebarError = `Could not select file to attach: ${await formatSidebarErrorOp(cause)}`;
    }
  }

  function expectedAccessRowCount(kind: WorkspaceResourceKind, name: string): number {
    const accessInsp = pendingAttach?.inspection.accessInspection;
    if (!accessInsp) return 0;
    if (kind === 'project') {
      return (accessInsp.projects?.find((p) => p.sourceProject === name)?.tables ?? []).reduce(
        (sum, tbl) => sum + (tbl.present ? (tbl.rowCount ?? 0) : 0),
        0
      );
    }
    if (kind === 'su') {
      return accessInsp.standaloneSUs?.find((s) => s.name === name)?.rowCount ?? 0;
    }
    return accessInsp.standaloneHierarchies?.find((h) => h.name === name)?.rowCount ?? 0;
  }

  async function executeAttach(kind: WorkspaceResourceKind, path: string, name: string, isAccessConvert: boolean) {
    sidebarError = '';
    sidebarNotice = '';
    const expectedRows = isAccessConvert ? expectedAccessRowCount(kind, name) : 0;
    await requestTransition(async (contextId) => {
      attachRequests.cancelAll();
      const reqGen = ++attachGeneration;
      workspaceWorking = true;
      if (isAccessConvert) {
        await startAttachProgress(contextId, reqGen, expectedRows);
        if (reqGen !== attachGeneration) return;
      }
      try {
        const result = await runAttachWorkspaceResourceOp({
          contextId,
          kind,
          path,
          name,
          activate: true,
          contextService: {
            AttachWorkspaceResource: (ctxId, req) => {
              const rpc = ContextService.AttachWorkspaceResource(ctxId, req);
              if (rpc && typeof (rpc as { cancel?: unknown }).cancel === 'function') {
                return attachRequests.track(rpc) as typeof rpc;
              }
              return rpc;
            },
          },
          notify: notifications,
        });
        if (reqGen !== attachGeneration) return;
        pendingAttach = null;
        if (result.state) projectState.set(result.state);
        if (result.activated) {
          await onAccessActivated();
        }
        sidebarNotice = result.converted
          ? `Converted and attached ${name || workspaceKindLabel(kind)} (.db).`
          : `Attached ${name || workspaceKindLabel(kind)}.`;
      } catch (cause) {
        if (reqGen !== attachGeneration || isCancelledAccessErrorOp(cause)) return;
        sidebarError = `Attach failed: ${await formatSidebarErrorOp(cause)}`;
      } finally {
        if (reqGen === attachGeneration) {
          clearAttachProgress();
          workspaceWorking = false;
        }
      }
    });
  }

  async function executeStandaloneMensurationImport(
    sourcePath: string,
    sourceProject: string,
    replaceExisting: boolean
  ) {
    sidebarError = '';
    sidebarNotice = '';
    await requestTransition(async (contextId) => {
      attachRequests.cancelAll();
      const reqGen = ++attachGeneration;
      workspaceWorking = true;
      await startAttachProgress(contextId, reqGen, 0);
      if (reqGen !== attachGeneration) return;
      try {
        const result = await runImportStandaloneMensurationOp({
          contextId,
          sourcePath,
          sourceProject,
          replaceExisting,
          importExportService: ImportExportService,
          notify: notifications,
        });
        if (reqGen !== attachGeneration) return;
        pendingAttach = null;
        await onAccessActivated();
        sidebarNotice = `Imported ${result.treePlotRowsImported} tree plot(s) and ${result.treesRowsImported} tree row(s) into ${result.targetProject}.`;
      } catch (cause) {
        if (reqGen !== attachGeneration || isCancelledAccessErrorOp(cause)) return;
        sidebarError = `Tree mensuration import failed: ${await formatSidebarErrorOp(cause)}`;
      } finally {
        if (reqGen === attachGeneration) {
          clearAttachProgress();
          workspaceWorking = false;
        }
      }
    });
  }

  async function confirmPendingAttach() {
    if (!pendingAttach) return;
    if (pendingAttach.mensurationOnly) {
      await executeStandaloneMensurationImport(
        pendingAttach.inspection.selectedPath,
        pendingAttach.selectedName,
        Boolean(pendingAttach.replaceExistingMensuration)
      );
      return;
    }
    const { kind, inspection, selectedName, requiresConvert } = pendingAttach;
    await executeAttach(kind, inspection.selectedPath, selectedName, requiresConvert);
  }

  function promptRemove(kind: WorkspaceResourceKind) {
    sidebarError = '';
    sidebarNotice = '';
    pendingAttach = null;
    pendingNew = null;
    if (kind === 'project' && activeProjectEntry) {
      pendingRemove = { kind, name: activeProjectEntry.name, path: activeProjectEntry.path ?? '' };
    } else if (kind === 'su' && activeSUEntry) {
      pendingRemove = { kind, name: activeSUEntry.name, path: activeSUEntry.path ?? '' };
    } else if (kind === 'hierarchy' && activeHierarchyEntry) {
      pendingRemove = { kind, name: activeHierarchyEntry.name, path: activeHierarchyEntry.path ?? '' };
    }
  }

  async function confirmRemove() {
    if (!pendingRemove) return;
    const target = pendingRemove;
    sidebarError = '';
    sidebarNotice = '';
    await requestTransition(async (contextId) => {
      workspaceWorking = true;
      try {
        const result = await runUnattachWorkspaceResourceOp({
          contextId,
          kind: target.kind,
          name: target.name,
          path: target.path,
          contextService: ContextService,
          notify: notifications,
        });
        pendingRemove = null;
        if (result.state) projectState.set(result.state);
        await onAccessActivated();
        sidebarNotice = `Removed ${target.name} from Work Space (file kept on disk).`;
      } catch (cause) {
        sidebarError = `Could not remove ${workspaceKindLabel(target.kind)}: ${await formatSidebarErrorOp(cause)}`;
      } finally {
        workspaceWorking = false;
      }
    });
  }

  function openNewForm(kind: WorkspaceResourceKind) {
    sidebarError = '';
    sidebarNotice = '';
    pendingAttach = null;
    pendingRemove = null;
    pendingNew = createInitialNewResourceDraft(kind);
  }

  async function browseNewDestination() {
    const contextId = $projectState?.contextId;
    if (!contextId || !pendingNew) return;
    sidebarError = '';
    try {
      const chosen = await chooseNewResourceDestinationOp(contextId, pendingNew, ContextService);
      if (chosen && pendingNew) {
        pendingNew = { ...pendingNew, filePath: chosen };
      }
    } catch (cause) {
      sidebarError = `Could not select destination file: ${await formatSidebarErrorOp(cause)}`;
    }
  }

  async function submitNewResource(event: SubmitEvent) {
    event.preventDefault();
    if (!pendingNew) return;
    const draft = pendingNew;
    if (!draft.name.trim()) {
      sidebarError = `Enter a name for the new ${workspaceKindLabel(draft.kind)}.`;
      return;
    }
    const req = buildCreateWorkspaceResourceRequest(draft);
    sidebarError = '';
    sidebarNotice = '';
    await requestTransition(async (contextId) => {
      workspaceWorking = true;
      try {
        const result = await runCreateWorkspaceResourceOp({
          contextId,
          request: req,
          contextService: ContextService,
          notify: notifications,
        });
        pendingNew = null;
        if (result.state) projectState.set(result.state);
        if (result.activated) {
          await onAccessActivated();
        }
        sidebarNotice = `Created ${workspaceKindLabel(draft.kind)} ${result.name}.`;
      } catch (cause) {
        sidebarError = `Could not create ${workspaceKindLabel(draft.kind)}: ${await formatSidebarErrorOp(cause)}`;
      } finally {
        workspaceWorking = false;
      }
    });
  }

  async function handleExportVPro64() {
    const contextId = $projectState?.contextId;
    if (!contextId || controlsDisabled) return;
    sidebarError = '';
    sidebarNotice = '';
    exportingVPro64 = true;
    try {
      const outcome = await runExportVPro64Op({
        contextId,
        includeActiveSU: Boolean($projectState?.activeSU && $projectState.activeSU !== 'None'),
        includeHierarchy: Boolean($projectState?.activeHierarchy && $projectState.activeHierarchy !== 'None'),
        importExportService: ImportExportService,
        notify: notifications,
      });
      if (outcome) {
        lastVPro64Export = outcome;
        sidebarNotice = `Exported ${outcome.targetProject} (${outcome.plotCount} plots) for VPro64.`;
      }
    } catch (cause) {
      sidebarError = `Export to VPro64 failed: ${await formatSidebarErrorOp(cause)}`;
    } finally {
      exportingVPro64 = false;
    }
  }

  onDestroy(() => {
    cancelAttachOperation(true);
  });
</script>

<aside id="project-context" class="sidebar" aria-label={IS_WEB_READONLY ? 'Datasets' : 'Work Space'}>
  <div class="sidebar-heading">
    <span>{IS_WEB_READONLY ? 'DATASETS' : 'WORK SPACE'}</span>
    {#if !IS_WEB_READONLY}
      <button
        type="button"
        class="icon-button"
        title="Reveal VPro project folder in File Explorer"
        aria-label="Reveal in File Explorer"
        disabled={controlsDisabled || !$projectState?.contextId}
        onclick={() => void revealInExplorer('projects')}
      >
        <FolderOpen size={15} strokeWidth={1.8} />
      </button>
    {/if}
  </div>

  {#if IS_WEB_READONLY && $webShellRuntime?.ProvenanceBadge}
    {@const WebSnapshotProvenance = $webShellRuntime.ProvenanceBadge}
    <WebSnapshotProvenance variant="sidebar" activeProject={$projectState?.activeProject ?? ''} />
  {/if}

  {#if sidebarError}
    <div
      role="alert"
      data-workspace-error
      class="mx-2.5 mb-2 rounded border border-vpro-error bg-red-50 px-2.5 py-2 text-[11px] text-vpro-error"
    >
      {sidebarError}
    </div>
  {/if}

  {#if sidebarNotice}
    <div
      role="status"
      data-workspace-notice
      class="mx-2.5 mb-2 rounded border border-vpro-navy/25 bg-white px-2.5 py-1.5 text-[11px] text-vpro-navy"
    >
      {sidebarNotice}
    </div>
  {/if}

  <!-- 1. PROJECT dropdown box -->
  <section class="ws-box" data-ws-section="project" aria-label="Project selection">
    <div class="ws-box-header">
      <label for="active-project">{IS_WEB_READONLY ? 'DATASET' : 'PROJECT'}</label>
      {#if !IS_WEB_READONLY}
        <WorkspaceResourceActions
          kind="project"
          attachTitle="Attach a VPro (.db) or Microsoft Access (.accdb / .mdb) project"
          removeTitle="Remove active project from Work Space without deleting the file on disk"
          newTitle="Create a new VPro project database (.db)"
          disabled={controlsDisabled || !$projectState?.contextId}
          removeDisabled={!activeProjectEntry}
          onAttach={() => void startAttach('project')}
          onRemove={() => promptRemove('project')}
          onNew={() => openNewForm('project')}
        />
      {/if}
    </div>
    <select
      id="active-project"
      data-ws-select="project"
      value={String(activeProjectIndex)}
      onchange={chooseProject}
      disabled={controlsDisabled || !$projectState}
      title={activeProjectEntry
        ? `${activeProjectEntry.name} (${activeProjectEntry.file || activeProjectEntry.path})`
        : undefined}
    >
      {#if ($projectState?.projects?.length ?? 0) === 0}
        <option value="-1">No projects available</option>
      {/if}
      {#each $projectState?.projects ?? [] as project, index ((project.path ?? project.file) + project.name)}
        <option
          value={String(index)}
          disabled={!project.compatible}
          title={project.compatible ? project.path : `${project.version} is not a complete VPro project`}
        >
          {project.name}{$projectState?.projects?.filter((item) => item.name === project.name).length === 1
            ? ''
            : ` — ${project.file || project.path}`}{!project.compatible ? ` [${project.version}]` : ''}
        </option>
      {/each}
    </select>
    {#if activeProjectEntry?.file}
      <div class="ws-meta-hint" title={activeProjectEntry.path}>{activeProjectEntry.file}</div>
    {/if}
  </section>

  <!-- 2. SITE UNIT dropdown box -->
  <section class="ws-box" data-ws-section="su" aria-label="Site Unit selection">
    <div class="ws-box-header">
      <label for="active-su">SITE UNIT</label>
      {#if !IS_WEB_READONLY}
        <WorkspaceResourceActions
          kind="su"
          attachTitle="Attach a Site Unit database (.db) or Access file (.accdb / .mdb)"
          removeTitle="Remove active Site Unit from Work Space without deleting the file on disk"
          newTitle="Create a new Site Unit table or standalone multi-SU file (.db)"
          disabled={controlsDisabled || !$projectState?.contextId}
          removeDisabled={!activeSUEntry}
          onAttach={() => void startAttach('su')}
          onRemove={() => promptRemove('su')}
          onNew={() => openNewForm('su')}
        />
      {/if}
    </div>
    <select
      id="active-su"
      data-ws-select="su"
      value={String(activeSUIndex)}
      onchange={chooseSU}
      disabled={controlsDisabled || !$projectState}
      title={activeSUEntry ? `${activeSUEntry.name}${activeSUEntry.path ? ` (${activeSUEntry.path})` : ''}` : undefined}
    >
      <option value="-1">None</option>
      {#each $projectState?.sus ?? [] as su, index ((su.path ?? '') + su.name)}
        <option value={String(index)} disabled={!su.compatible} title={su.path}>
          {su.name}{su.kind === 'master' ? ' (master)' : ''}
        </option>
      {/each}
    </select>
    {#if activeSUEntry?.path}
      <div class="ws-meta-hint" title={activeSUEntry.path}>{activeSUEntry.path.split(/[\\/]/).pop()}</div>
    {/if}
  </section>

  <!-- 3. HIERARCHY dropdown box -->
  <section class="ws-box" data-ws-section="hierarchy" aria-label="Hierarchy selection">
    <div class="ws-box-header">
      <label for="active-hierarchy">HIERARCHY</label>
      {#if !IS_WEB_READONLY}
        <WorkspaceResourceActions
          kind="hierarchy"
          attachTitle="Attach a Hierarchy database (.db) or Access file (.accdb / .mdb)"
          removeTitle="Remove active Hierarchy from Work Space without deleting the file on disk"
          newTitle="Create a new Hierarchy table or standalone multi-hierarchy file (.db)"
          disabled={controlsDisabled || !$projectState?.contextId}
          removeDisabled={!activeHierarchyEntry}
          onAttach={() => void startAttach('hierarchy')}
          onRemove={() => promptRemove('hierarchy')}
          onNew={() => openNewForm('hierarchy')}
        />
      {/if}
    </div>
    <select
      id="active-hierarchy"
      data-ws-select="hierarchy"
      value={String(activeHierarchyIndex)}
      onchange={chooseHierarchy}
      disabled={controlsDisabled || !$projectState}
      title={activeHierarchyEntry
        ? `${activeHierarchyEntry.name} (${activeHierarchyEntry.file || activeHierarchyEntry.path})`
        : undefined}
    >
      <option value="-1">None</option>
      {#each $projectState?.hierarchies ?? [] as hierarchy, index ((hierarchy.path ?? hierarchy.file) + hierarchy.name)}
        <option value={String(index)} disabled={!hierarchy.compatible} title={hierarchy.path}>
          {hierarchy.name}{$projectState?.hierarchies?.filter((item) => item.name === hierarchy.name).length === 1
            ? ''
            : ` (${hierarchy.file})`}
        </option>
      {/each}
    </select>
    {#if activeHierarchyEntry?.file}
      <div class="ws-meta-hint" title={activeHierarchyEntry.path}>{activeHierarchyEntry.file}</div>
    {/if}
  </section>

  <!-- Unified Attach Confirmation (Access auto-convert, multi-table picker, OR standalone tree mensuration import) -->
  {#if !IS_WEB_READONLY && pendingAttach}
    <section
      class="mx-2.5 my-2 space-y-2 rounded border border-vpro-navy border-l-[3px] border-l-vpro-gold bg-white p-2.5 text-[11px]"
      data-ws-attach-confirm
      aria-label="Confirm attach resource"
    >
      {#if pendingAttach.mensurationOnly}
        <div class="font-semibold text-vpro-navy" data-ws-mensuration-import-prompt>Import Tree Mensuration Tables</div>
        <p class="leading-snug text-vpro-ink">
          This Microsoft Access file contains tree mensuration tables without site plot headers. Import them into the
          active project (<strong>{$projectState?.activeProject}</strong>)?
        </p>
      {:else if pendingAttach.requiresConvert}
        <div class="font-semibold text-vpro-navy">Convert &amp; Attach Access File</div>
        <p class="leading-snug text-vpro-ink" data-ws-access-convert-prompt>
          This Microsoft Access file will be converted to a VPro database (.db) and attached to your Work Space.
        </p>
      {:else}
        <div class="font-semibold text-vpro-navy">Choose {workspaceKindLabel(pendingAttach.kind)} to Attach</div>
      {/if}

      <div class="truncate font-mono text-[10px] text-vpro-ink-secondary" title={pendingAttach.inspection.selectedPath}>
        {pendingAttach.inspection.selectedPath.split(/[\\/]/).pop()}
      </div>

      {#if pendingAttach.mensurationOnly && (pendingAttach.mensurationCandidates?.length ?? 0) > 0}
        <label class="flex flex-col gap-1 text-[10px] font-semibold uppercase text-vpro-ink-secondary">
          <span>Mensuration Source</span>
          <select
            class="rounded border border-vpro-border bg-white px-2 py-1 text-[11px] font-normal text-vpro-ink"
            value={pendingAttach.selectedName}
            disabled={workspaceWorking}
            onchange={(e) => {
              if (pendingAttach) pendingAttach = { ...pendingAttach, selectedName: e.currentTarget.value };
            }}
          >
            {#each pendingAttach.mensurationCandidates ?? [] as cand (cand.sourceProject)}
              <option value={cand.sourceProject}>{cand.label}</option>
            {/each}
          </select>
        </label>
        <label class="flex items-center gap-1.5 text-[10.5px] text-vpro-ink">
          <input
            type="checkbox"
            checked={Boolean(pendingAttach.replaceExistingMensuration)}
            disabled={workspaceWorking}
            onchange={(e) => {
              if (pendingAttach) {
                pendingAttach = { ...pendingAttach, replaceExistingMensuration: e.currentTarget.checked };
              }
            }}
          />
          <span>Replace existing tree records for matching plots</span>
        </label>
      {:else if pendingAttach.candidates.length > 0}
        <label class="flex flex-col gap-1 text-[10px] font-semibold uppercase text-vpro-ink-secondary">
          <span>{workspaceKindLabel(pendingAttach.kind)}</span>
          <select
            class="rounded border border-vpro-border bg-white px-2 py-1 text-[11px] font-normal text-vpro-ink"
            value={pendingAttach.selectedName}
            disabled={workspaceWorking}
            onchange={(e) => {
              if (pendingAttach) pendingAttach = { ...pendingAttach, selectedName: e.currentTarget.value };
            }}
          >
            {#each pendingAttach.candidates as cand (cand.name)}
              <option value={cand.name} disabled={!cand.compatible}>{cand.label}</option>
            {/each}
          </select>
        </label>
      {/if}

      {#if workspaceWorking && attachProgressMessage}
        <div
          role="status"
          class="space-y-1 rounded bg-vpro-canvas px-2 py-1.5 text-[10px] text-vpro-navy"
          data-ws-attach-progress
        >
          <div>{attachProgressMessage}{attachElapsedSeconds > 0 ? ` (${attachElapsedSeconds}s)` : ''}</div>
          {#if attachProgressPercent !== null}
            <progress max="100" value={attachProgressPercent} class="h-1.5 w-full"></progress>
          {:else}
            <progress class="h-1.5 w-full"></progress>
          {/if}
        </div>
      {/if}

      <div class="flex items-center gap-1.5 pt-1">
        <button
          type="button"
          data-ws-attach-submit
          disabled={workspaceWorking}
          class="flex-1 rounded bg-vpro-navy px-2 py-1 text-[11px] font-semibold text-white hover:bg-vpro-navy-dark disabled:opacity-50"
          onclick={() => void confirmPendingAttach()}
        >
          {workspaceWorking
            ? 'Working…'
            : pendingAttach.mensurationOnly
              ? 'Import Tree Data'
              : pendingAttach.requiresConvert
                ? 'Convert & Attach'
                : 'Attach'}
        </button>
        <button
          type="button"
          data-ws-attach-cancel
          class="rounded border border-vpro-border bg-white px-2 py-1 text-[11px] text-vpro-ink hover:bg-vpro-surface-subtle"
          onclick={() => {
            if (workspaceWorking) {
              cancelAttachOperation(false);
            } else {
              pendingAttach = null;
            }
          }}
        >
          Cancel
        </button>
      </div>
    </section>
  {/if}

  {#if !IS_WEB_READONLY}
    <WorkspaceNewRemoveForms
      bind:pendingRemove
      bind:pendingNew
      {workspaceWorking}
      onConfirmRemove={() => void confirmRemove()}
      onBrowseNewDestination={() => void browseNewDestination()}
      onSubmitNewResource={(e) => void submitNewResource(e)}
    />
  {/if}

  <WorkspaceSidebarFooter
    isWebReadOnly={IS_WEB_READONLY}
    hasContextId={Boolean($projectState?.contextId)}
    {controlsDisabled}
    {exportingVPro64}
    {lastVPro64Export}
    projectCount={$projectState?.projects?.length ?? 0}
    onExportVPro64={() => void handleExportVPro64()}
  />
</aside>

<style>
  .ws-box {
    padding: 0.65rem 0.75rem;
    border-top: 1px solid rgba(0, 51, 102, 0.08);
    display: flex;
    flex-direction: column;
    gap: 0.35rem;
  }

  .ws-box-header {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 0.25rem;
    flex-wrap: wrap;
  }

  .ws-box-header label {
    font-size: 0.68rem;
    font-weight: 700;
    letter-spacing: 0.05em;
    color: var(--vpro-navy, #003366);
    margin: 0;
  }

  .ws-box select {
    width: 100%;
    padding: 0.36rem 0.45rem;
    border: 1px solid var(--vpro-border, #cbd5e1);
    border-radius: 4px;
    background: var(--vpro-surface, #ffffff);
    color: var(--vpro-ink, #1e293b);
    font-size: 0.78rem;
    min-width: 0;
  }

  .ws-meta-hint {
    font-size: 0.67rem;
    color: var(--vpro-ink-secondary, #475569);
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
</style>
