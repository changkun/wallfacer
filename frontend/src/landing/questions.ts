// Why nothing lands on a branch of the open workspace. The rail and the open task
// read the same answer. The server is asked only while a task stands still for it.
import { defineStore } from 'pinia';
import { computed, markRaw } from 'vue';
import { api } from '../api/client';
import type { LineQuestions } from '../api/types.gen';
import { inWorkspace, useOpenWorkspaceStore } from '../stores/openWorkspace';
import { useTaskStore } from '../stores/tasks';
import { useResource } from '../ui/resource';
import { heldFolders } from './line';

export const useLineQuestions = defineStore('line questions', () => {
  const workspace = useOpenWorkspaceStore();
  const tasks = useTaskStore();
  const held = computed(() => [...new Set(tasks.tasks.flatMap(heldFolders))].sort().join('\n'));
  const answer = useResource<LineQuestions>(
    async (signal) => (held.value ? api('GET', inWorkspace('/git/line-questions'), undefined, signal) : { questions: [] }),
    { reloadOn: [held], forgetOn: [() => workspace.id] },
  );
  const inFolder = (folder: string) => answer.data.value?.questions?.find((q) => q.folder === folder);
  // Its parts are refs, which the store would take out.
  return { answer: markRaw(answer), inFolder };
});
