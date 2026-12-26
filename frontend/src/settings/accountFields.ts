// What can be set for each account. How it is signed in to without these is said beside them,
// since an empty field does not mean that it cannot be used.
import type { EnvConfig } from '../api/types';
import type { ModelAccount } from '../api/types.gen';

export type FieldId = 'oauth_token' | 'api_key' | 'base_url' | 'openai_api_key' | 'openai_base_url' | 'cursor_api_key';
/** What is typed and not saved yet. A field that was not touched is absent. */
export type Drafts = Partial<Record<FieldId, string>>;

export interface AccountField {
  id: FieldId;
  label: string;
  help: string;
  /** A secret is only ever shown masked, and an empty field leaves it as it is. */
  kind: 'secret' | 'address';
  placeholder?: string;
}
export interface AccountSettings {
  id: ModelAccount;
  about: string;
  fields: AccountField[];
  /** Offered while the address is the provider's own. The server calls it after a program. */
  signIn?: { provider: 'claude' | 'codex'; label: string; address: FieldId };
}

export const ACCOUNTS: AccountSettings[] = [
  {
    id: 'claude',
    about: 'Without a token or a key, the sign-in of Claude Code on this computer is used.',
    signIn: { provider: 'claude', label: 'Sign in with Claude', address: 'base_url' },
    fields: [
      { id: 'oauth_token', label: 'Sign-in token', help: 'Written by the sign-in, or by the command claude setup-token. It is used before the API key.', kind: 'secret' },
      { id: 'api_key', label: 'Anthropic API key', help: 'Made in the Claude Console.', kind: 'secret' },
      { id: 'base_url', label: 'Address of the API', help: 'Empty: the one of Anthropic.', kind: 'address', placeholder: 'https://api.anthropic.com' },
    ],
  },
  {
    id: 'openai',
    about: 'Without a key, the sign-in of Codex on this computer is used.',
    signIn: { provider: 'codex', label: 'Sign in with OpenAI', address: 'openai_base_url' },
    fields: [
      { id: 'openai_api_key', label: 'OpenAI API key', help: 'Written by the sign-in, or entered here.', kind: 'secret' },
      { id: 'openai_base_url', label: 'Address of the API', help: 'Empty: the one of OpenAI. Another has to be compatible with it.', kind: 'address', placeholder: 'https://api.openai.com/v1' },
    ],
  },
  {
    id: 'cursor',
    about: 'Without a key, the sign-in of the command cursor-agent login is used.',
    fields: [{ id: 'cursor_api_key', label: 'Cursor API key', help: 'Made in Cursor, under Settings, API Keys.', kind: 'secret' }],
  },
  {
    id: 'others',
    about: 'Google, xAI, models on this computer and many more, through OpenCode or Pi. Both keep their own sign-ins: run opencode auth login, or /login in pi, once in a terminal. Then choose a model by its name, as provider/model.',
    fields: [],
  },
];

/** What the typed text of a field changes, or undefined when it changes nothing. */
export function changeOf(field: AccountField, env: EnvConfig, drafts: Drafts): string | undefined {
  const typed = drafts[field.id]?.trim();
  if (typed === undefined) return undefined;
  if (field.kind === 'secret') return typed || undefined;
  return typed === (env[field.id] ?? '') ? undefined : typed;
}

/** Why the text of a field cannot be used, or ''. */
export function problemOf(field: AccountField, typed: string): string {
  if (!typed) return '';
  if (/\s/.test(typed)) return { secret: 'A key has no spaces.', address: 'An address has no spaces.' }[field.kind];
  if (field.kind === 'address' && !/^https:\/\/[^/]/i.test(typed)) return 'Enter an address that starts with https://.';
  return '';
}
