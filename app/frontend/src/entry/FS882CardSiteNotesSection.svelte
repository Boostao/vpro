<script lang="ts">
  import { Plus, Trash2 } from '@lucide/svelte';
  import type { FS882Header } from '../../bindings/github.com/boostao/vpro/app';
  import { IS_WEB_READONLY } from '../web/runtimeMode';
  import type { FS882Controller } from './fs882FormController.svelte';

  type NullableTextKey = {
    [K in keyof FS882Header]: FS882Header[K] extends string | null ? K : never;
  }[keyof FS882Header];
  type NumberKey = {
    [K in keyof FS882Header]: FS882Header[K] extends number | null ? K : never;
  }[keyof FS882Header];

  let {
    ctrl,
    substrateTotal,
    fieldDisabled,
    isFieldDraft,
    setText,
    numDisplay,
    setNumber,
  }: {
    ctrl: FS882Controller;
    substrateTotal: number | null;
    fieldDisabled: (key: keyof FS882Header) => boolean;
    isFieldDraft: (key: keyof FS882Header) => boolean;
    setText: (key: Exclude<NullableTextKey, 'plotNumber'>, raw: string, maxLen?: number, label?: string) => void;
    numDisplay: (key: NumberKey) => string;
    setNumber: (
      key: NumberKey,
      raw: string,
      label: string,
      opts?: { integer?: boolean; min?: number; max?: number }
    ) => void;
  } = $props();
</script>

