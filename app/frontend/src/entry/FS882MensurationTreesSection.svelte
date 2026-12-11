<script lang="ts">
  import { ChevronDown, ChevronRight, Plus, Save, Trash2 } from '@lucide/svelte';
  import type { TreeRowRecord } from '../../bindings/github.com/boostao/vpro/app/internal/vprocore/models';
  import LibraryCombobox from './LibraryCombobox.svelte';
  import { resolveLibraryOption, type LibraryOption } from './libraryComboboxHelpers';
  import { formatPathologySummary, treeRowKey } from './mensurationDraft';

  type TreeNumericKey =
    | 'treeNum'
    | 'countAge'
    | 'totalAge'
    | 'treeHealth'
    | 'conks'
    | 'blindConks'
    | 'scars'
    | 'forkOrCrook'
    | 'frostCrack'
    | 'mistletoe'
    | 'rottenBranch'
    | 'deadOrBrokenTop'
    | 'appearance'
    | 'crownCondition'
    | 'barkRetention'
    | 'woodCondition'
    | 'lichenLoading'
    | 'mossLoading';

  type TreeFloatKey = 'dbh' | 'totalHtCalc' | 'countHt' | 'ht2LiveCrown' | 'si50';

  let {
    visibleTrees,
    treeDrafts,
    dirtyTreeKeys,
    expandedPathology,
    isReadOnly,
    saving,
    treeSpeciesOptions = [],
    crownClassOptions = [],
    woodConditionOptions = [],
    lichenLoadingOptions = [],
    onAddTreeRow,
    onUpdateTreeRow,
    onSetTreeNumeric,
    onSetTreeFloat,
    onTogglePathology,
    onSaveTreeRow,
    onDeleteTreeRow,
  }: {
    visibleTrees: TreeRowRecord[];
    treeDrafts: TreeRowRecord[];
    dirtyTreeKeys: Record<string, boolean>;
    expandedPathology: Record<string, boolean>;
    isReadOnly: boolean;
    saving: boolean;
    treeSpeciesOptions?: readonly LibraryOption[];
    crownClassOptions?: readonly LibraryOption[];
    woodConditionOptions?: readonly LibraryOption[];
    lichenLoadingOptions?: readonly LibraryOption[];
    onAddTreeRow: () => void;
    onUpdateTreeRow: (draftIdx: number, patch: Partial<TreeRowRecord>) => void;
    onSetTreeNumeric: (draftIdx: number, key: TreeNumericKey, raw: string, label: string, byteField?: boolean) => void;
    onSetTreeFloat: (draftIdx: number, key: TreeFloatKey, raw: string, label: string, single?: boolean) => void;
    onTogglePathology: (rowKey: string) => void;
    onSaveTreeRow: (draftIdx: number) => void;
    onDeleteTreeRow: (draftIdx: number) => void;
  } = $props();
</script>

