<script lang="ts">
  import { onDestroy, untrack, type Snippet } from 'svelte';
  import { PlotEntryService, type FS882Header } from '../../bindings/github.com/boostao/vpro/app';
  import { trackIfCancellable } from '../shared/readRequests';
  import { CatalogueLookup } from './catalogueLookup';
  import type { PaperControl } from './paperLayout';
  import FieldGuidance from './FieldGuidance.svelte';
  import {
    createParentCodeEditor,
    parentCodeField,
    type ParentCodes,
    type ParentCodeKey,
    type ParentCodeScope,
    type ParentCodeViews,
  } from './parentCodeEditor';

  let {
    draft = $bindable(),
    original,
    scope,
    capabilities,
    disabled,
    onchange,
    onvalidation,
    onbusy,
    children,
  }: {
    draft: FS882Header;
    original: ParentCodes | null;
    scope: ParentCodeScope;
    capabilities: Record<string, boolean | undefined>;
    disabled: boolean;
    onchange: () => void;
    onvalidation: (key: string, message: string | null) => void;
    onbusy?: (busy: boolean) => void;
    children: Snippet<[{ columns: readonly string[]; input: Snippet<[PaperControl, string]> } | undefined]>;
  } = $props();
  const editor = createParentCodeEditor(untrack(() => scope));
  const validationKey = `parentCodes-${untrack(() => scope)}`;
  let views = $state.raw<ParentCodeViews>({});
  const lookups = editor.lists.map(
    (list) =>
      new CatalogueLookup(
        async (force, requests) => {
          if (force) await trackIfCancellable(requests, PlotEntryService.ReloadParentCodeCatalogue());
          const rows = await trackIfCancellable(requests, PlotEntryService.ListParentCodeChoices(list));
          if (rows === null) throw new Error(`${list} service did not return reference rows.`);
          return rows;
        },
        (next) => {
          views = { ...views, [list]: next };
        },
        list,
        `parentCode:${list}`
      )
  );
  views = Object.fromEntries(editor.lists.map((list, index) => [list, lookups[index].snapshot()]));
  let acknowledged = $state(false);
  const warnings = $derived(editor.warnings(draft, original, views));
  const validation = $derived(editor.validation(draft, original, views, acknowledged));
  $effect(() => {
    const identity = draft;
    if (identity)
      untrack(() => {
        for (const lookup of lookups) {
          const snap = lookup.snapshot();
          if (!(snap.ready && !snap.error) && !snap.busy) void lookup.refresh();
        }
      });
  });
  $effect(() => {
    acknowledged = editor.acknowledged(draft, draft);
  });
  $effect(() => {
    onbusy?.(editor.busy(draft, original, views));
  });
  $effect(() => {
    const message = validation;
    untrack(() => onvalidation(validationKey, message));
  });
  onDestroy(() => {
    for (const lookup of lookups) lookup.dispose();
    onbusy?.(false);
    onvalidation(
      validationKey,
      editor.validation(
        draft,
        original,
        Object.fromEntries(
          Object.entries(views).map(([list, view]) => [list, view.busy ? { ...view, busy: false, ready: false } : view])
        ),
        editor.acknowledged(draft, draft)
      )
    );
  });
  function setCode(key: ParentCodeKey, raw: string) {
    const value = raw === '' ? null : raw;
    if (draft[key] === value) return;
    draft[key] = value;
    acknowledged = editor.acknowledged(draft, draft);
    onchange();
    onvalidation(validationKey, editor.validation(draft, original, views, acknowledged));
    onbusy?.(editor.busy(draft, original, views));
  }
  function acknowledge(accepted: boolean) {
    editor.rememberAcknowledgement(draft, draft, accepted);
    acknowledged = accepted;
    onvalidation(validationKey, editor.validation(draft, original, views, accepted));
  }
</script>

