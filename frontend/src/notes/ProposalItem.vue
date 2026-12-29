<script setup lang="ts">
// Something that should be done, as an agent took it from the note. Its title and for whom
// it is are a row; a press shows the prompt, the sentence it is from, and what can become of it.
import { computed, ref } from 'vue';
import { RouterLink } from 'vue-router';
import { specLink, taskLink } from '../lib/links';
import { useTaskStore } from '../stores/tasks';
import { taskName } from '../task/dependencies';
import { useAction } from '../ui/action';
import AppIcon from '../ui/AppIcon.vue';
import AppMenu from '../ui/AppMenu.vue';
import MarkdownText from '../ui/MarkdownText.vue';
import { useDraft } from './draft';
import { dismiss, makeTask, type Note, type Proposal } from './server';

const props = defineProps<{
  note: Note;
  proposal: Proposal;
  /** A task that is made here is given to an agent at once. */
  startsAtOnce?: boolean;
}>();
const emit = defineEmits<{ change: [Note] }>();
const tasks = useTaskStore();
const draft = useDraft();

const open = ref(false);

const same = computed(() => {
  const of = props.proposal.same;
  if (!of) return null;
  if (of.kind === 'spec') return { what: 'spec', name: of.title || of.id, to: specLink(of.id, of.folder) };
  const task = tasks.find(of.id);
  return { what: 'task', name: task ? taskName(task) : '', to: task ? taskLink(task.id) : null };
});

const making = useAction(async () => emit('change', await makeTask(props.note.id, props.proposal.id)), { failed: 'The task was not created.' });
const dismissing = useAction(async () => emit('change', await dismiss(props.note.id, props.proposal.id, true)), { failed: 'The proposal was not dismissed.' });
const busy = computed(() => making.busy() || dismissing.busy());
const isSpec = computed(() => props.proposal.kind === 'spec');
const instead = computed(() => [isSpec.value ? { id: 'task' as const, label: 'Create task instead' } : { id: 'spec' as const, label: 'Create spec instead' }]);
const act = (kind: 'task' | 'spec') => (kind === 'spec' ? draft.askForSpec(props.proposal) : void making.run());
</script>

<template>
  <article class="proposal" :aria-label="proposal.title">
    <button type="button" class="proposal__head" :aria-expanded="open" @click="open = !open">
      <span class="proposal__title">{{ proposal.title }} <span v-if="proposal.for" class="proposal__small">For {{ proposal.for }}</span></span>
      <AppIcon :name="open ? 'chevron-up' : 'chevron-down'" :size="12" />
    </button>
    <div v-if="open" class="proposal__body">
      <MarkdownText :text="proposal.prompt" />
      <blockquote v-if="proposal.source">“{{ proposal.source }}”</blockquote>
      <p v-if="!proposal.found" class="proposal__small proposal__doubt"><AppIcon name="alert" :size="12" /> Quote not found in the note</p>
      <p v-if="proposal.task" class="proposal__small">Its task was deleted or is not visible to you.</p>
      <p v-if="same" class="proposal__small">
        A similar {{ same.what }} exists<template v-if="same.to">: <RouterLink class="link" :to="same.to">{{ same.name }}</RouterLink></template>
      </p>
      <p v-if="startsAtOnce && !isSpec" class="proposal__small">The task may start automatically</p>
      <div class="proposal__actions">
        <button type="button" class="btn sm quiet lead" :disabled="busy" @click="act(proposal.kind)">{{ isSpec ? 'Create spec' : 'Create task' }}</button>
        <button type="button" class="btn quiet" @click="draft.discuss(note, proposal)">Discuss</button>
        <button type="button" class="btn quiet" :disabled="busy" @click="dismissing.run()">Dismiss</button>
        <AppMenu :items="instead" :label="`More for “${proposal.title}”`" button-class="icon-btn sm" :disabled="busy" @select="act" />
      </div>
    </div>
  </article>
</template>

<style scoped>
.proposal__head {
  display: flex;
  align-items: center;
  gap: 8px;
  width: calc(100% + 16px);
  min-height: var(--touch);
  margin: 0 -8px;
  padding: 6px 8px;
  border: none;
  border-radius: var(--r-sm);
  background: none;
  color: var(--ink);
  font: inherit;
  text-align: left;
  cursor: pointer;
}
.proposal__head:hover {
  background: var(--bg-hover);
}
.proposal__head > svg {
  flex: none;
  color: var(--ink-3);
}
.proposal__title {
  flex: 1;
  min-width: 0;
  overflow-wrap: anywhere;
}
.proposal__small,
blockquote {
  color: var(--ink-3);
  font-size: var(--fs-sm);
}
.proposal__title > .proposal__small {
  margin-left: 4px;
}
.proposal__body {
  display: grid;
  gap: 6px;
  padding: 2px 0 12px;
  color: var(--ink-2);
  overflow-wrap: anywhere;
}
p,
blockquote {
  margin: 0;
}
.proposal__doubt {
  color: var(--warn-ink);
}
.proposal__actions {
  display: flex;
  align-items: center;
  gap: 2px;
  margin-top: 4px;
}
.proposal__actions > :first-child {
  margin-right: 4px;
}
</style>
