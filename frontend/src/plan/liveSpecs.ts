// The specs of the workspace, for as long as a page shows them: loaded once, and then as their files change.
import { onMounted, watch } from 'vue';
import type { SpecTree } from '../api/types';
import { useSse } from '../lib/useSse';
import { inWorkspace, useOpenWorkspaceStore } from '../stores/openWorkspace';
import { useSpecStore } from '../stores/specs';

export function useLiveSpecs(): void {
  const workspace = useOpenWorkspaceStore();
  const specs = useSpecStore();
  useSse({ url: () => inWorkspace('/specs/stream'), listeners: { snapshot: (data) => specs.applyTree(data as SpecTree) } });
  onMounted(() => { void specs.fetchTree(); });
  watch(() => workspace.foldersKey, (_now, before) => { if (before) void specs.fetchTree(); });
}
