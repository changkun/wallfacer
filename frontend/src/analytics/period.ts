// Numbers that belong to the open workspace and a period. Those of the last
// period stay while the next is loaded, but not once that has failed: they
// would stand under its name.
import { computed, type Ref } from 'vue';
import { api } from '../api/client';
import { useConfigStore } from '../stores/config';
import { useResource, type Resource } from '../ui/resource';

export interface OfPeriod<T> {
  days: number;
  figures: T;
}

export function useOfPeriod<T>(path: string, days: () => number): Resource<OfPeriod<T>> {
  const config = useConfigStore();
  const resource = useResource<OfPeriod<T>>(async (signal) => {
    const asked = days();
    return { days: asked, figures: await api<T>('GET', `${path}?days=${asked}`, undefined, signal) };
  }, { reloadOn: [days], forgetOn: [() => config.workspaceId] });
  const data = computed(() => {
    const loaded = resource.data.value;
    return resource.error.value && loaded?.days !== days() ? undefined : loaded;
  });
  return { ...resource, data: data as Ref<OfPeriod<T> | undefined> };
}