<!-- Section 2: Compact Ruled Tree Table -->
<section class="classic-block" data-mensuration-trees-section data-help-id="mensuration.trees">
  <div class="classic-block-header">
    <span>2. Measured Trees ({visibleTrees.length})</span>
    {#if !isReadOnly}
      <button
        type="button"
        class="classic-mini-btn classic-mini-btn-primary"
        data-mensuration-add-tree
        disabled={saving}
        onclick={onAddTreeRow}
      >
        <Plus size={11} aria-hidden="true" /> Add Tree Row
      </button>
    {/if}
  </div>
  <div class="classic-table-wrap">
    <table class="classic-table">
      <thead>
        <tr>
          <th>#</th>
          <th>Spp</th>
          <th>DBH</th>
          <th>Tot Ht</th>
          <th>Cnt Age</th>
          <th>Cnt Ht</th>
          <th>Tot Age</th>
          <th>Hlth</th>
          <th>Orig</th>
          <th>Crwn</th>
          <th>Ht2LC</th>
          <th>L/D</th>
          <th>Path / Wildlife</th>
          <th>SI50</th>
          <th>Tree Notes</th>
          {#if !isReadOnly}<th style="width: 66px;">Actions</th>{/if}
        </tr>
      </thead>
      <tbody>
        {#each visibleTrees as row, vIdx (treeRowKey(row, vIdx))}
          {@const draftIdx = treeDrafts.indexOf(row)}
          {@const rKey = treeRowKey(row, draftIdx)}
          {@const isExpanded = Boolean(expandedPathology[rKey])}
          {@const resolvedTreeSpp = resolveLibraryOption(treeSpeciesOptions, row.treeSpp)}
          <tr class:is-draft={Boolean(dirtyTreeKeys[rKey])} data-mens-tree-row={row.treeNum ?? vIdx}>
            <td style="width: 44px;">
              <input
                id={`mens-${rKey}-treeNum`}
                data-help-field="TreeNum"
                type="text"
                inputmode="numeric"
                class="classic-input classic-mono classic-num font-semibold"
                aria-label={`Tree number row ${vIdx + 1}`}
                value={row.treeNum == null ? '' : String(row.treeNum)}
                disabled={isReadOnly}
                oninput={(e) => onSetTreeNumeric(draftIdx, 'treeNum', e.currentTarget.value, 'TreeNum')}
              />
            </td>
            <td style="min-width: 96px;">
              <div class="mens-tree-spp-cell" data-mens-tree-spp-cell={row.treeNum ?? vIdx}>
                <LibraryCombobox
                  id={`mens-${rKey}-treeSpp`}
                  dataColumn="TreeSpp"
                  dataHelpField="TreeSpp"
                  ariaLabel={`Tree species row ${vIdx + 1}`}
                  className="classic-input classic-mono font-semibold"
                  value={row.treeSpp ?? ''}
                  options={treeSpeciesOptions}
                  disabled={isReadOnly}
                  compact={true}
                  showUnmatchedHint={true}
                  onValueChange={(next) => onUpdateTreeRow(draftIdx, { treeSpp: next || null })}
                />
                {#if row.treeSpp?.trim()}
                  {#if resolvedTreeSpp?.description}
                    <span
                      class="mens-tree-spp-name"
                      data-mens-tree-spp-name={row.treeNum ?? vIdx}
                      title={`${resolvedTreeSpp.code} — ${resolvedTreeSpp.description}`}
                    >
                      {resolvedTreeSpp.description}
                    </span>
                  {:else if treeSpeciesOptions.length > 0}
                    <span
                      class="mens-tree-spp-unrecognized"
                      data-mens-tree-spp-unrecognized={row.treeNum ?? vIdx}
                      title="Tree species code not found in USysAllSpecs — custom codes are still permitted"
                    >
                      Custom code
                    </span>
                  {/if}
                {/if}
              </div>
            </td>
            <td style="width: 52px;">
              <input
                id={`mens-${rKey}-dbh`}
                data-help-field="DBH"
                type="text"
                inputmode="decimal"
                class="classic-input classic-mono classic-num"
                aria-label={`DBH row ${vIdx + 1}`}
                value={row.dbh == null ? '' : String(row.dbh)}
                disabled={isReadOnly}
                oninput={(e) => onSetTreeFloat(draftIdx, 'dbh', e.currentTarget.value, 'DBH')}
              />
            </td>
            <td style="width: 52px;">
              <input
                id={`mens-${rKey}-totalHtCalc`}
                data-help-field="TotalHtCalc"
                type="text"
                inputmode="decimal"
                class="classic-input classic-mono classic-num"
                aria-label={`Total height row ${vIdx + 1}`}
                value={row.totalHtCalc == null ? '' : String(row.totalHtCalc)}
                disabled={isReadOnly}
                oninput={(e) => onSetTreeFloat(draftIdx, 'totalHtCalc', e.currentTarget.value, 'TotalHtCalc')}
              />
            </td>
            <td style="width: 48px;">
              <input
                id={`mens-${rKey}-countAge`}
                data-help-field="CountAge"
                type="text"
                inputmode="numeric"
                class="classic-input classic-mono classic-num"
                aria-label={`Count age row ${vIdx + 1}`}
                value={row.countAge == null ? '' : String(row.countAge)}
                disabled={isReadOnly}
                oninput={(e) => onSetTreeNumeric(draftIdx, 'countAge', e.currentTarget.value, 'CountAge')}
              />
            </td>
            <td style="width: 48px;">
              <input
                id={`mens-${rKey}-countHt`}
                data-help-field="CountHT"
                type="text"
                inputmode="decimal"
                class="classic-input classic-mono classic-num"
                aria-label={`Count height row ${vIdx + 1}`}
                value={row.countHt == null ? '' : String(row.countHt)}
                disabled={isReadOnly}
                oninput={(e) => onSetTreeFloat(draftIdx, 'countHt', e.currentTarget.value, 'CountHT')}
              />
            </td>
            <td style="width: 48px;">
              <input
                id={`mens-${rKey}-totalAge`}
                data-help-field="TotalAge"
                type="text"
                inputmode="numeric"
                class="classic-input classic-mono classic-num"
                aria-label={`Total age row ${vIdx + 1}`}
                value={row.totalAge == null ? '' : String(row.totalAge)}
                disabled={isReadOnly}
                oninput={(e) => onSetTreeNumeric(draftIdx, 'totalAge', e.currentTarget.value, 'TotalAge')}
              />
            </td>
            <td style="width: 42px;">
              <input
                id={`mens-${rKey}-treeHealth`}
                data-help-field="TreeHealth"
                type="text"
                inputmode="numeric"
                class="classic-input classic-mono classic-num"
                aria-label={`Tree health row ${vIdx + 1}`}
                value={row.treeHealth == null ? '' : String(row.treeHealth)}
                disabled={isReadOnly}
                oninput={(e) => onSetTreeNumeric(draftIdx, 'treeHealth', e.currentTarget.value, 'TreeHealth', true)}
              />
            </td>
            <td style="width: 38px;">
              <input
                id={`mens-${rKey}-treeOrigin`}
                data-help-field="TreeOrigin"
                type="text"
                maxlength={1}
                class="classic-input classic-mono"
                aria-label={`Tree origin row ${vIdx + 1}`}
                value={row.treeOrigin ?? ''}
                disabled={isReadOnly}
                oninput={(e) => onUpdateTreeRow(draftIdx, { treeOrigin: e.currentTarget.value || null })}
              />
            </td>
            <td style="min-width: 56px; width: 60px;">
              <LibraryCombobox
                id={`mens-${rKey}-crownClass`}
                dataColumn="CrownClass"
                dataHelpField="CrownClass"
                ariaLabel={`Crown class row ${vIdx + 1}`}
                className="classic-input classic-mono"
                value={row.crownClass ?? ''}
                options={crownClassOptions}
                disabled={isReadOnly}
                compact={true}
                showUnmatchedHint={true}
                onValueChange={(next) => onUpdateTreeRow(draftIdx, { crownClass: next || null })}
              />
            </td>
            <td style="width: 48px;">
              <input
                id={`mens-${rKey}-ht2LiveCrown`}
                data-help-field="Ht2LiveCrown"
                type="text"
                inputmode="decimal"
                class="classic-input classic-mono classic-num"
                aria-label={`Height to live crown row ${vIdx + 1}`}
                value={row.ht2LiveCrown == null ? '' : String(row.ht2LiveCrown)}
                disabled={isReadOnly}
                oninput={(e) => onSetTreeFloat(draftIdx, 'ht2LiveCrown', e.currentTarget.value, 'Ht2LiveCrown')}
              />
            </td>
            <td style="width: 46px;">
              <input
                id={`mens-${rKey}-liveDead`}
                data-help-field="LiveDead"
                type="text"
                class="classic-input classic-mono"
                aria-label={`Live or dead row ${vIdx + 1}`}
                value={row.liveDead ?? ''}
                disabled={isReadOnly}
                oninput={(e) => onUpdateTreeRow(draftIdx, { liveDead: e.currentTarget.value || null })}
              />
            </td>
            <td style="min-width: 96px;">
              <button
                type="button"
                class="classic-mini-btn w-full justify-between"
                data-mens-pathology-toggle={rKey}
                data-help-id="mensuration.tree_damage_wildlife"
                aria-expanded={isExpanded}
                onclick={() => onTogglePathology(rKey)}
              >
                <span class="truncate max-w-[82px]">{formatPathologySummary(row)}</span>
                {#if isExpanded}<ChevronDown size={11} aria-hidden="true" />{:else}<ChevronRight
                    size={11}
                    aria-hidden="true"
                  />{/if}
              </button>
            </td>
            <td style="width: 50px;">
              <input
                id={`mens-${rKey}-si50`}
                data-help-field="SI50"
                type="text"
                inputmode="decimal"
                class="classic-input classic-mono classic-num"
                aria-label={`SI50 row ${vIdx + 1}`}
                value={row.si50 == null ? '' : String(row.si50)}
                disabled={isReadOnly}
                oninput={(e) => onSetTreeFloat(draftIdx, 'si50', e.currentTarget.value, 'SI50', false)}
              />
            </td>
            <td style="min-width: 90px;">
              <input
                id={`mens-${rKey}-treeNotes`}
                data-help-field="TreeNotes"
                type="text"
                class="classic-input"
                aria-label={`Tree notes row ${vIdx + 1}`}
                value={row.treeNotes ?? ''}
                disabled={isReadOnly}
                oninput={(e) => onUpdateTreeRow(draftIdx, { treeNotes: e.currentTarget.value || null })}
              />
            </td>
            {#if !isReadOnly}
              <td>
                <div class="flex items-center gap-0.5">
                  <button
                    type="button"
                    class="classic-mini-btn classic-mini-btn-primary"
                    data-mens-save-tree={row.treeNum ?? vIdx}
                    title="Save tree row"
                    aria-label={`Save tree row ${vIdx + 1}`}
                    disabled={saving}
                    onclick={() => onSaveTreeRow(draftIdx)}
                  >
                    <Save size={11} aria-hidden="true" />
                  </button>
                  <button
                    type="button"
                    class="classic-mini-btn classic-mini-btn-danger"
                    data-mens-delete-tree={row.treeNum ?? vIdx}
                    title="Delete tree row"
                    aria-label={`Delete tree row ${vIdx + 1}`}
                    disabled={saving}
                    onclick={() => onDeleteTreeRow(draftIdx)}
                  >
                    <Trash2 size={11} aria-hidden="true" />
                  </button>
                </div>
              </td>
            {/if}
          </tr>

          {#if isExpanded}
            <tr data-mens-pathology-drawer={rKey} data-help-id="mensuration.tree_damage_wildlife">
              <td colspan={isReadOnly ? 15 : 16} class="bg-white/90 p-2">
                <div class="text-[10px] font-bold uppercase tracking-wider text-vpro-navy mb-1">
                  Tree #{row.treeNum ?? '—'} — Pathology, Damage &amp; Wildlife Attributes
                </div>
                <div class="classic-grid border border-vpro-border">
                  {#each [['conks', 'Conks'], ['blindConks', 'Blind Conks'], ['scars', 'Scars'], ['forkOrCrook', 'Fork / Crook'], ['frostCrack', 'Frost Crack'], ['mistletoe', 'Mistletoe'], ['rottenBranch', 'Rotten Br.'], ['deadOrBrokenTop', 'Dead/Brk Top'], ['appearance', 'Appearance'], ['crownCondition', 'Crown Cond.'], ['barkRetention', 'Bark Ret.'], ['woodCondition', 'Wood Cond.'], ['lichenLoading', 'Lichen Load'], ['mossLoading', 'Moss Load']] as const as [bKey, bLabel] (bKey)}
                    <div class="classic-cell" style="grid-column: span 2;">
                      <label class="classic-label" for={`mens-${rKey}-${bKey}`}>{bLabel}</label>
                      {#if bKey === 'woodCondition'}
                        <LibraryCombobox
                          id={`mens-${rKey}-${bKey}`}
                          dataColumn="WoodCondition"
                          dataHelpField={bKey}
                          ariaLabel={`${bLabel} row ${vIdx + 1}`}
                          className="classic-input classic-mono classic-num"
                          value={row[bKey] == null ? '' : String(row[bKey])}
                          options={woodConditionOptions}
                          disabled={isReadOnly}
                          compact={true}
                          showUnmatchedHint={true}
                          onValueChange={(next) => onSetTreeNumeric(draftIdx, bKey, next, bLabel, true)}
                        />
                      {:else if bKey === 'lichenLoading'}
                        <LibraryCombobox
                          id={`mens-${rKey}-${bKey}`}
                          dataColumn="LichenLoading"
                          dataHelpField={bKey}
                          ariaLabel={`${bLabel} row ${vIdx + 1}`}
                          className="classic-input classic-mono classic-num"
                          value={row[bKey] == null ? '' : String(row[bKey])}
                          options={lichenLoadingOptions}
                          disabled={isReadOnly}
                          compact={true}
                          showUnmatchedHint={true}
                          onValueChange={(next) => onSetTreeNumeric(draftIdx, bKey, next, bLabel, true)}
                        />
                      {:else}
                        <input
                          id={`mens-${rKey}-${bKey}`}
                          data-help-field={bKey}
                          type="text"
                          inputmode="numeric"
                          class="classic-input classic-mono classic-num"
                          value={row[bKey] == null ? '' : String(row[bKey])}
                          disabled={isReadOnly}
                          oninput={(e) => onSetTreeNumeric(draftIdx, bKey, e.currentTarget.value, bLabel, true)}
                        />
                      {/if}
                    </div>
                  {/each}
                  <div class="classic-cell" style="grid-column: span 2;">
                    <label class="classic-label" for={`mens-${rKey}-dmgType`}>Damage Type</label>
                    <input
                      id={`mens-${rKey}-dmgType`}
                      data-help-field="DamageType"
                      type="text"
                      maxlength={3}
                      class="classic-input classic-mono"
                      value={row.damageType ?? ''}
                      disabled={isReadOnly}
                      oninput={(e) => onUpdateTreeRow(draftIdx, { damageType: e.currentTarget.value || null })}
                    />
                  </div>
                  <div class="classic-cell" style="grid-column: span 2;">
                    <label class="classic-label" for={`mens-${rKey}-dmgSev`}>Damage Sev.</label>
                    <input
                      id={`mens-${rKey}-dmgSev`}
                      data-help-field="DamageSeverity"
                      type="text"
                      maxlength={1}
                      class="classic-input classic-mono"
                      value={row.damageSeverity ?? ''}
                      disabled={isReadOnly}
                      oninput={(e) => onUpdateTreeRow(draftIdx, { damageSeverity: e.currentTarget.value || null })}
                    />
                  </div>
                  <div class="classic-cell" style="grid-column: span 4;">
                    <label class="classic-label" for={`mens-${rKey}-wlUse`}>Wildlife Use</label>
                    <input
                      id={`mens-${rKey}-wlUse`}
                      data-help-field="WildLifeUse"
                      type="text"
                      maxlength={17}
                      class="classic-input classic-mono"
                      value={row.wildLifeUse ?? ''}
                      disabled={isReadOnly}
                      oninput={(e) => onUpdateTreeRow(draftIdx, { wildLifeUse: e.currentTarget.value || null })}
                    />
                  </div>
                </div>
              </td>
            </tr>
          {/if}
        {:else}
          <tr>
            <td colspan={isReadOnly ? 15 : 16} class="text-center italic py-2 text-vpro-ink-muted">
              No measured trees recorded for this subplot.
            </td>
          </tr>
        {/each}
      </tbody>
    </table>
  </div>
</section>

<style>
  .mens-tree-spp-cell {
    display: flex;
    flex-direction: column;
    gap: 0.08rem;
    min-width: 0;
  }

  .mens-tree-spp-name {
    font-style: italic;
    font-size: 0.62rem;
    line-height: 1.15;
    color: var(--vpro-ink-secondary);
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    max-width: 11rem;
  }

  .mens-tree-spp-unrecognized {
    font-style: italic;
    font-size: 0.6rem;
    line-height: 1.15;
    color: var(--vpro-warning-ink, #7c4a03);
    white-space: nowrap;
  }
</style>
