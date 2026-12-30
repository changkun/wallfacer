// What can be set for each account.
import type { EnvConfig } from '../api/types';
import type { ModelAccount } from '../api/types.gen';
import { t } from '../i18n';

export type FieldId = 'oauth_token' | 'api_key' | 'base_url' | 'openai_api_key' | 'openai_base_url' | 'xai_api_key' | 'latere_api_key' | 'latere_base_url';
/** What is typed and not saved yet. A field that was not touched is absent. */
export type Drafts = Partial<Record<FieldId, string>>;

export interface AccountField {
  id: FieldId;
  label: string;
  /** What it is called in a sentence about it. */
  name: string;
  /** A secret is only ever shown masked, and an empty field leaves it as it is. */
  kind: 'secret' | 'address';
  placeholder?: string;
  /** Where a key is made, for an account that has no other way in. */
  page?: string;
}
export interface AccountSettings {
  id: ModelAccount;
  /** What is used without the fields, for one that its program signs in to in a terminal, and how to begin with it. */
  program?: { title: string; begin: string };
  fields: AccountField[];
  signIn?: { program: string; address: 'base_url' | 'openai_base_url' };
}

export const ACCOUNTS: AccountSettings[] = [
  {
    id: 'latere',
    fields: [
      { id: 'latere_api_key', label: t('Key'), name: t('API key'), kind: 'secret', page: 'https://platform.latere.ai/console/keys' },
      { id: 'latere_base_url', label: t('URL'), name: t('base URL'), kind: 'address', placeholder: 'https://api.latere.ai/v1/models' },
    ],
  },
  {
    id: 'claude',
    signIn: { program: 'Claude Code', address: 'base_url' },
    fields: [
      { id: 'api_key', label: t('Key'), name: t('API key'), kind: 'secret' },
      { id: 'oauth_token', label: t('Token'), name: t('token'), kind: 'secret', placeholder: t('From claude setup-token') },
      { id: 'base_url', label: t('URL'), name: t('base URL'), kind: 'address', placeholder: 'https://api.anthropic.com' },
    ],
  },
  {
    id: 'openai',
    signIn: { program: 'Codex', address: 'openai_base_url' },
    fields: [
      { id: 'openai_api_key', label: t('Key'), name: t('API key'), kind: 'secret' },
      { id: 'openai_base_url', label: t('URL'), name: t('base URL'), kind: 'address', placeholder: 'https://api.openai.com/v1' },
    ],
  },
  {
    id: 'grok',
    program: { title: 'Grok Build', begin: t('To sign in, run grok login in a terminal') },
    fields: [{ id: 'xai_api_key', label: t('Key'), name: t('API key'), kind: 'secret' }],
  },
  {
    id: 'others',
    program: {
      title: 'OpenCode, Pi',
      begin: t('Sign in once in a terminal: opencode auth login, or /login in pi.'),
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
  if (/\s/.test(typed)) return { secret: t('The key cannot contain spaces.'), address: t('The URL cannot contain spaces.') }[field.kind];
  if (field.kind === 'address' && !/^https:\/\/[^/]/i.test(typed)) return t('Enter a URL that starts with https://.');
  return '';
}
