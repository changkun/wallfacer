// How an account is, where a person wants to know it at a glance, and with what its agents get in.
import type { AccountModels, AccountSignIn } from '../api/types.gen';
import { t } from '../i18n';
import { PLAN } from '../lib/labels';
import type { AccountSettings } from './accountFields';

export type AccountState = 'connected' | 'testing' | 'not_working' | 'signing_in' | 'checking' | 'not_saved';

export const ACCOUNT_STATE: Record<AccountState, { label: string; look?: string }> = {
  connected: { label: t('Connected'), look: 'state-ok' },
  testing: { label: t('Testing…'), look: 'state-run pulse' },
  not_working: { label: t('Not working'), look: 'state-err' },
  signing_in: { label: t('Signing in…'), look: 'state-run pulse' },
  checking: { label: t('Checking…'), look: 'pulse is-soon' },
  not_saved: { label: t('Not saved'), look: 'state-warn' },
};

/** What the agents of an account get in with. "program" is a sign-in that only its program knows of. */
export type Access = NonNullable<AccountSignIn['by']> | 'program';

export interface AccountFacts {
  account?: AccountModels;
  /** Absent while it is asked for, and when that has failed. */
  access?: Access;
  /** Another address than that of the provider is used, which knows no sign-in. */
  elsewhere: boolean;
  /** What goes on now. */
  signingIn: boolean;
  testing: boolean;
  asking: boolean;
}

/** Undefined for one that is not used, or not tested yet: most are like that, and what to do about it is behind the row. */
export function stateOf({ account, access, elsewhere, signingIn, testing, asking }: AccountFacts): AccountState | undefined {
  const checked = account?.checked;
  if (account?.install) return undefined;
  if (signingIn) return 'signing_in';
  if (testing) return 'testing';
  // A server at another address can do without a key, which only a test finds out.
  if (access === 'none' && !(elsewhere && checked)) return undefined;
  if (checked) return checked.works ? 'connected' : 'not_working';
  if (access === 'sign_in') return 'connected';
  return asking ? 'checking' : undefined;
}

/** What is used, and what to do about it. A program that works needs no word about how to sign in to it. */
export function usedBy({ of, access, elsewhere, is, works }: {
  of: AccountSettings; access?: Access; elsewhere: boolean; is?: AccountSignIn; works: boolean;
}): { title: string; help?: string } {
  switch (access) {
    case 'sign_in': return { title: [is?.email || t('Signed in'), PLAN[is?.plan ?? '']].filter(Boolean).join(' · ') };
    case 'token': return { title: t('Saved token'), help: t('Signing in replaces it') };
    case 'key': return { title: t('Saved key'), help: is?.signed_in ? t('Remove it to use your sign-in') : '' };
    case 'shell': return { title: t('Environment key') };
    case 'command': return { title: t('{0} key', of.signIn?.program), help: t('Takes precedence over a sign-in') };
    case 'none': return { title: elsewhere ? t('No key') : '' };
    case 'program': return { title: of.program!.title, help: works ? '' : of.program!.begin };
    default: return { title: '' };
  }
}