<!-- Section 5: Substrate Cover (%) -->
<section class="classic-block" data-classic-substrate-strip>
  <div class="classic-block-header">
    <span>5. Substrate Cover (%)</span>
    <span class="classic-mono">TOTAL: {substrateTotal !== null ? `${substrateTotal}%` : '—'} / 100%</span>
  </div>
  <div class="classic-grid">
    {#each [['substrateOrganicMatter', 'SubstrateOrganicMatter', 'Organic Matter'], ['substrateDecWood', 'SubstrateDecWood', 'Decaying Wood'], ['substrateBedRock', 'SubstrateBedRock', 'Bedrock'], ['substrateRocks', 'SubstrateRocks', 'Rocks'], ['substrateMineralSoil', 'SubstrateMineralSoil', 'Mineral Soil'], ['substrateWater', 'SubstrateWater', 'Water']] as const as [key, col, label] (key)}
      <div
        class="classic-cell"
        class:is-draft={isFieldDraft(key)}
        class:is-error={Boolean(ctrl.headerValidation[key])}
        style="grid-column: span 2;"
      >
        <label class="classic-label" for={`classic-${key}`}>{label}</label>
        <input
          id={`classic-${key}`}
          data-column={col}
          type="text"
          inputmode="decimal"
          class="classic-input classic-mono classic-num"
          value={numDisplay(key)}
          disabled={fieldDisabled(key)}
          oninput={(e) => setNumber(key, e.currentTarget.value, label, { min: 0, max: 100 })}
        />
      </div>
    {/each}
  </div>
</section>

<!-- Section 6: Site & Office Notes + Other Records -->
<section class="classic-block">
  <div class="classic-block-header">
    <span>6. Site Notes, Office Notes &amp; Other Data ({ctrl.children.otherList.length})</span>
    {#if !IS_WEB_READONLY}
      <button
        type="button"
        class="classic-mini-btn"
        data-classic-add-other
        disabled={ctrl.children.otherEditingDisabled || ctrl.children.otherUnsaved}
        onclick={() => ctrl.children.openNewChild('other')}
      >
        <Plus size={11} aria-hidden="true" /> Add Other Item
      </button>
    {/if}
  </div>
  <div class="classic-grid">
    <div class="classic-cell" class:is-draft={isFieldDraft('fieldNotes')} style="grid-column: span 6;" data-full-row>
      <label class="classic-label" for="classic-fieldNotes">Site / Field Notes</label>
      <textarea
        id="classic-fieldNotes"
        data-column="SiteNotes"
        rows={2}
        class="classic-textarea"
        value={ctrl.draft.fieldNotes ?? ''}
        disabled={fieldDisabled('fieldNotes')}
        oninput={(e) => setText('fieldNotes', e.currentTarget.value, 0, 'Site Notes')}></textarea>
    </div>
    <div class="classic-cell" class:is-draft={isFieldDraft('officeNotes')} style="grid-column: span 6;" data-full-row>
      <label class="classic-label" for="classic-officeNotes">Office Notes</label>
      <textarea
        id="classic-officeNotes"
        data-column="OfficeNotes"
        rows={2}
        class="classic-textarea"
        value={ctrl.draft.officeNotes ?? ''}
        disabled={fieldDisabled('officeNotes')}
        oninput={(e) => setText('officeNotes', e.currentTarget.value, 0, 'Office Notes')}></textarea>
    </div>
  </div>
  {#if ctrl.children.otherList.length > 0}
    <div class="classic-table-wrap">
      <table class="classic-table">
        <thead>
          <tr>
            <th>Data Name</th>
            <th>Data Item</th>
            <th>User 1</th>
            <th>User 2</th>
            <th>User 3</th>
            {#if !IS_WEB_READONLY}<th style="width: 34px;">Del</th>{/if}
          </tr>
        </thead>
        <tbody>
          {#each ctrl.children.otherList as row (row.id)}
            {@const oDraft = ctrl.children.otherDrafts[String(row.id)]}
            <tr class:is-draft={Boolean(oDraft)}>
              <td>
                <input
                  type="text"
                  class="classic-input"
                  aria-label={`Other data name row ${row.id}`}
                  value={String(oDraft?.dataName?.raw ?? row.dataName ?? '')}
                  disabled={IS_WEB_READONLY || ctrl.children.otherEditingDisabled}
                  oninput={(e) => ctrl.children.stageOtherCell(row.id, 'DataName', e.currentTarget.value)}
                />
              </td>
              <td>
                <input
                  type="text"
                  class="classic-input"
                  aria-label={`Other data item row ${row.id}`}
                  value={String(oDraft?.dataItem?.raw ?? row.dataItem ?? '')}
                  disabled={IS_WEB_READONLY || ctrl.children.otherEditingDisabled}
                  oninput={(e) => ctrl.children.stageOtherCell(row.id, 'DataItem', e.currentTarget.value)}
                />
              </td>
              <td>
                <input
                  type="text"
                  class="classic-input"
                  aria-label={`Other user item 1 row ${row.id}`}
                  value={String(oDraft?.userItem1?.raw ?? row.userItem1 ?? '')}
                  disabled={IS_WEB_READONLY || ctrl.children.otherEditingDisabled}
                  oninput={(e) => ctrl.children.stageOtherCell(row.id, 'UserItem1', e.currentTarget.value)}
                />
              </td>
              <td>
                <input
                  type="text"
                  class="classic-input"
                  aria-label={`Other user item 2 row ${row.id}`}
                  value={String(oDraft?.userItem2?.raw ?? row.userItem2 ?? '')}
                  disabled={IS_WEB_READONLY || ctrl.children.otherEditingDisabled}
                  oninput={(e) => ctrl.children.stageOtherCell(row.id, 'UserItem2', e.currentTarget.value)}
                />
              </td>
              <td>
                <input
                  type="text"
                  class="classic-input"
                  aria-label={`Other user item 3 row ${row.id}`}
                  value={String(oDraft?.userItem3?.raw ?? row.userItem3 ?? '')}
                  disabled={IS_WEB_READONLY || ctrl.children.otherEditingDisabled}
                  oninput={(e) => ctrl.children.stageOtherCell(row.id, 'UserItem3', e.currentTarget.value)}
                />
              </td>
              {#if !IS_WEB_READONLY}
                <td>
                  <button
                    type="button"
                    class="classic-mini-btn classic-mini-btn-danger"
                    title="Delete other row"
                    aria-label="Delete other row"
                    disabled={ctrl.children.otherEditingDisabled || ctrl.children.otherUnsaved}
                    onclick={() => void ctrl.children.deleteSourceChild('SubOtherXL', row.id)}
                  >
                    <Trash2 size={11} aria-hidden="true" />
                  </button>
                </td>
              {/if}
            </tr>
          {/each}
        </tbody>
      </table>
    </div>
  {/if}
</section>
