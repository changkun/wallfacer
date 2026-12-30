// The commands of a chat: what "/" offers, and what a message that is one is called. The one
// for a new spec has a button of its own on several pages, so the field shows it as a label.
import { defineStore } from 'pinia';
import type { ChatCommand } from '../api/types';
import { fromServer, t } from '../i18n';
import { call } from '../stores/call';
import { useOpenWorkspaceStore } from '../stores/openWorkspace';
import { useResource } from '../ui/resource';

/** What begins a new spec, for the text of a message. The words after it say what is wanted. */
export const NEW_SPEC = '/create ';
export const isNewSpec = (text: string) => /^\s*\/create\s/.test(text);
/** A message without the command for a new spec. */
export const wordsOf = (text: string) => (isNewSpec(text) ? text.replace(/^\s*\/create\s/, '') : text);

export const useCommands = defineStore('chatCommands', () => {
  const workspace = useOpenWorkspaceStore();
  const list = useResource((signal) => call('GET /agent/commands', { signal }), { reloadOn: [() => workspace.id] });

  /** The commands that can do something in a chat about a spec, about a task, or about neither. */
  async function fitting({ spec, task }: { spec: string; task: boolean }): Promise<ChatCommand[]> {
    if (spec) return call('GET /agent/commands', { query: { spec } });
    if (!list.data.value) await list.reload();
    if (!list.data.value) throw new Error(list.error.value);
    return list.data.value.filter((c) => !c.on_spec && !(task && c.name === 'create'));
  }

  /** What a message says to a person: a command is what its button said. */
  function said(text: string): string {
    const [, name, words] = /^\s*\/([\w-]+)(?:\s+(\S[^]*))?\s*$/.exec(text) ?? [];
    const label = name && list.data.value?.find((c) => c.name === name)?.label;
    if (!label) return text;
    return words ? t('{0}: {1}', fromServer(label), words) : fromServer(label);
  }
  return { fitting, said };
});
