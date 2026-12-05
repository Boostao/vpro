const assert = require('node:assert/strict');
const { test } = require('node:test');
const { loadTypeScript } = require('./svelteTestHelpers.cjs');

const bec = loadTypeScript('becEditor.ts');
const quality = loadTypeScript('qualityEditor.ts', { './becEditor': bec });
const siviCreate = loadTypeScript('siviParentCreate.ts', {
  '../../bindings/github.com/boostao/vpro/app': {},
  './qualityEditor': quality,
});
const coordConvMod = loadTypeScript('coordinateConversion.ts');

test('UX-ENV-005 & UX-ENV-004: validateCreateSIVIPlotDraft rejects leading/trailing spaces and impossible calendar dates', () => {
  assert.match(
    siviCreate.validateCreateSIVIPlotDraft({ plotNumber: '00888 ', plotType: 'Ground' }).plotNumber,
    /spaces/i
  );
  assert.match(
    siviCreate.validateCreateSIVIPlotDraft({ plotNumber: ' 00887', plotType: 'Visual' }).plotNumber,
    /spaces/i
  );
  assert.match(
    siviCreate.validateCreateSIVIPlotDraft({ plotNumber: 'SV01', plotType: 'Ground', date: '2026-02-30' }).date,
    /calendar date/i
  );
  assert.match(
    siviCreate.validateCreateSIVIPlotDraft({ plotNumber: 'SV01', plotType: 'Ground', date: 'not-a-date' }).date,
    /YYYY-MM-DD/
  );
  assert.equal(
    siviCreate.validateCreateSIVIPlotDraft({ plotNumber: 'SV01', plotType: 'Ground', date: '2024-02-29' }).date,
    undefined
  );
});

test('UX-ENV-004: projectNAD83UTMZoneToLatLon rejects Southern UTM zone 9S without invoking projection RPC', async () => {
  let utmCalls = 0;
  const mockSpatial = {
    async ProjectNAD83UTMToLatLon() {
      utmCalls++;
      return { latitude: 54.5, longitude: -126.5 };
    },
  };

  await assert.rejects(
    () => coordConvMod.projectNAD83UTMZoneToLatLon(mockSpatial, '9S', 500000, 6000000, true),
    /Invalid NAD83 UTM zone "9S"/
  );
  assert.equal(utmCalls, 0);

  const ok = await coordConvMod.projectNAD83UTMZoneToLatLon(mockSpatial, '10N', 500000, 6000000, true);
  assert.equal(utmCalls, 1);
  assert.equal(ok.zone, 10);
  assert.equal(ok.latitude, 54.5);
  assert.equal(ok.longitude, -126.5);
});
