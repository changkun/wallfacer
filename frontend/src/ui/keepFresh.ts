// What changes without a word from the server is loaded again every few seconds, as long
// as it goes on and somebody can see the page.
import { onScopeDispose } from 'vue';
import type { Resource } from './resource';

const EVERY_MS = 4000;

export function keepFresh<T>(resource: Resource<T>, active: (shown: T | undefined) => boolean): Resource<T> {
  const timer = setInterval(() => {
    if (active(resource.data.value) && !document.hidden && !resource.loading.value) void resource.reload();
  }, EVERY_MS);
  onScopeDispose(() => clearInterval(timer));
  return resource;
}
