// What the workflow is called that the tasks of a routine run, where it is one of its own.
import { nameOf, USUAL, useDefinitions } from '../agents/definitions';
import type { Task } from '../api/types';
import { useOpenWorkspaceStore } from '../stores/openWorkspace';

/** Gives the name, or '' for the workflow that new tasks have, and until it is known. Only names are shown, so a failure is not worth a message. */
export function useOwnWorkflow(): (routine: Task) => string {
  const all = useDefinitions();
  const workspace = useOpenWorkspaceStore();
  return ({ routine_spawn_flow: own }) => (own && own !== (workspace.state?.workspace.workflow || USUAL) && all.data.value ? nameOf(all.data.value, own) : '');
}
