<script lang="ts">
  import { workspaceKindLabel, type PendingNewResourceDraft, type PendingRemoveResource } from './workspaceSidebarOps';

  let {
    pendingRemove = $bindable(),
    pendingNew = $bindable(),
    workspaceWorking,
    onConfirmRemove,
    onBrowseNewDestination,
    onSubmitNewResource,
  }: {
    pendingRemove: PendingRemoveResource | null;
    pendingNew: PendingNewResourceDraft | null;
    workspaceWorking: boolean;
    onConfirmRemove: () => void;
    onBrowseNewDestination: () => void;
    onSubmitNewResource: (event: SubmitEvent) => void;
  } = $props();
</script>

<!-- Remove (Unattach) Confirmation -->
{#if pendingRemove}
  <section
    class="mx-2.5 my-2 space-y-2 rounded border border-vpro-navy/40 bg-white p-2.5 text-[11px]"
    data-ws-remove-confirm
    aria-label="Confirm remove from Work Space"
  >
    <div class="font-semibold text-vpro-navy">Remove from Work Space</div>
    <p class="leading-snug text-vpro-ink">
      Remove <strong>{pendingRemove.name}</strong> from your Work Space? The database file on disk will not be deleted.
    </p>
    <div class="flex items-center gap-1.5">
      <button
        type="button"
        data-ws-remove-submit
        disabled={workspaceWorking}
        class="flex-1 rounded bg-vpro-navy px-2 py-1 text-[11px] font-semibold text-white hover:bg-vpro-navy-dark disabled:opacity-50"
        onclick={onConfirmRemove}
      >
        {workspaceWorking ? 'Removing…' : 'Remove'}
      </button>
      <button
        type="button"
        disabled={workspaceWorking}
        class="rounded border border-vpro-border bg-white px-2 py-1 text-[11px] text-vpro-ink hover:bg-vpro-surface-subtle disabled:opacity-50"
        onclick={() => {
          pendingRemove = null;
        }}
      >
        Cancel
      </button>
    </div>
  </section>
{/if}

<!-- New Project / SU / Hierarchy Form -->
{#if pendingNew}
  <section
    class="mx-2.5 my-2 space-y-2 rounded border border-vpro-navy/40 bg-white p-2.5 text-[11px]"
    data-ws-new-form={pendingNew.kind}
    aria-label={`Create new ${workspaceKindLabel(pendingNew.kind)}`}
  >
    <div class="font-semibold text-vpro-navy">New {workspaceKindLabel(pendingNew.kind)}</div>
    <form class="space-y-2" onsubmit={onSubmitNewResource}>
      <label class="flex flex-col gap-0.5 text-[10px] font-semibold uppercase text-vpro-ink-secondary">
        <span>Name</span>
        <input
          type="text"
          data-ws-new-name
          value={pendingNew.name}
          disabled={workspaceWorking}
          placeholder={pendingNew.kind === 'project'
            ? 'e.g. CoastalStudy'
            : pendingNew.kind === 'su'
              ? 'e.g. WorkingUnits'
              : 'e.g. RegionalHierarchy'}
          oninput={(e) => {
            if (pendingNew) pendingNew = { ...pendingNew, name: e.currentTarget.value };
          }}
          class="rounded border border-vpro-border bg-white px-2 py-1 text-[11px] font-normal text-vpro-ink"
        />
      </label>

      {#if pendingNew.kind === 'project'}
        <label class="flex flex-col gap-0.5 text-[10px] font-semibold uppercase text-vpro-ink-secondary">
          <span>Project Title (optional)</span>
          <input
            type="text"
            value={pendingNew.projectTitle}
            disabled={workspaceWorking}
            placeholder="Study description"
            oninput={(e) => {
              if (pendingNew) pendingNew = { ...pendingNew, projectTitle: e.currentTarget.value };
            }}
            class="rounded border border-vpro-border bg-white px-2 py-1 text-[11px] font-normal text-vpro-ink"
          />
        </label>
      {/if}

      <label class="flex flex-col gap-0.5 text-[10px] font-semibold uppercase text-vpro-ink-secondary">
        <span>Save Location</span>
        <select
          data-ws-new-dest
          value={pendingNew.destinationMode}
          disabled={workspaceWorking}
          onchange={(e) => {
            if (pendingNew) pendingNew = { ...pendingNew, destinationMode: e.currentTarget.value, filePath: '' };
          }}
          class="rounded border border-vpro-border bg-white px-2 py-1 text-[11px] font-normal text-vpro-ink"
        >
          <option value="managed_new_file">
            {pendingNew.kind === 'project' ? 'VPro workspace folder (.db)' : 'New standalone file (.db)'}
          </option>
          {#if pendingNew.kind !== 'project'}
            <option value="existing_db">Add to existing multi-table file (.db)</option>
            <option value="active_project">Inside active project file</option>
          {/if}
          <option value="custom_new_file">Choose custom file location (.db)</option>
        </select>
      </label>

      {#if pendingNew.destinationMode === 'custom_new_file' || pendingNew.destinationMode === 'existing_db'}
        <div class="space-y-1">
          <input
            type="text"
            data-ws-new-path
            value={pendingNew.filePath}
            disabled={workspaceWorking}
            placeholder="Path to .db file"
            oninput={(e) => {
              if (pendingNew) pendingNew = { ...pendingNew, filePath: e.currentTarget.value };
            }}
            class="w-full rounded border border-vpro-border bg-white px-2 py-1 text-[11px] text-vpro-ink"
          />
          <button
            type="button"
            disabled={workspaceWorking}
            class="w-full rounded border border-vpro-border bg-vpro-canvas px-2 py-1 text-[10px] font-semibold text-vpro-navy hover:bg-vpro-navy-tint"
            onclick={onBrowseNewDestination}
          >
            Browse (.db)…
          </button>
        </div>
      {/if}

      {#if pendingNew.kind === 'su'}
        <label class="flex items-center gap-1.5 text-[11px] text-vpro-ink">
          <input
            type="checkbox"
            checked={pendingNew.populatePlots}
            disabled={workspaceWorking}
            onchange={(e) => {
              if (pendingNew) pendingNew = { ...pendingNew, populatePlots: e.currentTarget.checked };
            }}
          />
          <span>Include active project plots</span>
        </label>
        {#if pendingNew.populatePlots}
          <label class="flex items-center gap-1.5 text-[11px] text-vpro-ink">
            <input
              type="checkbox"
              checked={pendingNew.seedFromUserSu}
              disabled={workspaceWorking}
              onchange={(e) => {
                if (pendingNew) pendingNew = { ...pendingNew, seedFromUserSu: e.currentTarget.checked };
              }}
            />
            <span>Seed from UserSiteUnit</span>
          </label>
        {/if}
      {/if}

      <div class="flex items-center gap-1.5 pt-1">
        <button
          type="submit"
          data-ws-new-submit
          disabled={workspaceWorking}
          class="flex-1 rounded bg-vpro-navy px-2 py-1 text-[11px] font-semibold text-white hover:bg-vpro-navy-dark disabled:opacity-50"
        >
          {workspaceWorking ? 'Creating…' : 'Create'}
        </button>
        <button
          type="button"
          disabled={workspaceWorking}
          class="rounded border border-vpro-border bg-white px-2 py-1 text-[11px] text-vpro-ink hover:bg-vpro-surface-subtle disabled:opacity-50"
          onclick={() => {
            pendingNew = null;
          }}
        >
          Cancel
        </button>
      </div>
    </form>
  </section>
{/if}
