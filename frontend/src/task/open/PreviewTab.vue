<script setup lang="ts">
// The app of the task, run from its working copy: to try it before the work is accepted,
// beside the same app without the change.
import { computed, ref } from 'vue';
import type { Task, TaskEvent } from '../../api/types';
import type { AppProgram, FoundHook } from '../../api/types.gen';
import { withFound } from '../../hooks/hooks';
import { t } from '../../i18n';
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
import { useReplyStore } from './reply';

const props = defineProps<{ task: Task; events: TaskEvent[] }>();
/** A message is in the field for the agent. */
const emit = defineEmits<{ write: [] }>();

const previews = usePreviews();
const workspace = useOpenWorkspaceStore();
const workspaces = useWorkspacesStore();
const replies = useReplyStore();

const programs = computed(() => workspace.state?.workspace.programs ?? []);
const side = ref<'with' | 'without'>('with');
const SIDES = [{ value: 'without', label: t('Before') }, { value: 'with', label: t('After') }] as const;
const of = computed(() => (side.value === 'with' ? props.task.id : FOLDER));
const preview = computed(() => previews.of(of.value));
const repositories = computed(() => Object.keys(props.task.worktree_paths ?? {}));

const changing = ref(false);
const keep = (list: AppProgram[]) => workspaces.update(workspace.id, { programs: list });
async function take(list: AppProgram[], hooks: FoundHook[]) {
  await workspaces.update(workspace.id, { programs: list, ...(hooks.length && withFound(workspace.state!.workspace, hooks)) });
  await previews.start(props.task.id);
}
const starting = useAction(() => previews.start(of.value), { failed: t('The app was not started.') });

// A development server sees changed files by itself, and others do not.
const changed = computed(() => (side.value === 'with' && preview.value && runEnd(props.events) > instant(preview.value.started_at)
  ? t('The agent changed files after the app started.') : ''));

/** Puts the end of the output into the field, where the person can say more. */
function tell(output: string, ended: boolean) {
  replies.add(props.task.id, [`I ran the app with your changes. ${ended ? 'It exited with' : 'It prints'} this output:`, quoted(endOf(output))].join('\n\n'));
  emit('write');
}
</script>

<template>
  <ProgramOffer v-if="!programs.length && !preview" :take="take" />
  <ProgramForm v-else-if="changing" :programs="programs" :folders="workspace.folders" verb="Save" :save="keep" @close="changing = false" />
  <template v-else>
    <RunningApp v-if="preview" :key="of" :preview="preview" :changed="changed" @change="changing = true">
      <AppSegments v-model="side" compact label="Version" :options="SIDES" />
      <template #output="{ text, ended }">
        <button v-if="side === 'with' && takesMessages(task)" type="button" class="btn quiet lead" title="Add to message" @click="tell(text, ended)">Quote</button>
      </template>
    </RunningApp>
    <div v-else class="preview__idle">
      <AppSegments v-model="side" compact class="preview__side" label="Version" :options="SIDES" />
      <p v-if="side === 'without'">{{ repositories.length > 1 ? t('Runs in your own folders') : t('Runs in your own folder') }}</p>
      <ProgramCommands :programs="programs" />
      <div class="preview__actions">
        <button type="button" class="btn ghost" :disabled="starting.busy() || (side === 'with' && !hasWork(task))" @click="starting.run()">Start</button>
        <button type="button" class="btn quiet" @click="changing = true">Edit…</button>
      </div>
    </div>
  </template>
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