<div class="parent-code-toolbar" data-scope={scope} aria-label="Parent code safety controls">
  {#each editor.lists as list, index}
    {#if views[list]?.busy}<p role="status">Refreshing {list} choices...</p>{/if}
    {#if views[list]?.error}
      <p role="alert">{views[list]?.error}</p>
      <button type="button" disabled={disabled || views[list]?.busy} onclick={() => void lookups[index].refresh(true)}>
        Retry {list} choices
      </button>
    {/if}
  {/each}
  {#if validation}<p role="alert">{validation}</p>{/if}
  {#if warnings.length}
    <ul>
      {#each warnings as warning}<li>{warning}</li>{/each}
    </ul>
    {#if !editor.busy(draft, original, views) && editor.fields.every(({ key }) => editor.valueError(key, draft[key], original?.[key] ?? null) === null)}
      <label>
        <input
          type="checkbox"
          checked={acknowledged}
          {disabled}
          onchange={(event) => acknowledge(event.currentTarget.checked)}
        />
        Keep these parent codes exactly as entered; I have reviewed the unmatched or unchecked values.
      </label>
    {/if}
  {/if}
</div>
{@render children({ columns: editor.fields.map((field) => field.column), input })}
<FieldGuidance title="Parent code guidance and definitions">
  <p>
    Independent nullable codes. Select full Items explicitly; raw casing is preserved without completion, truncation or
    partner autofill. Each field retains its own storage length.
  </p>
  {#each editor.fields as field}
    <details>
      <summary>{field.label}: choose a full Item (maximum {field.maximum} UTF-16 characters)</summary>
      {#each editor.groups(views[field.list]?.choices ?? [], field.list) as group (group.code)}
        <button
          type="button"
          disabled={disabled || views[field.list]?.busy || capabilities[field.key] !== true}
          data-choice-for={field.key}
          data-choice-code={group.code}
          onclick={() => setCode(field.key, group.code)}
        >
          {group.code}: {group.records[0].description ?? 'NULL'}
        </button>
      {/each}
    </details>
  {/each}
  {#each editor.lists as list}
    <details>
      <summary>
        All frozen {list} reference rows ({views[list]?.choices.length ?? 0}); NULL and empty Items are metadata
      </summary>
      {#each views[list]?.choices ?? [] as definition (definition.rowId)}
        <details data-reference-row={definition.rowId} data-reference-list={definition.listName}>
          <summary>
            {definition.code === null ? 'NULL' : definition.code === '' ? '""' : definition.code}: {definition.description ??
              'NULL'}
          </summary>
          <dl>
            {#each Object.entries(definition) as [name, value]}
              <dt>{name}</dt>
              <dd
                data-property={name}
                data-value={JSON.stringify(value)}
                data-kind={value === null ? 'null' : typeof value}
                data-empty={value === '' ? 'true' : undefined}
                data-negative-zero={typeof value === 'number' && Object.is(value, -0) ? 'true' : undefined}
              >
                {value === null ? 'NULL' : value === '' ? '""' : String(value)}
              </dd>
            {/each}
          </dl>
        </details>
      {/each}
    </details>
  {/each}
</FieldGuidance>
{#snippet input(control: PaperControl, position: string)}
  {@const field = parentCodeField(control.column)}
  {#if field && control.type === 'ComboBox'}
    <input
      class="parent-code-control"
      id={`header-${field.key}`}
      data-column={field.column}
      data-source-control={control.controlName}
      style={position}
      aria-label={field.label}
      value={draft[field.key] ?? ''}
      disabled={disabled || capabilities[field.key] !== true}
      placeholder={capabilities[field.key] === true ? '' : 'Pending'}
      autocomplete="off"
      aria-invalid={editor.valueError(field.key, draft[field.key], original?.[field.key] ?? null) !== null}
      oninput={(event) => setCode(field.key, event.currentTarget.value)}
    />
  {/if}
{/snippet}

<style>
  .parent-code-toolbar {
    display: grid;
    gap: 0.3rem;
    margin-bottom: 0.5rem;
    padding: 0.5rem;
    border: 1px solid var(--vpro-border);
    font-size: 0.75rem;
  }
  p {
    margin: 0;
  }
  .parent-code-control {
    border: 1px solid var(--vpro-border);
    border-radius: 4px;
    padding: 0.5rem 0.65rem;
    background: white;
    color: var(--vpro-ink);
    font: inherit;
    line-height: 1.4;
  }
  .parent-code-control:focus {
    outline: 2px solid var(--vpro-navy);
    outline-offset: 1px;
  }
  .parent-code-control:disabled {
    color: var(--vpro-ink-muted);
    background: var(--vpro-canvas);
  }
  .parent-code-control[aria-invalid='true'] {
    border-color: var(--vpro-error);
  }
</style>
