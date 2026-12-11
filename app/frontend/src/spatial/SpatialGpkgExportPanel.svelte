<script lang="ts">
  import type { GeoPackageExportOutcome } from '../../bindings/github.com/boostao/vpro/app/internal/interchange/models';
  import { IS_WEB_READONLY } from '../web/runtimeMode';
  import type { SpatialGpkgExportInput } from './geospatialWorkbench';
  import { buildDefaultGpkgFilename, chooseSpatialSaveFile, extractParentDirectory } from './spatialExportDialogs';

  let {
    project = '',
    su = '',
    gpkgDestPath = $bindable(''),
    gpkgExporting = false,
    gpkgOutcome = null,
    loading = false,
    mutating = false,
    onChooseSaveFile,
    onExport,
    onClose,
  }: {
    project?: string;
    su?: string;
    gpkgDestPath?: string;
    gpkgExporting?: boolean;
    gpkgOutcome?: GeoPackageExportOutcome | null;
    loading?: boolean;
    mutating?: boolean;
    onChooseSaveFile?: () => Promise<string>;
    onExport: (opts: SpatialGpkgExportInput) => Promise<void> | void;
    onClose: () => void;
  } = $props();

  let gpkgCrs = $state<'EPSG:3005' | 'EPSG:4326'>('EPSG:3005');
  let gpkgIncludeAttributes = $state(true);
  let gpkgIncludeUnlocated = $state(false);
  let pickingPath = $state(false);

  async function browseGpkgPath(): Promise<string> {
    if (IS_WEB_READONLY || pickingPath) return '';
    pickingPath = true;
    try {
      const chosen = onChooseSaveFile
        ? await onChooseSaveFile()
        : await chooseSpatialSaveFile({
            title: 'Save GeoPackage (.gpkg)',
            defaultFilename: buildDefaultGpkgFilename(project, su),
            defaultExt: '.gpkg',
            filterDisplayName: 'GeoPackage (*.gpkg)',
            filterPattern: '*.gpkg',
            directory: extractParentDirectory(gpkgDestPath) || undefined,
          });
      if (chosen) {
        gpkgDestPath = chosen;
      }
      return chosen;
    } finally {
      pickingPath = false;
    }
  }

  async function runExport() {
    let targetPath = gpkgDestPath.trim();
    if (!IS_WEB_READONLY && !targetPath) {
      targetPath = await browseGpkgPath();
      if (!targetPath) return;
    }
    await onExport({
      destinationPath: targetPath,
      crs: gpkgCrs,
      includeAttributeTables: gpkgIncludeAttributes,
      includeUnlocatedPlots: gpkgIncludeUnlocated,
    });
  }
</script>

<div class="wb-card wb-gpkg-panel" data-gpkg-export-panel>
  <h2>{IS_WEB_READONLY ? 'Download GeoPackage (.gpkg)' : 'Export GeoPackage (.gpkg)'}</h2>
  <p class="wb-muted">
    {IS_WEB_READONLY
      ? 'Download scoped plots as a GIS-ready GeoPackage with optional vegetation and soil tables.'
      : 'Save scoped plots as a QGIS or ArcGIS GeoPackage file in BC Albers or NAD83 Lat/Lon.'}
  </p>
  <div class="wb-gpkg-grid">
    {#if !IS_WEB_READONLY}
      <label class="wb-gpkg-field">
        <span>Destination GeoPackage (.gpkg) File</span>
        <div class="wb-path-picker-row">
          <input
            type="text"
            class="wb-input wb-path-input"
            data-gpkg-dest-input
            bind:value={gpkgDestPath}
            placeholder="Choose a destination .gpkg file..."
            disabled={gpkgExporting || pickingPath}
          />
          <button
            type="button"
            class="wb-btn"
            data-gpkg-browse-btn
            disabled={gpkgExporting || pickingPath || loading || mutating}
            onclick={() => void browseGpkgPath()}
          >
            {pickingPath ? 'Choosing...' : 'Browse...'}
          </button>
        </div>
      </label>
    {/if}
    <label class="wb-gpkg-field">
      <span>Coordinate Reference System (CRS)</span>
      <select class="wb-input" data-gpkg-crs-select bind:value={gpkgCrs} disabled={gpkgExporting}>
        <option value="EPSG:3005">EPSG:3005 (BC Albers)</option>
        <option value="EPSG:4326">EPSG:4326 (NAD83 Lon/Lat)</option>
      </select>
    </label>
    <label class="wb-check-row">
      <input type="checkbox" bind:checked={gpkgIncludeAttributes} disabled={gpkgExporting} />
      <span>Include vegetation &amp; soil attribute tables</span>
    </label>
    <label class="wb-check-row">
      <input type="checkbox" bind:checked={gpkgIncludeUnlocated} disabled={gpkgExporting} />
      <span>Include plots without coordinates</span>
    </label>
  </div>
  <div class="wb-btn-row">
    <button
      type="button"
      class="wb-btn wb-btn-primary"
      data-gpkg-export-run
      disabled={gpkgExporting || pickingPath || loading || mutating}
      onclick={() => void runExport()}
    >
      {#if gpkgExporting}
        {IS_WEB_READONLY ? 'Preparing download...' : 'Exporting .gpkg...'}
      {:else}
        {IS_WEB_READONLY ? 'Download GeoPackage (.gpkg)' : 'Export GeoPackage (.gpkg)'}
      {/if}
    </button>
    <button type="button" class="wb-btn" onclick={onClose}>Close</button>
  </div>
  {#if gpkgOutcome}
    <div class="wb-alert wb-alert-ok" role="status">
      {IS_WEB_READONLY ? 'Downloaded' : 'Exported'}
      {gpkgOutcome.featureCount} features ({gpkgOutcome.crs}) | Flipped West Lons: {gpkgOutcome.normalizedWestLongitudes}{#if !IS_WEB_READONLY}
        | {gpkgOutcome.path}{/if}
    </div>
  {/if}
</div>

<style>
  .wb-path-picker-row {
    display: flex;
    align-items: center;
    gap: 0.35rem;
    min-width: 0;
  }
  .wb-path-input {
    flex: 1 1 0%;
    min-width: 0;
  }
</style>
