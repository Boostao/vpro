import type { LongVegetationPreferencesReview } from '../../bindings/github.com/boostao/vpro/app';
import type { ProjectSUScope as GoogleEarthScope } from '../shared/scope';
import {
  ReportTitlePreferencesSession,
  reportTitlePreferencesRegistry,
  validateReportTitlePreferences,
} from './reportTitlePreferences';

export function validateLongVegetationPreferences(
  value: LongVegetationPreferencesReview | null,
  scope: GoogleEarthScope
): LongVegetationPreferencesReview {
  return validateReportTitlePreferences(value, scope, 'Long Vegetation');
}
export class LongVegetationPreferencesSession extends ReportTitlePreferencesSession {
  constructor(scope: GoogleEarthScope) {
    super(scope, 'Long Vegetation');
  }
}
export const longVegetationPreferencesSession = reportTitlePreferencesRegistry(
  (scope) => new LongVegetationPreferencesSession(scope)
);
