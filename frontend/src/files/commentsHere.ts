// The comments on the file that is open in the editor.
import { computed, ref, watch, type Ref } from 'vue';
import { ownUnsent, useThreadStore, type Thread } from '../comments/threads';
import { plural } from '../lib/format';
import { within } from '../lib/paths';
import type { Sign } from './commentLines';
import type { FileTab } from './editorTabs';

/** The path of a file in its folder. An archived spec has the comments that it had before. */
function pathOf(tab: FileTab): string {
  return within(tab.path, [tab.workspace])?.label.replace(/^specs\/\.archive\//, 'specs/') ?? '';
}

/**
 * asSaved says whether the text in the editor is the one on disk. In any other the lines are
 * elsewhere, so what is on them is out of sight until the file is saved.
 */
export function useCommentsHere(tab: Ref<FileTab | undefined>, asSaved: () => boolean) {
  const threads = useThreadStore();
  const all = computed(() => threads.of(''));
  const here = computed(() => {
    const at = tab.value;
    const path = at && pathOf(at);
    return at ? all.value.filter((t) => t.path === path && (!t.folder || t.folder === at.workspace)) : [];
  });
  watch(() => tab.value?.version, (_now, before) => { if (before) void threads.load(''); });

  const byLine = computed(() => {
    const lines = new Map<number, Thread[]>();
    for (const t of here.value) if (t.to > 0) lines.set(t.to, [...lines.get(t.to) ?? [], t]);
    return lines;
  });
  const signs = computed(() => (asSaved() ? new Map<number, Sign>([...byLine.value].map(([line, on]) => [line, {
    label: `Show ${plural(on.length, 'comment')} on line ${line}`, done: on.every((t) => t.state === 'resolved'),
  }])) : undefined));

  // --- What is open below the lines ---

  const opened = ref(new Set<string>());
  const writing = ref<{ from: number; to: number; lines: string } | null>(null);
  const text = ref('');
  const shownAt = (line: number) => (byLine.value.get(line) ?? []).filter((t) => opened.value.has(t.id));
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
  function press(at: { from: number; to: number; lines: string }) {
    const on = byLine.value.get(at.to) ?? [];
    if (!on.length) writing.value = at;
    else if (shownAt(at.to).length) on.forEach((t) => opened.value.delete(t.id));
    else open(at.to);
  }
  function stop() {
    writing.value = null;
    text.value = '';
  }
  async function write(words: string) {
    const known = new Set(all.value.map((t) => t.id));
    await threads.begin('', { ...writing.value!, folder: tab.value!.workspace, path: pathOf(tab.value!), text: words });
    for (const t of all.value) if (!known.has(t.id)) opened.value.add(t.id);
    stop();
  }

  /** What the person has said and no agent has: on this spec, or on code, wherever it is. */
  const toSend = computed(() => {
    const about = ownUnsent(here.value).filter((t) => t.receiver?.kind === 'chat');
    return about.length ? about : ownUnsent(all.value).filter((t) => t.receiver?.kind === 'task');
  });

  return { signs, below, shownAt, writing, text, toSend, open, press, write, stop };
}
