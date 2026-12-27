<script setup lang="ts">
// A task on the board of a team that this computer does not work on: what is to be done,
// who has to do with it, and what was said and done about it.
import { computed, ref } from 'vue';
import { RouterLink } from 'vue-router';
import type { BoardTaskDetail } from '../api/types';
import { COLUMN_OF, SINCE } from '../board/columns';
import { orderTags } from '../board/tagBadge';
import { ago, dateTime } from '../lib/format';
import { TASK_STATUS } from '../lib/labels';
import { useNow } from '../lib/useNow';
import OpenSection from '../task/open/OpenSection.vue';
import { useFresh } from '../task/remarks';
import RemarkThread from '../task/RemarkThread.vue';
import AppDialog from '../ui/AppDialog.vue';
import AppMenu from '../ui/AppMenu.vue';
import FileList from '../ui/FileList.vue';
import LoadState from '../ui/LoadState.vue';
import MarkdownText from '../ui/MarkdownText.vue';
import PersonMark from '../ui/PersonMark.vue';
import { useResource } from '../ui/resource';
import { fileOn, nameOf, needsOf, personOf, pullName, titleOf, type TeamBoard } from './board';
import EditTeamTask from './EditTeamTask.vue';
import { othersOf } from './form';
import { historyOf } from './history';
import { useSeenRemarksStore } from './seen';
import { stepsOf, TEAM_STEPS, useTeamSteps, type SentStep } from './steps';

const props = defineProps<{ board: TeamBoard; id: string }>();
const emit = defineEmits<{ close: [] }>();

const now = useNow();
const seen = useSeenRemarksStore();
const steps = useTeamSteps(() => props.board);

const view = computed(() => props.board.view);
const card = computed(() => view.value.tasks.find((t) => t.id === props.id));
const detail = useResource((signal) => props.board.ask<BoardTaskDetail>('GET', `/tasks/${props.id}`, undefined, signal), { reloadOn: [() => JSON.stringify(card.value)] });
// One that has left the board after some days can still be read.
const task = computed(() => card.value ?? detail.data.value);

const status = computed(() => task.value && TASK_STATUS[task.value.status]);
const people = computed(() => [
  { what: 'Who does it', id: task.value?.owner ?? '' },
  { what: 'Wrote it', id: task.value?.reporter ?? '' },
  ...(task.value?.asked ? [{ what: 'Was asked', id: task.value.asked }] : []),
]);
const project = computed(() => (props.board.projects.length > 1 && task.value ? props.board.projects.find((p) => p.id === task.value!.project)?.name : undefined));
const waits = computed(() => (card.value ? needsOf(view.value, card.value) : []));

const offered = computed(() => (card.value ? stepsOf(view.value, card.value) : []));
/** Whom the person can leave it to. */
const others = computed(() => othersOf(view.value).map(({ value, ...of }) => ({ id: value, ...of })));
const PLAIN: SentStep[] = ['withdraw', 'call-off', 'decline', 'take-away', 'take'];
const plain = computed(() => PLAIN.filter((s) => offered.value.includes(s)));
async function run(step: SentStep, to?: string) {
  if (card.value && await steps.run(card.value, step, to) && step === 'withdraw') emit('close');
}
const editing = ref(false);

const entries = computed(() => detail.data.value?.entries ?? []);
const messages = computed(() => entries.value.filter((e) => e.what === 'said'));
const fresh = useFresh(
  () => messages.value.filter((e) => e.person !== view.value.you && seen.isNew(props.id, e.at)).map((e) => e.id),
  () => seen.see(props.id, messages.value.at(-1)?.at),
);
const said = computed(() => historyOf({ entries: entries.value }, view.value, (e) => fresh.value.has(e.id)));
const readers = computed(() => `Everybody who sees this board reads it.${task.value?.owner ? ` The agent does not, unless ${nameOf(view.value, task.value.owner)} passes it on.` : ''}`);
const send = (text: string) => props.board.ask('POST', `/tasks/${props.id}/messages`, { text });
</script>

