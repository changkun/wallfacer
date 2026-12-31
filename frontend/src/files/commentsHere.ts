// The comments on the file that is open in the editor.
import { computed, ref, watch, type Ref } from 'vue';
import { useGiving } from '../comments/giving';
import { ownUnsent, useThreadStore, type Thread } from '../comments/threads';
import { tn } from '../i18n';
import { within, withoutArchive } from '../lib/paths';
import type { Sign } from './commentLines';
import type { FileTab } from './editorTabs';
import { useOpenWorkspaceStore } from '../stores/openWorkspace';

/** Lines of the file, and what is on them. */
interface Lines { from: number; to: number; lines: string }

/**
 * asSaved says whether the text in the editor is the one on disk. In any other the lines are
 * elsewhere, so what is on them is out of sight until the file is saved. allOpen says whether
 * comments are shown without a press, where nothing beside the lines tells of them.
 */
export function useCommentsHere(tab: Ref<FileTab | undefined>, asSaved: () => boolean, allOpen: () => boolean) {
  const threads = useThreadStore();
  const workspace = useOpenWorkspaceStore();
  const give = useGiving();
  const all = computed(() => threads.of(''));
  /** The folder and the path of the file, as comments name it. */
  const at = computed(() => tab.value && (workspace.specIn(tab.value.path)
    ?? { folder: tab.value.workspace, path: withoutArchive(within(tab.value.path, [tab.value.workspace])?.label ?? '') }));
  const here = computed(() => (at.value ? all.value.filter((t) => t.path === at.value!.path && (!t.folder || t.folder === at.value!.folder)) : []));
  watch(() => tab.value?.version, (_now, before) => { if (before) void threads.load(''); });

  const byLine = computed(() => {
    const lines = new Map<number, Thread[]>();
    for (const t of here.value) if (t.to > 0) lines.set(t.to, [...lines.get(t.to) ?? [], t]);
    return lines;
  });
  const signs = computed(() => (asSaved() ? new Map<number, Sign>([...byLine.value].map(([line, on]) => [line, {
    label: tn(on.length, 'Show {0} comment on line {1}', 'Show {0} comments on line {1}', line), done: on.every((t) => t.state === 'resolved'),
  }])) : undefined));

  // --- What is open below the lines ---

  const opened = ref(new Set<string>());
  /** Those that nobody has to look at any more too, where all are open. */
  const showDone = ref(false);
  const hasDone = computed(() => [...byLine.value.values()].flat().some((t) => t.state === 'resolved'));
  const writing = ref<Lines | null>(null);
  const text = ref('');
  const shownAt = (line: number) => (byLine.value.get(line) ?? []).filter((t) => opened.value.has(t.id) || (allOpen() && (showDone.value || t.state !== 'resolved')));
  const below = computed(() => {
    if (!asSaved()) return [];
    const lines = new Set([...byLine.value.keys()].filter((line) => shownAt(line).length));
    if (writing.value) lines.add(writing.value.to);
    return [...lines];
  });

  function open(line: number) {
    for (const t of byLine.value.get(line) ?? []) opened.value.add(t.id);
  }
  /** Shows what is on a line, or puts it away. On a line without comments, one begins. */
  function press(at: Lines) {
    const on = byLine.value.get(at.to) ?? [];
    if (!on.length) begin(at);
    else if (shownAt(at.to).length) on.forEach((t) => opened.value.delete(t.id));
    else open(at.to);
  }
  function begin(at: Lines) {
    writing.value = at;
  }
  function stop() {
    writing.value = null;
    text.value = '';
  }
  async function write(words: string, atOnce: boolean) {
    const thread = await threads.begin('', { ...writing.value!, ...at.value!, text: words });
    opened.value.add(thread);
    stop();
    if (atOnce) give('', thread);
  }

  /** What the person has said and no agent has: on this spec, or on code, wherever it is. */
  const toSend = computed(() => {
    const about = ownUnsent(here.value).filter((t) => t.receiver?.kind === 'chat');
    return about.length ? about : ownUnsent(all.value).filter((t) => t.receiver?.kind === 'task');
  });

  return { signs, below, shownAt, showDone, hasDone, writing, text, toSend, open, press, begin, write, stop };
}
