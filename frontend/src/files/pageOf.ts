// The page that an open file is. One that the server keeps is in the list of the pages. Any other
// web page of the workspace gets its address when its file was read, and again when it changed.
import { computed, type ComputedRef } from 'vue';
import type { PageFile } from '../api/types';
import { call } from '../stores/call';
import { useOpenWorkspaceStore } from '../stores/openWorkspace';
import { useResource, type Resource } from '../ui/resource';
import type { FileTab } from './editorTabs';
import { isWebPage, usePagesStore } from './pages';

export function usePageOf(tab: () => FileTab | undefined): {
  page: ComputedRef<PageFile | undefined>;
  /** Where page comes from when it is a file of a repository, and null for any other. */
  coming: ComputedRef<Resource<PageFile | undefined> | null>;
} {
  const pages = usePagesStore();
  const workspace = useOpenWorkspaceStore();
  const isInRepository = computed(() => { const t = tab(); return !!t && t.workspace !== workspace.pagesFolder && isWebPage(t.path); });
  const own = useResource<PageFile | undefined>(async (signal, have) => {
    const t = tab();
    // While its file is read again, the page that is there keeps its place.
    if (!t || !isInRepository.value || t.state === 'waiting' || t.state === 'loading') return have;
    return call('GET /explorer/page', { query: { workspace: t.workspace, path: t.path }, signal });
  }, { reloadOn: [() => tab()?.state, () => tab()?.version] });

  return {
    page: computed(() => (isInRepository.value ? own.data.value : pages.at(tab()?.path ?? ''))),
    coming: computed(() => (isInRepository.value ? own : null)),
  };
}
