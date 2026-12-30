// What people say to each other about a task. Its agent is not told of it, unless the
// person whose task it is passes it on.
import { defineStore } from 'pinia';
import { onMounted, onScopeDispose, ref, watch } from 'vue';

export interface Said {
  id: string;
  /** Who said it, as the reader calls them. */
  name: string;
  /** Whose letter to show without a picture, when the name is “You”. */
  portrait?: string;
  picture?: string;
  text: string;
  sent: string;
  /** The reader sees it for the first time. */
  fresh?: boolean;
  /** It is no message: the text is what the person did, as in “took it”. */
  event?: boolean;
}

/** The message in the words that the agent gets. */
export function passedOn({ name, text }: Pick<Said, 'name' | 'text'>): string {
  return [`${name} writes about this task:`, text.split('\n').map((line) => `> ${line}`.trimEnd()).join('\n')].join('\n\n');
}

/**
 * Marks what is new when the caller is there, or comes since, for as long as it is there.
 * unseen are the IDs of the messages that the person has not seen, and saw is called once
 * they can see them.
 */
export function useFresh(unseen: () => string[], saw: () => void) {
  const fresh = ref(new Set<string>());
  function look() {
    const ids = unseen();
    if (document.hidden || !ids.length) return;
    fresh.value = new Set([...fresh.value, ...ids]);
    saw();
  }
  watch(() => unseen().join(), look);
  onMounted(() => { look(); document.addEventListener('visibilitychange', look); });
  onScopeDispose(() => document.removeEventListener('visibilitychange', look));
  return fresh;
}

/** What somebody has begun to write, by the task. It is kept for as long as the page is open. */
export const useRemarkDraftStore = defineStore('remark-drafts', () => {
  const drafts = ref<Record<string, string>>({});
  const of = (task: string) => drafts.value[task] ?? '';
  const write = (task: string, text: string) => { drafts.value = { ...drafts.value, [task]: text }; };
  return { of, write };
});
