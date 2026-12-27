<script setup lang="ts">
// The app of the task, run from its working copy: to try it before the work is accepted,
// beside the same app without the change.
import { computed, nextTick, ref } from 'vue';
import type { Task, TaskEvent } from '../../api/types';
import type { AppProgram } from '../../api/types.gen';
import { instant } from '../../lib/format';
import { FOLDER, usePreviews } from '../../preview/previews';
import ProgramCommands from '../../preview/ProgramCommands.vue';
import ProgramForm from '../../preview/ProgramForm.vue';
import ProgramOffer from '../../preview/ProgramOffer.vue';
import { endOf, quoted } from '../../preview/programs';
import RunningApp from '../../preview/RunningApp.vue';
import { useOpenWorkspaceStore } from '../../stores/openWorkspace';
import { useWorkspacesStore } from '../../stores/workspaces';
import { useAction } from '../../ui/action';
import AppSegments from '../../ui/AppSegments.vue';
import { hasWork } from '../actions';
import { takesMessages } from '../messages';
import { runEnd } from './events';
import OpenSection from './OpenSection.vue';
import type { LineComment } from './diff';
import { useReplyStore } from './reply';
import ReplyForm from './ReplyForm.vue';

const props = defineProps<{ task: Task; events: TaskEvent[] }>();
const emit = defineEmits<{ goto: [comment: LineComment] }>();

const previews = usePreviews();
const workspace = useOpenWorkspaceStore();
const workspaces = useWorkspacesStore();
const replies = useReplyStore();

const programs = computed(() => workspace.state?.workspace.programs ?? []);
const side = ref<'with' | 'without'>('with');
const SIDES = [{ value: 'with', label: 'With the change' }, { value: 'without', label: 'Without it' }] as const;
const of = computed(() => (side.value === 'with' ? props.task.id : FOLDER));
const preview = computed(() => previews.of(of.value));
const repositories = computed(() => Object.keys(props.task.worktree_paths ?? {}));

const changing = ref(false);
const keep = (list: AppProgram[]) => workspaces.update(workspace.id, { programs: list });
async function take(list: AppProgram[]) {
  await keep(list);
  await previews.start(props.task.id);
}
const starting = useAction(() => previews.start(of.value), { failed: 'The app was not started.' });

// A development server sees changed files by itself, and others do not.
const changed = computed(() => (side.value === 'with' && preview.value && runEnd(props.events) > instant(preview.value.started_at)
  ? 'The agent has worked on it since the start. If the page does not show it:' : ''));

const form = ref<InstanceType<typeof ReplyForm> | null>(null);
/** Puts the end of the output into the field, where the person can say more. */
async function tell(output: string, ended: boolean) {
  const said = `I ran the app with your changes, and it ${ended ? 'ended after' : 'prints'} this:\n\n${quoted(endOf(output))}`;
  replies.write(props.task.id, [replies.of(props.task.id).text.trim(), said].filter(Boolean).join('\n\n'));
  await nextTick();
  form.value?.focus();
}
</script>

<template>
  <ProgramOffer v-if="!programs.length && !preview" :take="take" />
  <ProgramForm v-else-if="changing" :programs="programs" :folders="workspace.folders" verb="Save" :save="keep" @close="changing = false" />
  <template v-else>
    <RunningApp v-if="preview" :key="of" :preview="preview" :changed="changed" @change="changing = true">
      <AppSegments v-model="side" compact label="Which files the app runs from" :options="SIDES" />
      <template #output="{ text, ended }">
        <button v-if="side === 'with' && takesMessages(task)" type="button" class="btn quiet lead" title="Puts the end of it into your message" @click="tell(text, ended)">Tell the agent</button>
      </template>
    </RunningApp>
    <div v-else class="preview__idle">
      <AppSegments v-model="side" compact class="preview__side" label="Which files the app runs from" :options="SIDES" />
      <p>{{ side === 'with' ? 'The app runs from the working copy of this task, with everything the agent has changed.' : `The app runs from your own ${repositories.length > 1 ? 'folders' : 'folder'}, as ${repositories.length > 1 ? 'they are' : 'it is'} now.` }}</p>
      <ProgramCommands :programs="side === 'with' ? programs : programs.map((p) => ({ ...p, prepare: '' }))" />
      <div class="preview__actions">
        <button type="button" class="btn" :disabled="starting.busy() || (side === 'with' && !hasWork(task))" @click="starting.run()">Start</button>
        <button type="button" class="btn quiet" @click="changing = true">Change…</button>
      </div>
    </div>
  </template>
  <OpenSection v-if="takesMessages(task)" title="Message"><ReplyForm ref="form" :task="task" @goto="emit('goto', $event)" /></OpenSection>
</template>

<style scoped>
.preview__side {
  align-self: flex-start;
}
.preview__idle {
  display: flex;
  flex-direction: column;
  gap: 12px;
  max-width: 620px;
}
.preview__idle > p {
  margin: 0;
  color: var(--ink-2);
  font-size: var(--fs-base);
  line-height: 1.5;
}
.preview__actions {
  display: flex;
  align-items: center;
  gap: 6px;
}
</style>
