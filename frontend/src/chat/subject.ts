// What is open on the page and can go with a message: a drawing, a file, a note. The chat
// button of the bar opens the window with it attached; in an open window it is offered. It
// is taken when the message is sent, so the agent gets it as it is then. A spec is not one:
// it is what a message is about, see about.ts.
import { defineStore } from 'pinia';
import { computed, onBeforeMount, onBeforeUnmount, ref, shallowRef, watch } from 'vue';
import type { IconName } from '../ui/icons';
import type { Begun } from './chatWindow';

export type SubjectKind = 'drawing' | 'file' | 'note';
export const SUBJECT_ICON: Record<SubjectKind, IconName> = { drawing: 'whiteboard', file: 'file', note: 'notes' };

export interface Subject {
  kind: SubjectKind;
  /** Tells it from others of its kind. */
  id: string;
  name: string;
  /** Which part of it is meant, when it is not all. */
  part?: string;
  /** What a message says and has with it for this. */
  give: () => Promise<Partial<Begun>>;
}

const same = (a: Subject | null, b: Subject | null) => a?.kind === b?.kind && a?.id === b?.id;

export const useSubjectStore = defineStore('chatSubject', () => {
  const here = shallowRef<Subject | null>(null);
  const on = ref(false);
  /** What goes with the next message. */
  const attached = computed(() => (on.value ? here.value : null));
  /** What was attached when the page showed something else. */
  const left = shallowRef<Subject | null>(null);

  function show(now: Subject | null) {
    if (!same(here.value, now)) {
      left.value = attached.value;
      on.value = false;
    }
    here.value = now;
  }
  return { here, attached, left, show, attach: () => { on.value = !!here.value; }, detach: () => { on.value = false; } };
});

/**
 * Tells the chat what the page on screen shows. What is attached is taken from the page
 * before it goes, so a page calls this before whatever clears the thing away when it goes.
 */
export function useSubject(of: () => Subject | null) {
  const store = useSubjectStore();
  let mine: Subject | null = null;
  onBeforeUnmount(() => { if (same(store.here, mine)) store.show(null); });
  // Only now is the whole page set up, of which the function may read anything.
  onBeforeMount(() => { watch(of, (now) => { mine = now; store.show(now); }, { immediate: true, flush: 'sync' }); });
}

/** A message with what is given for a subject. What the person wrote stays first, since it can begin with a command. */
export async function withSubject({ text, files = [] }: Begun, subject: Subject): Promise<Required<Begun>> {
  const { text: after = '', files: more = [] } = await subject.give();
  return { text: [text, after].filter(Boolean).join('\n\n'), files: [...files, ...more] };
}
