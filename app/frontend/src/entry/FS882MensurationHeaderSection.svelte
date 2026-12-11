<script lang="ts">
  import { Plus, Save, Trash2 } from '@lucide/svelte';
  import type { TreePlotRecord } from '../../bindings/github.com/boostao/vpro/app/internal/vprocore/models';
  import { formatDateForDisplay } from './fs882FieldConstraints';
  import { treePlotKey } from './mensurationDraft';

  let {
    sortedHeaders,
    selectedHeaderKey,
    headerEdit,
    headerDirty,
    isReadOnly,
    saving,
    onSelectHeader,
    onStartNewHeader,
    onSaveHeader,
    onDeleteHeader,
    onPatchHeader,
    onUpdateHeaderNumber,
    onUpdateHeaderInt,
  }: {
    sortedHeaders: TreePlotRecord[];
    selectedHeaderKey: string;
    headerEdit: TreePlotRecord | null;
    headerDirty: boolean;
    isReadOnly: boolean;
    saving: boolean;
    onSelectHeader: (key: string) => void;
    onStartNewHeader: () => void;
    onSaveHeader: () => void;
    onDeleteHeader: () => void;
    onPatchHeader: (patch: Partial<TreePlotRecord>) => void;
    onUpdateHeaderNumber: (key: 'baf' | 'dbhLimit' | 'plotSize', raw: string, label: string) => void;
    onUpdateHeaderInt: (key: 'measurementId' | 'standAge', raw: string, label: string) => void;
  } = $props();

  let rawDate = $state<string | null>(null);
  let lastHeaderKey = '';

  $effect(() => {
    const key = `${selectedHeaderKey}:${headerDirty ? '1' : '0'}`;
    if (selectedHeaderKey !== lastHeaderKey || !headerDirty) {
      lastHeaderKey = selectedHeaderKey;
      rawDate = null;
    }
    void key;
  });

  const dateDisplayValue = $derived(rawDate !== null ? rawDate : formatDateForDisplay(headerEdit?.date));

  function handleDateInput(raw: string) {
    rawDate = raw;
    onPatchHeader({ date: raw || null });
  }
</script>

