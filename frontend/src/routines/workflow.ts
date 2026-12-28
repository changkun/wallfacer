// What the workflow is called that the tasks of a routine run.
import { nameOf, USUAL, useDefinitions } from '../agents/definitions';
import type { Task } from '../api/types';
import { useOpenWorkspaceStore } from '../stores/openWorkspace';

/** Gives the name, or '' until it is known. Only names are shown, so a failure is not worth a message. */
export function useWorkflowOf(): (routine: Task) => string {
  const all = useDefinitions();
  const workspace = useOpenWorkspaceStore();
  return ({ routine_spawn_flow: own }) => (all.data.value ? nameOf(all.data.value, own || workspace.state?.workspace.workflow || USUAL) : '');
}
