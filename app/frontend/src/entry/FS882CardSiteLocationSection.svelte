<script lang="ts">
  import type { FS882Header } from '../../bindings/github.com/boostao/vpro/app';
  import type { FS882Controller } from './fs882FormController.svelte';

  type NullableTextKey = {
    [K in keyof FS882Header]: FS882Header[K] extends string | null ? K : never;
  }[keyof FS882Header];
  type NumberKey = {
    [K in keyof FS882Header]: FS882Header[K] extends number | null ? K : never;
  }[keyof FS882Header];

  let {
    ctrl,
    fieldDisabled,
    isFieldDraft,
    setText,
    numDisplay,
    setNumber,
  }: {
    ctrl: FS882Controller;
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

<!-- Section 2: Location & Coordinates -->
<section class="classic-block">
  <div class="classic-block-header">
    <span>2. Location &amp; Coordinates (WGS84 / NAD83 UTM)</span>
  </div>
  <div class="classic-grid">
    <div
      class="classic-cell"
      class:is-draft={isFieldDraft('generalLocation')}
      style="grid-column: span 6;"
      data-full-row
    >
      <label class="classic-label" for="classic-generalLocation">Location Description</label>
      <input
        id="classic-generalLocation"
        data-column="Location"
        type="text"
        class="classic-input"
        value={ctrl.draft.generalLocation ?? ''}
        disabled={fieldDisabled('generalLocation')}
        oninput={(e) => setText('generalLocation', e.currentTarget.value, 255, 'Location')}
      />
    </div>
    <div class="classic-cell" class:is-draft={isFieldDraft('fsRegionDistrict')} style="grid-column: span 2;">
      <label class="classic-label" for="classic-fsRegionDistrict">Region / Dist.</label>
      <input
        id="classic-fsRegionDistrict"
        data-column="FSRegionDistrict"
        type="text"
        class="classic-input classic-mono"
        value={ctrl.draft.fsRegionDistrict ?? ''}
        disabled={fieldDisabled('fsRegionDistrict')}
        oninput={(e) => setText('fsRegionDistrict', e.currentTarget.value, 7, 'FSRegionDistrict')}
      />
    </div>
    <div class="classic-cell" class:is-draft={isFieldDraft('ecosection')} style="grid-column: span 2;">
      <label class="classic-label" for="classic-ecosection">Ecosection</label>
      <input
        id="classic-ecosection"
        data-column="Ecosection"
        type="text"
        class="classic-input classic-mono"
        value={ctrl.draft.ecosection ?? ''}
        disabled={fieldDisabled('ecosection')}
        oninput={(e) => setText('ecosection', e.currentTarget.value, 10, 'Ecosection')}
      />
    </div>
    <div class="classic-cell" class:is-draft={isFieldDraft('mapSheet')} style="grid-column: span 2;">
      <label class="classic-label" for="classic-mapSheet">NTS Map Sheet</label>
      <input
        id="classic-mapSheet"
        data-column="NtsMapSheet"
        type="text"
        class="classic-input classic-mono"
        value={ctrl.draft.mapSheet ?? ''}
        disabled={fieldDisabled('mapSheet')}
        oninput={(e) => setText('mapSheet', e.currentTarget.value, 15, 'NTS Map Sheet')}
      />
    </div>
    <div
      class="classic-cell"
      class:is-draft={isFieldDraft('latitude')}
      class:is-error={Boolean(ctrl.headerValidation.latitude)}
      style="grid-column: span 3;"
    >
      <label class="classic-label" for="classic-latitude">Latitude (DD)</label>
      <input
        id="classic-latitude"
        data-column="Latitude"
        type="text"
        inputmode="decimal"
        class="classic-input classic-mono classic-num"
        value={numDisplay('latitude')}
        disabled={fieldDisabled('latitude')}
        aria-invalid={ctrl.headerValidation.latitude ? 'true' : undefined}
        oninput={(e) => setNumber('latitude', e.currentTarget.value, 'Latitude', { min: -90, max: 90 })}
      />
      {#if ctrl.headerValidation.latitude}<p class="classic-field-error" role="alert">
          {ctrl.headerValidation.latitude}
        </p>{/if}
    </div>
    <div
      class="classic-cell"
      class:is-draft={isFieldDraft('longitude')}
      class:is-error={Boolean(ctrl.headerValidation.longitude)}
      style="grid-column: span 3;"
    >
      <label class="classic-label" for="classic-longitude">Longitude (DD)</label>
      <input
        id="classic-longitude"
        data-column="Longitude"
        type="text"
        inputmode="decimal"
        class="classic-input classic-mono classic-num"
        value={numDisplay('longitude')}
        disabled={fieldDisabled('longitude')}
        aria-invalid={ctrl.headerValidation.longitude ? 'true' : undefined}
        oninput={(e) => setNumber('longitude', e.currentTarget.value, 'Longitude', { min: -180, max: 180 })}
      />
      {#if ctrl.headerValidation.longitude}<p class="classic-field-error" role="alert">
          {ctrl.headerValidation.longitude}
        </p>{/if}
    </div>
    <div class="classic-cell" class:is-draft={isFieldDraft('utmZone')} style="grid-column: span 2;">
      <label class="classic-label" for="classic-utmZone">UTM Zone</label>
      <input
        id="classic-utmZone"
        data-column="UTMZone"
        type="text"
        class="classic-input classic-mono"
        value={ctrl.draft.utmZone ?? ''}
        disabled={fieldDisabled('utmZone')}
        oninput={(e) => setText('utmZone', e.currentTarget.value, 4, 'UTM Zone')}
      />
    </div>
    <div
      class="classic-cell"
      class:is-draft={isFieldDraft('easting')}
      class:is-error={Boolean(ctrl.headerValidation.easting)}
      style="grid-column: span 2;"
    >
      <label class="classic-label" for="classic-easting">UTM Easting</label>
      <input
        id="classic-easting"
        data-column="UTMEasting"
        type="text"
        inputmode="decimal"
        class="classic-input classic-mono classic-num"
        value={numDisplay('easting')}
        disabled={fieldDisabled('easting')}
        oninput={(e) => setNumber('easting', e.currentTarget.value, 'UTM Easting')}
      />
    </div>
    <div
      class="classic-cell"
      class:is-draft={isFieldDraft('northing')}
      class:is-error={Boolean(ctrl.headerValidation.northing)}
      style="grid-column: span 2;"
    >
      <label class="classic-label" for="classic-northing">UTM Northing</label>
      <input
        id="classic-northing"
        data-column="UTMNorthing"
        type="text"
        inputmode="decimal"
        class="classic-input classic-mono classic-num"
        value={numDisplay('northing')}
        disabled={fieldDisabled('northing')}
        oninput={(e) => setNumber('northing', e.currentTarget.value, 'UTM Northing')}
      />
    </div>
    <div class="classic-cell" class:is-draft={isFieldDraft('accuracy')} style="grid-column: span 3;">
      <label class="classic-label" for="classic-accuracy">Location Accuracy (m)</label>
      <input
        id="classic-accuracy"
        data-column="LocationAccuracy"
        type="text"
        inputmode="decimal"
        class="classic-input classic-mono classic-num"
        value={numDisplay('accuracy')}
        disabled={fieldDisabled('accuracy')}
        oninput={(e) => setNumber('accuracy', e.currentTarget.value, 'Location Accuracy', { min: 0 })}
      />
    </div>
    <div class="classic-cell" class:is-draft={isFieldDraft('airPhotoNum')} style="grid-column: span 3;">
      <label class="classic-label" for="classic-airPhotoNum">Air Photo No.</label>
      <input
        id="classic-airPhotoNum"
        data-column="AirPhotoNum"
        type="text"
        class="classic-input classic-mono"
        value={ctrl.draft.airPhotoNum ?? ''}
        disabled={fieldDisabled('airPhotoNum')}
        oninput={(e) => setText('airPhotoNum', e.currentTarget.value, 25, 'Air Photo No.')}
      />
    </div>
    <div class="classic-cell" class:is-draft={isFieldDraft('xCoord')} style="grid-column: span 3;">
      <label class="classic-label" for="classic-xCoord">X Coord</label>
      <input
        id="classic-xCoord"
        data-column="XCoord"
        type="text"
        inputmode="decimal"
        class="classic-input classic-mono classic-num"
        value={numDisplay('xCoord')}
        disabled={fieldDisabled('xCoord')}
        oninput={(e) => setNumber('xCoord', e.currentTarget.value, 'X Coord')}
      />
    </div>
    <div class="classic-cell" class:is-draft={isFieldDraft('yCoord')} style="grid-column: span 3;">
      <label class="classic-label" for="classic-yCoord">Y Coord</label>
      <input
        id="classic-yCoord"
        data-column="YCoord"
        type="text"
        inputmode="decimal"
        class="classic-input classic-mono classic-num"
        value={numDisplay('yCoord')}
        disabled={fieldDisabled('yCoord')}
        oninput={(e) => setNumber('yCoord', e.currentTarget.value, 'Y Coord')}
      />
    </div>
  </div>
</section>
