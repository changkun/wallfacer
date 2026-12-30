// The previews of the open workspace: the apps that run from the working copies of its
// tasks, and the one from its folders as they are. The stream of the tasks keeps them.
import { defineStore } from 'pinia';
import { ref, watch } from 'vue';
import { ApiError } from '../api/client';
import type { Preview, PreviewPhase, PreviewProgram } from '../api/types.gen';
import { t } from '../i18n';
import { sentences } from '../lib/format';
import { PREVIEW_END, PREVIEW_PHASE } from '../lib/labels';
import { call } from '../stores/call';
import { useOpenWorkspaceStore } from '../stores/openWorkspace';

export type Running = Preview;

/** What stands in place of a task for the folders as they are; Folder in internal/preview. */
export const FOLDER = 'folder';

export const usePreviews = defineStore('previews', () => {
  const workspace = useOpenWorkspaceStore();
  const all = ref<Running[]>([]);
  // The folders have one in every workspace.
  watch(() => workspace.id, () => { all.value = []; }, { flush: 'sync' });

  const of = (id: string) => all.value.find((p) => p.of === id);
  /** Starts it, or starts it again. */
  async function start(id: string, prepare = false) {
    try {
      await call('POST /previews/{of}', { of: id, body: { prepare } });
    } catch (e) {
      const names = e instanceof ApiError && e.details.running;
      throw Array.isArray(names) ? new Error(sentences((e as Error).message, t('Running: {0}.', names.join(t(', '))))) : e;
    }
  }
  const stop = (id: string) => call('DELETE /previews/{of}', { of: id });
  return { all, of, start, stop };
});

/** How a program stands: "Running", or why it does not run. */
export function standingOf({ phase, end, code }: PreviewProgram): string {
  if (phase !== 'ended') return PREVIEW_PHASE[phase];
  const why = PREVIEW_END[end ?? 'itself'];
  return code ? t('{0} with code {1}', why, code) : why;
}

/** The program that says most about the whole: one that ended, else the one that is least far. */
export function leastOf(preview: Running): PreviewProgram | undefined {
  const order: PreviewPhase[] = ['ended', 'preparing', 'starting', 'running'];
  return [...preview.programs].sort((a, b) => order.indexOf(a.phase) - order.indexOf(b.phase))[0];
}
