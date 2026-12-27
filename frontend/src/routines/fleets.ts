// What the fleet of a routine is called.
import { api } from '../api/client';
import type { Flow, Task } from '../api/types';
import { useResource } from '../ui/resource';

const DEFAULT = 'implement';

/** Gives the name of the fleet that the tasks of a routine go to, or '' until it is known. */
export function useFleetOf(): (routine: Task) => string {
  // Only names are shown, so a failure is not worth a message.
  const fleets = useResource(() => api<Flow[] | null>('GET', '/api/flows'));
  return (routine) => {
    const known = new Map((fleets.data.value ?? []).map((f) => [f.slug, f.name]));
    // The tasks of a routine whose fleet is gone go to the default one.
    return known.get(routine.routine_spawn_flow ?? DEFAULT) ?? known.get(DEFAULT) ?? '';
  };
}
