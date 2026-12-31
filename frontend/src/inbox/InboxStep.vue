<script setup lang="ts">
// The usual step for one thing in the Inbox, by the button that it has on its own page. What
// depends on how its workspace is set up is offered while that is the open one: the names of these
// buttons and what they ask come from there. Without a step there is no button.
import { computed, ref } from 'vue';
import type { Task } from '../api/types';
import type { InboxItem } from '../api/types.gen';
import RepairDialog from '../production/RepairDialog.vue';
import AgentButton from '../shipping/AgentButton.vue';
import ChangeStep from '../shipping/ChangeStep.vue';
import { t } from '../i18n';
import { taskLink } from '../lib/links';
import { call } from '../stores/call';
import { useOpenPage } from '../stores/openPage';
import { at } from '../stores/openWorkspace';
import { useWorkspacesStore } from '../stores/workspaces';
import { questionOf } from '../task/notes';
import StepButton from '../task/StepButton.vue';
import { useSteps } from '../task/steps';
import { useAction } from '../ui/action';
import { titleOf } from './said';

const props = defineProps<{ item: InboxItem; task?: Task; /** It is in the open workspace. */ here: boolean; /** There is room for every step of a task, and not only for its usual one. */ all?: boolean }>();
const emit = defineEmits<{ open: []; changed: [] }>();
const title = computed(() => titleOf(props.item));

/** What is done on the page that the item opens. A question of the open workspace is a step of its task. */
const there = computed(() => {
  const { kind } = props.item;
  if (kind === 'hooks') return { label: t('Allow'), of: t('Allow “{0}”', title.value) };
  if (kind === 'message') return { label: t('Reply'), of: t('Reply “{0}”', title.value) };
  return !props.here && props.task && questionOf(props.task) ? { label: t('Answer'), of: t('Answer “{0}”', title.value) } : undefined;
});

const ofTask = useSteps(() => (props.here ? props.task : undefined));
const steps = computed(() => (props.all ? ofTask.value : ofTask.value.slice(0, 1)));

const again = useAction((run: string) => call('POST /shipping/hooks/{run}/again', { run }), { failed: t('The hook was not started.') });
async function repeat(run: string) {
  if (await again.run(run)) emit('changed');
}

const repairing = ref(false);

// An issue or an error that is no task yet needs nothing of its workspace, so it is decided from anywhere.
const workspaces = useWorkspacesStore();
const opening = useAction(useOpenPage(), { failed: t('The page was not opened.') });
const within = () => { const of = workspaces.workspaces.find((w) => w.id === props.item.workspace); return of && at(of); };
const creating = useAction((id: string) => call('POST /inbox-events/task', { body: { id }, within: within() }), {
  failed: t('The task was not created.'), done: t('Task created'),
  next: ({ id }) => ({ label: t('Open'), run: () => { void opening.run(taskLink(id), props.item.workspace); } }),
});
const ignoring = useAction((id: string) => call('POST /inbox-events/ignore', { body: { id }, within: within() }), { failed: t('It was not ignored.') });
async function decide(how: typeof creating, id: string) {
  if (await how.run(id)) emit('changed');
}
</script>

<template>
  <button v-if="there" type="button" class="btn quiet lead" :aria-label="there.of" @click="emit('open')">{{ there.label }}</button>
  <a v-else-if="item.deployment?.url" class="btn quiet lead" :href="item.deployment.url" target="_blank" rel="noopener" :aria-label="t('Approve “{0}”', title)">Approve</a>
  <template v-else-if="item.event">
    <button type="button" class="btn quiet lead" :aria-label="t('Create task for “{0}”', title)" :disabled="creating.busy() || ignoring.busy()" @click="decide(creating, item.event.id)">Create task</button>
    <button type="button" class="btn quiet" :aria-label="t('Ignore “{0}”', title)" :disabled="creating.busy() || ignoring.busy()" @click="decide(ignoring, item.event.id)">Ignore</button>
  </template>
  <template v-else-if="steps.length"><StepButton v-for="step in steps" :key="step.label" :step="step" @done="emit('changed')" /></template>
  <template v-else-if="here">
    <ChangeStep v-if="item.change && item.repository" :work="item.change" :repository="item.repository" :to="item.path" @changed="emit('changed')" />
    <AgentButton v-else-if="item.kind === 'branch' && item.repository" to="repair" class="quiet lead" :of="{ folder: item.repository.folder }" :aria-label="t('Fix “{0}”', title)" @told="emit('changed')">Fix</AgentButton>
    <button v-else-if="item.hook" type="button" class="btn quiet lead" :aria-label="t('Retry “{0}”', title)" :disabled="again.busy()" @click="repeat(item.hook.id)">Retry</button>
    <template v-else-if="item.error">
      <button type="button" class="btn quiet lead" title="Opens a new task for it" :aria-label="t('Fix “{0}”', title)" @click="repairing = true">Fix</button>
      <RepairDialog v-if="repairing" :note="item.error" @close="repairing = false" @added="repairing = false; emit('changed')" />
    </template>
  </template>
</template>
