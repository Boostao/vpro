import { ContextService } from '../../bindings/github.com/boostao/vpro/app';
import type {
  ActivityRecordResult,
  AuthUserRecord,
  PasswordResetRequestResult,
  SessionSummary,
  SignInResult,
} from '../../bindings/github.com/boostao/vpro/app/internal/auth/models';
import type { EditLockState } from '../../bindings/github.com/boostao/vpro/app/internal/vprocore/models';

export type { AuthUserRecord, PasswordResetRequestResult };
export type AuthSessionSummary = SessionSummary;

export type SignedOutTab = 'signin' | 'register' | 'reset';
export type SignedInTab = 'account' | 'users';
export type ResetStep = 'request' | 'confirm';

export interface AuthSignInPort {
  GetAuthSession: () => Promise<AuthSessionSummary>;
  GetEditLockStatus?: (contextID: string) => Promise<EditLockState | null>;
  RegisterAccount: (email: string, displayName: string, password: string) => Promise<AuthSessionSummary>;
  SignInWithPassword: (email: string, password: string) => Promise<AuthSessionSummary>;
  RequestPasswordReset: (email: string) => Promise<PasswordResetRequestResult>;
  ConfirmPasswordReset: (email: string, code: string, newPassword: string) => Promise<AuthSessionSummary>;
  SignOut: () => Promise<AuthSessionSummary>;
  ListAuthUsers?: (query: string) => Promise<AuthUserRecord[]>;
  UpdateAuthUserRole?: (userID: string, role: string) => Promise<AuthUserRecord>;
  SetAuthUserDisabled?: (userID: string, disabled: boolean) => Promise<AuthUserRecord>;
  BeginOIDCSignIn?: (providerHint: string) => Promise<SignInResult>;
  CompleteDevEvaluationSignIn?: (userID: string, displayName: string, role: string) => Promise<AuthSessionSummary>;
  RecordAppActivity?: (eventKind: string, datasetName: string, plotCount: number) => Promise<ActivityRecordResult>;
}

export function missingAuthRpc(label: string): Promise<never> {
  return Promise.reject(new Error(`${label} is not available in this build.`));
}

export const defaultAuthPort: AuthSignInPort = {
  GetAuthSession: () => ContextService.GetAuthSession(),
  GetEditLockStatus: (contextID: string) => ContextService.GetEditLockStatus(contextID),
  RegisterAccount: (email: string, displayName: string, password: string) =>
    typeof ContextService.RegisterAccount === 'function'
      ? ContextService.RegisterAccount(email, displayName, password)
      : missingAuthRpc('Account creation'),
  SignInWithPassword: (email: string, password: string) =>
    typeof ContextService.SignInWithPassword === 'function'
      ? ContextService.SignInWithPassword(email, password)
      : missingAuthRpc('Password sign-in'),
  RequestPasswordReset: (email: string) =>
    typeof ContextService.RequestPasswordReset === 'function'
      ? ContextService.RequestPasswordReset(email)
      : missingAuthRpc('Password reset'),
  ConfirmPasswordReset: (email: string, code: string, newPassword: string) =>
    typeof ContextService.ConfirmPasswordReset === 'function'
      ? ContextService.ConfirmPasswordReset(email, code, newPassword)
      : missingAuthRpc('Password reset confirmation'),
  SignOut: () => ContextService.SignOut(),
  ListAuthUsers: async (query: string) => {
    if (typeof ContextService.ListAuthUsers !== 'function') {
      return missingAuthRpc('User directory');
    }
    return (await ContextService.ListAuthUsers(query)) ?? [];
  },
  UpdateAuthUserRole: (userID: string, role: string) =>
    typeof ContextService.UpdateAuthUserRole === 'function'
      ? ContextService.UpdateAuthUserRole(userID, role)
      : missingAuthRpc('Role updates'),
  SetAuthUserDisabled: (userID: string, disabled: boolean) =>
    typeof ContextService.SetAuthUserDisabled === 'function'
      ? ContextService.SetAuthUserDisabled(userID, disabled)
      : missingAuthRpc('Account status updates'),
  BeginOIDCSignIn: (providerHint: string) => ContextService.BeginOIDCSignIn(providerHint),
  CompleteDevEvaluationSignIn: (userID: string, displayName: string, role: string) =>
    ContextService.CompleteDevEvaluationSignIn(userID, displayName, role),
  RecordAppActivity: (eventKind: string, datasetName: string, plotCount: number) =>
    ContextService.RecordAppActivity(eventKind, datasetName, plotCount),
};

export const ROLE_CATALOG: ReadonlyArray<{ value: string; label: string; description: string }> = [
  {
    value: 'viewer',
    label: 'Read-only',
    description: 'Edit your own local projects; read-only access to BECMaster.',
  },
  {
    value: 'contributor',
    label: 'Staging (3-way merge)',
    description: 'Edit local projects and submit updates to staging for review.',
  },
  {
    value: 'custodian',
    label: 'Direct Edit & Admin',
    description: 'Edit BECMaster directly, approve staged merges, and manage users.',
  },
];
