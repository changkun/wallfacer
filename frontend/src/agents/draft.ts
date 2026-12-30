// What a person writes on the page of an agent or a workflow, until it is saved.
import { computed, ref, watch, type Ref } from 'vue';
import { sameDefinition } from '../lib/links';
import { useUnsaved } from '../settings/unsaved';
import { useAction } from '../ui/action';

interface Rules<T> {
  /** There is none yet, so it can be saved as it begins. */
  isNew: boolean;
  /** It begins with words of the person, or of an agent for them, that no other place has. */
  written?: boolean;
  /** Why it cannot be saved, or ''. */
  problemOf: (draft: T) => string;
  /** Resolves to its short name. */
  save: (draft: T) => Promise<string>;
  onSaved: (slug: string) => void;
  /** What did not happen when saving fails. */
  failed: string;
  /** What leaving the page costs. */
  lost: string;
}

export function useDraft<T extends object>(start: T, rules: Rules<T>) {
  const textOf = (one: T) => JSON.stringify(one);
  const parsed = (text: string) => JSON.parse(text) as T;
  const draft = ref(parsed(textOf(start))) as Ref<T>;
  const saved = ref(rules.written ? '' : textOf(draft.value));
  const isNew = ref(rules.isNew);
  const changed = computed(() => textOf(draft.value) !== saved.value);
  useUnsaved(() => changed.value, rules.lost, sameDefinition);

  const saving = useAction(async () => {
    const problem = rules.problemOf(draft.value);
    if (problem) throw new Error(problem);
    const sent = textOf(draft.value);
    const slug = await rules.save(parsed(sent));
    // What was written meanwhile is not saved.
    saved.value = sent;
    isNew.value = false;
    rules.onSaved(slug);
  }, { failed: rules.failed, inline: true });
  watch(draft, saving.clearError, { deep: true });

  return {
    draft, changed, saving,
    /** There is something to save. */
    unsaved: computed(() => changed.value || isNew.value),
    /** Changes what is saved and what is on the page in the same way, for what did not come from the person. */
    amend(change: (one: T) => T) {
      draft.value = change(draft.value);
      if (saved.value) saved.value = textOf(change(parsed(saved.value)));
    },
    /** Leaves the page without a question. */
    forget() { saved.value = textOf(draft.value); },
  };
}
