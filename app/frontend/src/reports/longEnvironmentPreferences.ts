import type { LongEnvironmentPreferencesReview } from '../../bindings/github.com/boostao/vpro/app';
import type { ProjectSUScope as GoogleEarthScope } from '../shared/scope';
import {
  ReportTitlePreferencesSession,
  reportTitlePreferencesRegistry,
  validateReportTitlePreferences,
} from './reportTitlePreferences';

export function validateLongEnvironmentPreferences(
  value: LongEnvironmentPreferencesReview | null,
  scope: GoogleEarthScope
): LongEnvironmentPreferencesReview {
  return validateReportTitlePreferences(value, scope, 'Long Environment');
}
export class LongEnvironmentPreferencesSession extends ReportTitlePreferencesSession {
  constructor(scope: GoogleEarthScope) {
    super(scope, 'Long Environment');
  }
}
export const longEnvironmentPreferencesSession = reportTitlePreferencesRegistry(
  (scope) => new LongEnvironmentPreferencesSession(scope)
);
