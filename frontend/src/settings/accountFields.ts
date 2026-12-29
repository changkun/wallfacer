// What can be set for each account.
import type { EnvConfig } from '../api/types';
import type { ModelAccount } from '../api/types.gen';

export type FieldId = 'oauth_token' | 'api_key' | 'base_url' | 'openai_api_key' | 'openai_base_url' | 'cursor_api_key';
/** What is typed and not saved yet. A field that was not touched is absent. */
export type Drafts = Partial<Record<FieldId, string>>;

export interface AccountField {
  id: FieldId;
  label: string;
  /** What it is called in a sentence about it. */
  name: string;
  help: string;
  /** A secret is only ever shown masked, and an empty field leaves it as it is. */
  kind: 'secret' | 'address';
  placeholder?: string;
}
export interface AccountSettings {
  id: ModelAccount;
  /** What is used without the fields, for one that cannot be signed in to from here, and how to begin with it. */
  program?: { title: string; help?: string; begin: string };
  fields: AccountField[];
  signIn?: { label: string; program: string; address: 'base_url' | 'openai_base_url' };
}

export const ACCOUNTS: AccountSettings[] = [
  {
    id: 'claude',
    signIn: { label: 'Sign in with Claude', program: 'Claude Code', address: 'base_url' },
    fields: [
      { id: 'api_key', label: 'API key', name: 'API key', help: 'From the Claude Console', kind: 'secret' },
      { id: 'oauth_token', label: 'Token from claude setup-token', name: 'token', help: 'Used before the API key', kind: 'secret' },
      { id: 'base_url', label: 'API base URL', name: 'base URL', help: 'Only for a proxy or a gateway', kind: 'address', placeholder: 'https://api.anthropic.com' },
    ],
  },
  {
    id: 'openai',
    signIn: { label: 'Sign in with OpenAI', program: 'Codex', address: 'openai_base_url' },
    fields: [
      { id: 'openai_api_key', label: 'API key', name: 'API key', help: 'From the OpenAI platform', kind: 'secret' },
      { id: 'openai_base_url', label: 'API base URL', name: 'base URL', help: 'Only for a compatible server', kind: 'address', placeholder: 'https://api.openai.com/v1' },
    ],
  },
  {
    id: 'cursor',
    program: { title: 'Uses the sign-in of Cursor CLI', begin: 'To sign in, run cursor-agent login in a terminal' },
    fields: [{ id: 'cursor_api_key', label: 'API key', name: 'API key', help: 'From Cursor, under Settings, API Keys', kind: 'secret' }],
  },
  {
    id: 'others',
    program: {
      title: 'Uses the providers of OpenCode or Pi',
      help: 'Google, xAI, models on this computer and many more. Choose a model as provider/model.',
      begin: 'Sign in once in a terminal: opencode auth login, or /login in pi.',
    },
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
  if (/\s/.test(typed)) return { secret: 'A key has no spaces.', address: 'A URL has no spaces.' }[field.kind];
  if (field.kind === 'address' && !/^https:\/\/[^/]/i.test(typed)) return 'Enter a URL that starts with https://.';
  return '';
}
