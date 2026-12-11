<script lang="ts">
  import type { FS882Header } from '../../bindings/github.com/boostao/vpro/app';
  import LibraryCombobox from './LibraryCombobox.svelte';
  import { FS882_ACCESS_TEXT_LIMITS } from './fs882FieldConstraints';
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
      opts?: { integer?: boolean; min?: number; max?: number; utmKind?: 'easting' | 'northing' }
    ) => void;
  } = $props();

  const regionOptions = $derived(ctrl.children.getListOptions('Region'));
  const ecosectionOptions = $derived(ctrl.children.getListOptions('Ecosection'));
</script>

<!-- Sub-band: Location & Coordinates -->
<div class="classic-subband">
  <span>Location &amp; Coordinates (WGS84 / NAD83 UTM)</span>
</div>
<div class="classic-grid">
  <div
    class="classic-cell"
    class:is-draft={isFieldDraft('generalLocation')}
    class:is-error={Boolean(ctrl.headerValidation.generalLocation)}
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
      aria-invalid={ctrl.headerValidation.generalLocation ? 'true' : undefined}
      oninput={(e) =>
        setText('generalLocation', e.currentTarget.value, FS882_ACCESS_TEXT_LIMITS.generalLocation, 'Location')}
    />
    {#if ctrl.headerValidation.generalLocation}<p class="classic-field-error" role="alert">
        {ctrl.headerValidation.generalLocation}
      </p>{/if}
  </div>
  <div
    class="classic-cell"
    class:is-draft={isFieldDraft('fsRegionDistrict')}
    class:is-error={Boolean(ctrl.headerValidation.fsRegionDistrict)}
    style="grid-column: span 2;"
  >
    <label class="classic-label" for="classic-fsRegionDistrict">Region / Dist.</label>
    <LibraryCombobox
      id="classic-fsRegionDistrict"
      dataColumn="FSRegionDistrict"
      value={ctrl.draft.fsRegionDistrict ?? ''}
      options={regionOptions}
      disabled={fieldDisabled('fsRegionDistrict')}
      ariaInvalid={Boolean(ctrl.headerValidation.fsRegionDistrict)}
      showUnmatchedHint={true}
      onValueChange={(next) =>
        setText('fsRegionDistrict', next, FS882_ACCESS_TEXT_LIMITS.fsRegionDistrict, 'Region / District')}
    />
    {#if ctrl.headerValidation.fsRegionDistrict}<p class="classic-field-error" role="alert">
        {ctrl.headerValidation.fsRegionDistrict}
      </p>{/if}
  </div>
  <div
    class="classic-cell"
    class:is-draft={isFieldDraft('ecosection')}
    class:is-error={Boolean(ctrl.headerValidation.ecosection)}
    style="grid-column: span 2;"
  >
    <label class="classic-label" for="classic-ecosection">Ecosection</label>
    <LibraryCombobox
      id="classic-ecosection"
      dataColumn="Ecosection"
      value={ctrl.draft.ecosection ?? ''}
      options={ecosectionOptions}
      disabled={fieldDisabled('ecosection')}
      ariaInvalid={Boolean(ctrl.headerValidation.ecosection)}
      showUnmatchedHint={true}
      onValueChange={(next) => setText('ecosection', next, FS882_ACCESS_TEXT_LIMITS.ecosection, 'Ecosection')}
    />
    {#if ctrl.headerValidation.ecosection}<p class="classic-field-error" role="alert">
        {ctrl.headerValidation.ecosection}
      </p>{/if}
  </div>
  <div
    class="classic-cell"
    class:is-draft={isFieldDraft('mapSheet')}
    class:is-error={Boolean(ctrl.headerValidation.mapSheet)}
    style="grid-column: span 2;"
  >
    <label class="classic-label" for="classic-mapSheet">NTS Map Sheet</label>
    <input
      id="classic-mapSheet"
      data-column="NtsMapSheet"
      type="text"
      class="classic-input classic-mono"
      value={ctrl.draft.mapSheet ?? ''}
      disabled={fieldDisabled('mapSheet')}
      aria-invalid={ctrl.headerValidation.mapSheet ? 'true' : undefined}
      oninput={(e) => setText('mapSheet', e.currentTarget.value, FS882_ACCESS_TEXT_LIMITS.mapSheet, 'NTS Map Sheet')}
    />
    {#if ctrl.headerValidation.mapSheet}<p class="classic-field-error" role="alert">
        {ctrl.headerValidation.mapSheet}
      </p>{/if}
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
  <div
    class="classic-cell"
    class:is-draft={isFieldDraft('utmZone')}
    class:is-error={Boolean(ctrl.headerValidation.utmZone)}
    style="grid-column: span 2;"
  >
    <label class="classic-label" for="classic-utmZone">
      <span>UTM Zone</span><span class="classic-hint">1–60</span>
    </label>
    <input
      id="classic-utmZone"
      data-column="UTMZone"
      type="text"
      class="classic-input classic-mono"
      value={ctrl.draft.utmZone ?? ''}
      disabled={fieldDisabled('utmZone')}
      aria-invalid={ctrl.headerValidation.utmZone ? 'true' : undefined}
      oninput={(e) => setText('utmZone', e.currentTarget.value, FS882_ACCESS_TEXT_LIMITS.utmZone, 'UTM Zone')}
    />
    {#if ctrl.headerValidation.utmZone}<p class="classic-field-error" role="alert">
        {ctrl.headerValidation.utmZone}
      </p>{/if}
  </div>
  <div
    class="classic-cell"
    class:is-draft={isFieldDraft('easting')}
    class:is-error={Boolean(ctrl.headerValidation.easting)}
    style="grid-column: span 2;"
  >
    <label class="classic-label" for="classic-easting">
      <span>UTM Easting</span><span class="classic-hint">6 digits</span>
    </label>
    <input
      id="classic-easting"
      data-column="UTMEasting"
      type="text"
      inputmode="decimal"
      placeholder="6 digits"
      class="classic-input classic-mono classic-num"
      value={numDisplay('easting')}
      disabled={fieldDisabled('easting')}
      aria-invalid={ctrl.headerValidation.easting ? 'true' : undefined}
      oninput={(e) => setNumber('easting', e.currentTarget.value, 'UTM Easting', { utmKind: 'easting' })}
    />
    {#if ctrl.headerValidation.easting}<p class="classic-field-error" role="alert">
        {ctrl.headerValidation.easting}
      </p>{/if}
  </div>
  <div
    class="classic-cell"
    class:is-draft={isFieldDraft('northing')}
    class:is-error={Boolean(ctrl.headerValidation.northing)}
    style="grid-column: span 2;"
  >
    <label class="classic-label" for="classic-northing">
      <span>UTM Northing</span><span class="classic-hint">7 digits</span>
    </label>
    <input
      id="classic-northing"
      data-column="UTMNorthing"
      type="text"
      inputmode="decimal"
      placeholder="7 digits"
      class="classic-input classic-mono classic-num"
      value={numDisplay('northing')}
      disabled={fieldDisabled('northing')}
      aria-invalid={ctrl.headerValidation.northing ? 'true' : undefined}
      oninput={(e) => setNumber('northing', e.currentTarget.value, 'UTM Northing', { utmKind: 'northing' })}
    />
    {#if ctrl.headerValidation.northing}<p class="classic-field-error" role="alert">
        {ctrl.headerValidation.northing}
      </p>{/if}
  </div>
  <div
    class="classic-cell"
    class:is-draft={isFieldDraft('accuracy')}
    class:is-error={Boolean(ctrl.headerValidation.accuracy)}
    style="grid-column: span 3;"
  >
    <label class="classic-label" for="classic-accuracy">Location Accuracy (m)</label>
    <input
      id="classic-accuracy"
      data-column="LocationAccuracy"
      type="text"
      inputmode="numeric"
      class="classic-input classic-mono classic-num"
      value={numDisplay('accuracy')}
      disabled={fieldDisabled('accuracy')}
      aria-invalid={ctrl.headerValidation.accuracy ? 'true' : undefined}
      oninput={(e) =>
        setNumber('accuracy', e.currentTarget.value, 'Location Accuracy', { integer: true, min: 0, max: 32767 })}
    />
    {#if ctrl.headerValidation.accuracy}<p class="classic-field-error" role="alert">
        {ctrl.headerValidation.accuracy}
      </p>{/if}
  </div>
  <div
    class="classic-cell"
    class:is-draft={isFieldDraft('airPhotoNum')}
    class:is-error={Boolean(ctrl.headerValidation.airPhotoNum)}
    style="grid-column: span 3;"
  >
    <label class="classic-label" for="classic-airPhotoNum">Air Photo No.</label>
    <input
      id="classic-airPhotoNum"
      data-column="AirPhotoNum"
      type="text"
      class="classic-input classic-mono"
      value={ctrl.draft.airPhotoNum ?? ''}
      disabled={fieldDisabled('airPhotoNum')}
      aria-invalid={ctrl.headerValidation.airPhotoNum ? 'true' : undefined}
      oninput={(e) =>
        setText('airPhotoNum', e.currentTarget.value, FS882_ACCESS_TEXT_LIMITS.airPhotoNum, 'Air Photo No.')}
    />
    {#if ctrl.headerValidation.airPhotoNum}<p class="classic-field-error" role="alert">
        {ctrl.headerValidation.airPhotoNum}
      </p>{/if}
  </div>
  <div
    class="classic-cell"
    class:is-draft={isFieldDraft('xCoord')}
    class:is-error={Boolean(ctrl.headerValidation.xCoord)}
    style="grid-column: span 3;"
  >
    <label class="classic-label" for="classic-xCoord">X Coord</label>
    <input
      id="classic-xCoord"
      data-column="XCoord"
      type="text"
      inputmode="decimal"
      class="classic-input classic-mono classic-num"
      value={numDisplay('xCoord')}
      disabled={fieldDisabled('xCoord')}
      aria-invalid={ctrl.headerValidation.xCoord ? 'true' : undefined}
      oninput={(e) => setNumber('xCoord', e.currentTarget.value, 'X Coord')}
    />
    {#if ctrl.headerValidation.xCoord}<p class="classic-field-error" role="alert">
        {ctrl.headerValidation.xCoord}
      </p>{/if}
  </div>
  <div
    class="classic-cell"
    class:is-draft={isFieldDraft('yCoord')}
    class:is-error={Boolean(ctrl.headerValidation.yCoord)}
    style="grid-column: span 3;"
  >
    <label class="classic-label" for="classic-yCoord">Y Coord</label>
    <input
      id="classic-yCoord"
      data-column="YCoord"
      type="text"
      inputmode="decimal"
      class="classic-input classic-mono classic-num"
      value={numDisplay('yCoord')}
      disabled={fieldDisabled('yCoord')}
      aria-invalid={ctrl.headerValidation.yCoord ? 'true' : undefined}
      oninput={(e) => setNumber('yCoord', e.currentTarget.value, 'Y Coord')}
    />
    {#if ctrl.headerValidation.yCoord}<p class="classic-field-error" role="alert">
        {ctrl.headerValidation.yCoord}
      </p>{/if}
  </div>
</div>
