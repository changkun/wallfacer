// What people say to each other about a task. Its agent is not told of it, unless the
// person whose task it is passes it on.
import { defineStore } from 'pinia';
import { ref } from 'vue';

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
}

/** The message in the words that the agent gets. */
export function passedOn({ name, text }: Pick<Said, 'name' | 'text'>): string {
  return `${name} writes about this task:\n\n${text.split('\n').map((line) => `> ${line}`.trimEnd()).join('\n')}`;
}

/** What somebody has begun to write, by the task. It is kept for as long as the page is open. */
export const useRemarkDraftStore = defineStore('remark-drafts', () => {
  const drafts = ref<Record<string, string>>({});
  const of = (task: string) => drafts.value[task] ?? '';
  const write = (task: string, text: string) => { drafts.value = { ...drafts.value, [task]: text }; };
  return { of, write };
});
