// Which finished specs no longer describe their code. The server compares them when it is asked.
import { onMounted, watch } from 'vue';
import { onReturn } from '../lib/connection';
import { useOpenWorkspaceStore } from '../stores/openWorkspace';
import { useSpecStore } from '../stores/specs';
import { useWhileSeen } from '../ui/whileSeen';

const EVERY_MS = 5 * 60_000;

/** Asks when the plan opens, in whichever layout, and again while somebody looks at it. */
export function useOutdatedCheck() {
  const specs = useSpecStore();
  const workspace = useOpenWorkspaceStore();
  onMounted(specs.findStale);
  useWhileSeen(specs.findStale, EVERY_MS);
  watch(() => workspace.foldersKey, specs.findStale);
  onReturn(() => { if (specs.staleError) void specs.findStale(); });
}
