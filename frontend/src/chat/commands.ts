// The commands of a chat: what "/" offers, and what a message that is one is called.
import { defineStore } from 'pinia';
import { api } from '../api/client';
import type { ChatCommand } from '../api/types';
import { inWorkspace, useOpenWorkspaceStore } from '../stores/openWorkspace';
import { useResource } from '../ui/resource';

export const useCommands = defineStore('chatCommands', () => {
  const workspace = useOpenWorkspaceStore();
  const list = useResource(
    async (signal) => await api<ChatCommand[] | null>('GET', inWorkspace('/agent/commands'), undefined, signal) ?? [],
    { reloadOn: [() => workspace.id] },
  );

  /** The commands, asked for once more when they are not there. */
  async function all(): Promise<ChatCommand[]> {
    if (!list.data.value) await list.reload();
    if (!list.data.value) throw new Error(list.error.value);
    return list.data.value;
  }

  /** What a message says to a person: a command without any words is what its button said. */
  function said(text: string): string {
    const name = /^\s*\/([\w-]+)\s*$/.exec(text)?.[1];
    return (name && list.data.value?.find((c) => c.name === name)?.label) || text;
  }
  return { all, said };
});