<!-- SubPlot / Measurement Selector -->
<section class="classic-block" data-mensuration-header-section data-help-id="mensuration.tree_plot">
  <div class="classic-block-header">
    <span>1. Tree Plot Header (SubPlot &amp; Measurement)</span>
    <div class="flex flex-wrap items-center gap-1">
      {#if sortedHeaders.length > 0}
        <select
          id="mens-header-select"
          aria-label="Select mensuration subplot and measurement"
          data-mensuration-header-select
          data-help-field="SubPlot"
          class="classic-select classic-mono"
          style="width: auto; min-width: 140px;"
          value={selectedHeaderKey}
          onchange={(e) => onSelectHeader(e.currentTarget.value)}
        >
          {#each sortedHeaders as h (treePlotKey(h))}
            <option value={treePlotKey(h)}>
              SubPlot {h.subPlot} · Meas #{h.measurementId}{h.date ? ` (${formatDateForDisplay(h.date)})` : ''}
            </option>
          {/each}
        </select>
      {/if}
      {#if !isReadOnly}
        <button
          type="button"
          class="classic-mini-btn"
          data-mensuration-new-header
          disabled={saving}
          onclick={onStartNewHeader}
        >
          <Plus size={11} aria-hidden="true" /> New SubPlot
        </button>
        <button
          type="button"
          class="classic-mini-btn classic-mini-btn-primary"
          data-mensuration-save-header
          disabled={saving || !headerEdit}
          onclick={onSaveHeader}
        >
          <Save size={11} aria-hidden="true" /> Save Header
        </button>
        <button
          type="button"
          class="classic-mini-btn classic-mini-btn-danger"
          data-mensuration-delete-header
          disabled={saving || !headerEdit || sortedHeaders.length === 0}
          onclick={onDeleteHeader}
        >
          <Trash2 size={11} aria-hidden="true" /> Delete Header
        </button>
      {/if}
    </div>
  </div>

  {#if headerEdit}
    <div class="classic-grid" class:is-draft={headerDirty}>
      <div class="classic-cell" style="grid-column: span 2;">
        <label class="classic-label" for="mens-subPlot">SubPlot</label>
        <input
          id="mens-subPlot"
          data-mens-field="SubPlot"
          data-help-field="SubPlot"
          type="text"
          class="classic-input classic-mono font-semibold"
          value={headerEdit.subPlot}
          disabled={isReadOnly}
          oninput={(e) => onPatchHeader({ subPlot: e.currentTarget.value })}
        />
      </div>
      <div class="classic-cell" style="grid-column: span 2;">
        <label class="classic-label" for="mens-measurementId">Measurement ID</label>
        <input
          id="mens-measurementId"
          data-mens-field="MeasurementID"
          data-help-field="MeasurementID"
          type="text"
          inputmode="numeric"
          class="classic-input classic-mono classic-num"
          value={String(headerEdit.measurementId)}
          disabled={isReadOnly}
          oninput={(e) => onUpdateHeaderInt('measurementId', e.currentTarget.value, 'MeasurementID')}
        />
      </div>
      <div class="classic-cell" style="grid-column: span 3;">
        <label class="classic-label" for="mens-mensurationId">Mensuration ID</label>
        <input
          id="mens-mensurationId"
          data-mens-field="MensurationID"
          data-help-field="MensurationID"
          type="text"
          class="classic-input classic-mono"
          value={headerEdit.mensurationId ?? ''}
          disabled={isReadOnly}
          oninput={(e) => onPatchHeader({ mensurationId: e.currentTarget.value || null })}
        />
      </div>
      <div class="classic-cell" style="grid-column: span 3;">
        <label class="classic-label" for="mens-treeSurveyor">Tree Surveyor</label>
        <input
          id="mens-treeSurveyor"
          data-mens-field="TreeSurveyor"
          data-help-field="TreeSurveyor"
          type="text"
          class="classic-input"
          value={headerEdit.treeSurveyor ?? ''}
          disabled={isReadOnly}
          oninput={(e) => onPatchHeader({ treeSurveyor: e.currentTarget.value || null })}
        />
      </div>
      <div class="classic-cell" style="grid-column: span 2;">
        <label class="classic-label" for="mens-date">Date</label>
        <input
          id="mens-date"
          data-mens-field="Date"
          data-help-field="Date"
          type="text"
          placeholder="YYYY-MM-DD"
          class="classic-input classic-mono"
          value={dateDisplayValue}
          disabled={isReadOnly}
          oninput={(e) => handleDateInput(e.currentTarget.value)}
        />
      </div>
    </div>

    <!-- 5 Plot-Type Checkboxes -->
    <div class="classic-check-row" data-mens-plot-types>
      {#each [['cruisePlot', 'Cruise Plot'], ['cwdPlot', 'CWD Plot'], ['wildlifePlot', 'Wildlife Plot'], ['informalPlot', 'Informal Plot'], ['siteIndexPlot', 'Site Index Plot']] as const as [key, label] (key)}
        <label class="classic-check-label">
          <input
            id={`mens-${key}`}
            type="checkbox"
            data-mens-field={key}
            data-help-field={key}
            checked={headerEdit[key]}
            disabled={isReadOnly}
            onchange={(e) => onPatchHeader({ [key]: e.currentTarget.checked })}
          />
          {label}
        </label>
      {/each}
    </div>

    <div class="classic-grid">
      <div class="classic-cell" style="grid-column: span 2;">
        <label class="classic-label" for="mens-baf">BAF</label>
        <input
          id="mens-baf"
          data-mens-field="BAF"
          data-help-field="BAF"
          type="text"
          inputmode="decimal"
          class="classic-input classic-mono classic-num"
          value={headerEdit.baf == null ? '' : String(headerEdit.baf)}
          disabled={isReadOnly}
          oninput={(e) => onUpdateHeaderNumber('baf', e.currentTarget.value, 'BAF')}
        />
      </div>
      <div class="classic-cell" style="grid-column: span 2;">
        <label class="classic-label" for="mens-dbhLimit">DBH Limit (cm)</label>
        <input
          id="mens-dbhLimit"
          data-mens-field="DBHLimit"
          data-help-field="DBHLimit"
          type="text"
          inputmode="decimal"
          class="classic-input classic-mono classic-num"
          value={headerEdit.dbhLimit == null ? '' : String(headerEdit.dbhLimit)}
          disabled={isReadOnly}
          oninput={(e) => onUpdateHeaderNumber('dbhLimit', e.currentTarget.value, 'DBHLimit')}
        />
      </div>
      <div class="classic-cell" style="grid-column: span 2;">
        <label class="classic-label" for="mens-standAge">Stand Age</label>
        <input
          id="mens-standAge"
          data-mens-field="StandAge"
          data-help-field="StandAge"
          type="text"
          inputmode="numeric"
          class="classic-input classic-mono classic-num"
          value={headerEdit.standAge == null ? '' : String(headerEdit.standAge)}
          disabled={isReadOnly}
          oninput={(e) => onUpdateHeaderInt('standAge', e.currentTarget.value, 'StandAge')}
        />
      </div>
      <div class="classic-cell" style="grid-column: span 2;">
        <label class="classic-label" for="mens-plotSize">Plot Size</label>
        <input
          id="mens-plotSize"
          data-mens-field="PlotSize"
          data-help-field="PlotSize"
          type="text"
          inputmode="decimal"
          class="classic-input classic-mono classic-num"
          value={headerEdit.plotSize == null ? '' : String(headerEdit.plotSize)}
          disabled={isReadOnly}
          oninput={(e) => onUpdateHeaderNumber('plotSize', e.currentTarget.value, 'PlotSize')}
        />
      </div>
      <div class="classic-cell" style="grid-column: span 2;">
        <label class="classic-label" for="mens-seralStage">Seral Stage</label>
        <input
          id="mens-seralStage"
          data-mens-field="SeralStage"
          data-help-field="SeralStage"
          type="text"
          class="classic-input classic-mono"
          value={headerEdit.seralStage ?? ''}
          disabled={isReadOnly}
          oninput={(e) => onPatchHeader({ seralStage: e.currentTarget.value || null })}
        />
      </div>
      <div class="classic-cell" style="grid-column: span 2;">
        <label class="classic-label" for="mens-becSiteUnit">BEC Site Unit</label>
        <input
          id="mens-becSiteUnit"
          data-mens-field="BECSiteUnit"
          data-help-field="BECSiteUnit"
          type="text"
          class="classic-input classic-mono"
          value={headerEdit.becSiteUnit ?? ''}
          disabled={isReadOnly}
          oninput={(e) => onPatchHeader({ becSiteUnit: e.currentTarget.value || null })}
        />
      </div>
      <div class="classic-cell" style="grid-column: span 12;" data-full-row>
        <label class="classic-label" for="mens-comment">Mensuration Comment</label>
        <textarea
          id="mens-comment"
          data-mens-field="Comment"
          data-help-field="Comment"
          rows={2}
          class="classic-textarea"
          value={headerEdit.comment ?? ''}
          disabled={isReadOnly}
          oninput={(e) => onPatchHeader({ comment: e.currentTarget.value || null })}></textarea>
      </div>
    </div>
  {/if}
</section>
