// Numbers that belong to the open workspace and a period. Those of the last
// period stay while the next is loaded, but not once that has failed: they
// would stand under its name.
import { computed, type Ref } from 'vue';
import { api } from '../api/client';
import { useResource, type Resource } from '../ui/resource';
import { useConfigStore } from '../stores/config';
import { inWorkspace, useOpenWorkspaceStore } from '../stores/openWorkspace';

/** The period that holds while the person has chosen none, in days; 0 is all time. */
export function useUsualPeriod() {
  const config = useConfigStore();
  return computed(() => config.server?.agent_session_window_days ?? 30);
}

export interface OfPeriod<T> {
  days: number;
  figures: T;
}

export function useOfPeriod<T>(path: string, days: () => number): Resource<OfPeriod<T>> {
  const workspace = useOpenWorkspaceStore();
  const resource = useResource<OfPeriod<T>>(async (signal) => {
    const asked = days();
    return { days: asked, figures: await api<T>('GET', inWorkspace(`${path}?days=${asked}`), undefined, signal) };
  }, { reloadOn: [days], forgetOn: [() => workspace.id] });
  const data = computed(() => {
    const loaded = resource.data.value;
    return resource.error.value && loaded?.days !== days() ? undefined : loaded;
  });
  return { ...resource, data: data as Ref<OfPeriod<T> | undefined> };
}
