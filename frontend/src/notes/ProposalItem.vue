<script setup lang="ts">
// Something that should be done, as an agent took it from the note: what it is, for
// whom, the sentence it is about, and what can become of it.
import { computed, ref } from 'vue';
import { RouterLink } from 'vue-router';
import { specLink, taskLink } from '../lib/links';
import { plainText } from '../lib/plainText';
import { useTaskStore } from '../stores/tasks';
import { taskName } from '../task/dependencies';
import { useAction } from '../ui/action';
import AppIcon from '../ui/AppIcon.vue';
import AppMenu from '../ui/AppMenu.vue';
import MarkdownText from '../ui/MarkdownText.vue';
import { useDraft } from './draft';
import { dismiss, makeTask, type Note, type Proposal } from './server';

const props = defineProps<{ note: Note; proposal: Proposal }>();
const emit = defineEmits<{ change: [Note] }>();
const tasks = useTaskStore();
const draft = useDraft();

const FOLDED = 140;
const whole = ref(false);
const prompt = computed(() => plainText(props.proposal.prompt));

const same = computed(() => {
  const of = props.proposal.same;
  if (!of) return null;
  if (of.kind === 'spec') return { what: 'spec', name: of.title || of.id, to: specLink(of.id, of.folder) };
  const task = tasks.find(of.id);
  return { what: 'task', name: task ? taskName(task) : '', to: task ? taskLink(task.id) : null };
});

const making = useAction(async () => emit('change', await makeTask(props.note.id, props.proposal.id)), { failed: 'The task was not made.' });
const dismissing = useAction(async () => emit('change', await dismiss(props.note.id, props.proposal.id, true)), { failed: 'The proposal was not dismissed.' });
const busy = computed(() => making.busy() || dismissing.busy());
const isSpec = computed(() => props.proposal.kind === 'spec');
const instead = computed(() => [isSpec.value ? { id: 'task' as const, label: 'Make a task instead' } : { id: 'spec' as const, label: 'Write a spec instead' }]);
const act = (kind: 'task' | 'spec') => (kind === 'spec' ? draft.askForSpec(props.proposal) : void making.run());
</script>

<template>
  <article class="proposal" :aria-label="proposal.title">
    <h4>{{ proposal.title }}</h4>
    <p v-if="proposal.for" class="proposal__small">For {{ proposal.for }}</p>
    <MarkdownText v-if="whole" class="proposal__prompt" :text="proposal.prompt" />
    <p v-else class="proposal__prompt proposal__prompt--folded">{{ prompt }}</p>
    <button v-if="prompt.length > FOLDED" type="button" class="btn quiet at-edge" :aria-expanded="whole" @click="whole = !whole">{{ whole ? 'Show less' : 'Show all' }}</button>
    <blockquote v-if="proposal.source">“{{ proposal.source }}”</blockquote>
    <p v-if="!proposal.found" class="proposal__small proposal__doubt"><AppIcon name="alert" :size="12" /> Not found in the note or its transcript</p>
    <p v-if="proposal.task" class="proposal__small">Its task was deleted, or you cannot see it.</p>
    <p v-if="same" class="proposal__small">
      There is a {{ same.what }} for this already<template v-if="same.to">: <RouterLink class="link" :to="same.to">{{ same.name }}</RouterLink></template>
    </p>
    <div class="proposal__actions">
      <button type="button" class="btn sm quiet lead" :disabled="busy" @click="act(proposal.kind)">{{ isSpec ? 'Write a spec' : 'Make a task' }}</button>
      <button type="button" class="btn quiet" @click="draft.discuss(note, proposal)">Discuss</button>
      <button type="button" class="btn quiet" :disabled="busy" @click="dismissing.run()">Dismiss</button>
      <AppMenu :items="instead" :label="`More for “${proposal.title}”`" button-class="icon-btn sm" :disabled="busy" @select="act" />
    </div>
  </article>
</template>

<style scoped>
.proposal {
  padding: 10px 0;
}
.proposal + .proposal {
  border-top: 1px solid var(--rule);
}
h4 {
  margin: 0;
  font-size: var(--fs-base);
  font-weight: var(--fw-medium);
  overflow-wrap: anywhere;
}
p {
  margin: 0;
}
.proposal__small,
blockquote {
  color: var(--ink-3);
  font-size: var(--fs-sm);
}
.proposal__prompt {
  margin-top: 4px;
  color: var(--ink-2);
  overflow-wrap: anywhere;
}
.proposal__prompt--folded {
  display: -webkit-box;
  -webkit-box-orient: vertical;
  -webkit-line-clamp: 3;
  overflow: hidden;
}
blockquote {
  margin: 4px 0 0;
  overflow-wrap: anywhere;
}
.proposal__doubt {
  color: var(--warn-ink);
}
.proposal__doubt svg {
  vertical-align: -2px;
}
.proposal__actions {
  display: flex;
  align-items: center;
  gap: 2px;
  margin-top: 8px;
}
.proposal__actions > :first-child {
  margin-right: 4px;
}
</style>
