// Whether agents can use an account, as its card says it in one word, and with what they get in.
import type { AccountModels, AccountSignIn } from '../api/types.gen';
import { PLAN } from '../lib/labels';
import type { AccountSettings } from './accountFields';

export type AccountState =
  'connected' | 'testing' | 'not_working' | 'signing_in' | 'not_connected' | 'not_installed' | 'not_tested' | 'checking';

export const ACCOUNT_STATE: Record<AccountState, { label: string; look?: string }> = {
  connected: { label: 'Connected', look: 'state-ok' },
  testing: { label: 'Testing…', look: 'state-run pulse' },
  not_working: { label: 'Not working', look: 'state-err' },
  signing_in: { label: 'Signing in…', look: 'state-run pulse' },
  not_connected: { label: 'Not connected' },
  not_installed: { label: 'Not installed' },
  not_tested: { label: 'Not tested' },
  checking: { label: 'Checking…', look: 'pulse is-soon' },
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

export function stateOf({ account, access, elsewhere, signingIn, testing, asking }: AccountFacts): AccountState {
  const checked = account?.checked;
  if (account?.install) return 'not_installed';
  if (signingIn) return 'signing_in';
  if (testing) return 'testing';
  // A server at another address can do without a key, which only a test finds out.
  if (access === 'none' && !(elsewhere && checked)) return 'not_connected';
  if (checked) return checked.works ? 'connected' : 'not_working';
  if (access === 'sign_in') return 'connected';
  if (asking) return 'checking';
  return !access && account?.ready === false ? 'not_connected' : 'not_tested';
}

/** The line about what is used, and one that says what to do about it. A program that works needs no word about how to sign in to it. */
export function usedBy({ of, access, elsewhere, is, works }: {
  of: AccountSettings; access?: Access; elsewhere: boolean; is?: AccountSignIn; works: boolean;
}): { title: string; help?: string } {
  switch (access) {
    case 'sign_in': return { title: [is?.email ? `Signed in as ${is.email}` : 'Signed in', PLAN[is?.plan ?? '']].filter(Boolean).join(' · ') };
    case 'token': return { title: 'Uses the saved token', help: 'Signing in replaces it' };
    case 'key': return { title: 'Uses the saved API key', help: is?.signed_in ? 'Remove it to use your sign-in' : '' };
    case 'shell': return { title: 'Uses a key from the environment of your terminal', help: 'Signing in replaces it' };
    case 'command': return { title: `Uses the key from the settings of ${of.signIn?.program}`, help: 'Printed by the command in apiKeyHelper, and used before a sign-in' };
    case 'none': return { title: elsewhere ? 'No API key for this base URL' : 'Not signed in' };
    case 'program': return { title: of.program!.title, help: [of.program!.help, !works && of.program!.begin].filter(Boolean).join(' ') };
    default: return { title: '' };
  }
}