<template>
  <AppDialog open :title="task?.title ?? 'A task'" size="wide" @close="emit('close')">
    <template v-if="task && status" #above-title>
      <div class="team-task__state">
        <span class="state" :class="`state-${status.tone}`">{{ status.label }}</span>
        <span v-if="task.needs_person">Needs {{ nameOf(view, task.owner) }}</span>
        <time :title="dateTime(task.since, now)">{{ SINCE[COLUMN_OF[task.status]] }} {{ ago(task.since, now) }}</time>
      </div>
    </template>
    <LoadState v-slot="{ value }" :of="detail" failed="The task could not be loaded.">
      <div class="team-task">
        <dl class="team-task__facts">
          <div v-for="p in people" :key="p.what">
            <dt>{{ p.what }}</dt>
            <dd v-if="p.id"><PersonMark :name="personOf(view, p.id)?.name ?? '?'" :picture="personOf(view, p.id)?.picture" :size="16" /> {{ titleOf(view, p.id) }}</dd>
            <dd v-else>Nobody yet</dd>
          </div>
          <div v-if="project"><dt>Project</dt><dd>{{ project }}</dd></div>
          <div v-if="waits.length"><dt>Waits for</dt><dd><RouterLink v-for="t in waits" :key="t.id" class="link" :to="board.link(t.id)">{{ t.title }}</RouterLink></dd></div>
          <div v-if="value.pulls.length">
            <dt>{{ value.pulls.length === 1 ? 'Pull request' : 'Pull requests' }}</dt>
            <dd><a v-for="address in value.pulls" :key="address" class="link" :href="address" target="_blank" rel="noopener noreferrer" :title="address">{{ pullName(address) }}</a></dd>
          </div>
          <div v-if="value.tags.length"><dt>Tags</dt><dd>{{ orderTags(value.tags).map((t) => t.label).join(', ') }}</dd></div>
          <div v-for="w in value.has_work ? value.work : []" :key="w.repository">
            <dt>Begun in {{ w.repository.split('/').at(-1) }}</dt><dd :title="w.commit">{{ w.branch }}</dd>
          </div>
        </dl>
        <OpenSection title="What is to be done">
          <div class="card team-task__text"><MarkdownText :text="value.wrote.text" /></div>
          <FileList label="Files that came with the text" :files="value.wrote.files.map((f) => fileOn(board, f))" />
        </OpenSection>
        <OpenSection v-if="value.wrote.criteria" title="What a test should check">
          <div class="card team-task__text"><MarkdownText :text="value.wrote.criteria" /></div>
        </OpenSection>
        <OpenSection title="What happened">
          <RemarkThread :task="id" :said="said" :readers="readers" :send="send" label="Message to the team" placeholder="Write to the others about this task" />
        </OpenSection>
      </div>
    </LoadState>
    <template v-if="card && offered.length" #foot>
      <button v-if="offered.includes('edit')" type="button" class="btn ghost team-task__first" :disabled="!detail.data.value" @click="editing = true">{{ TEAM_STEPS.edit.label }}</button>
      <AppMenu v-if="offered.includes('ask')" :items="others" label="Whom to ask" button-class="btn ghost" :disabled="steps.busy(card)" @select="run('ask', $event)">{{ TEAM_STEPS.ask.label }}</AppMenu>
      <AppMenu
        v-if="offered.includes('give-back')" :items="[{ id: '', label: 'Whoever wants it' }, ...others]" label="Who goes on with it" button-class="btn ghost" :disabled="steps.busy(card)"
        @select="run('give-back', $event || undefined)"
      >{{ TEAM_STEPS['give-back'].label }}…</AppMenu>
      <button
        v-for="step in plain" :key="step" type="button" class="btn" :class="[step === 'take' ? '' : 'ghost', { danger: TEAM_STEPS[step].danger }]"
        :title="TEAM_STEPS[step].title" :disabled="steps.busy(card)" @click="run(step)"
      >{{ TEAM_STEPS[step].label }}</button>
    </template>
  </AppDialog>
  <EditTeamTask v-if="editing && detail.data.value" :board="board" :task="detail.data.value" @close="editing = false" />
</template>

<style scoped>
.team-task__state {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 4px 10px;
  margin-bottom: 6px;
  font-size: var(--fs-sm);
  color: var(--ink-3);
}
.team-task {
  display: flex;
  flex-direction: column;
  gap: 18px;
}
.team-task__facts {
  display: flex;
  flex-wrap: wrap;
  gap: 8px 28px;
  margin: 0;
}
.team-task__facts > div {
  min-width: 0;
}
.team-task__facts dt {
  font-size: var(--fs-sm);
  color: var(--ink-3);
}
.team-task__facts dd {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 2px 6px;
  margin: 2px 0 0;
  overflow-wrap: anywhere;
}
.team-task__text {
  padding: 12px 16px;
}
.team-task__first {
  margin-right: auto;
}
</style>
