<script setup lang="ts">
// A task of a member: what is known of it, and what people say about it. Whoever writes
// here writes to the person, and not to the agent.
import { computed, onMounted, onScopeDispose, ref, watch } from 'vue';
import type { TeamPerson } from '../api/types';
import { COLUMN_OF, SINCE } from '../board/columns';
import { ago, dateTime } from '../lib/format';
import { TASK_STATUS } from '../lib/labels';
import { useNow } from '../lib/useNow';
import type { Said } from '../task/remarks';
import RemarkThread from '../task/RemarkThread.vue';
import AppDialog from '../ui/AppDialog.vue';
import PersonMark from '../ui/PersonMark.vue';
import { useProfileStore } from './profile';
import { useSeenRemarksStore } from '../team/seen';
import { isMine, needs, pullName, titleOf, type ShownTask } from './shownTask';

const props = defineProps<{
  id: string;
  /** Undefined while nobody shows the task. */
  shown: ShownTask | undefined;
  org: string;
  organization: string;
  people: ReadonlyMap<string, TeamPerson>;
}>();
const emit = defineEmits<{ close: [] }>();

const now = useNow();
const profile = useProfileStore();
const seen = useSeenRemarksStore();
const me = computed(() => profile.me?.id);
const own = computed(() => props.shown?.person.id === me.value);
const status = computed(() => props.shown && TASK_STATUS[props.shown.task.status]);

// What was new when it was opened, or came since, is marked for as long as it is open.
const fresh = ref(new Set<string>());
const keyOf = (r: { person?: string; sent: string }) => `${r.person ?? ''} ${r.sent}`;
function see() {
  const { shown } = props;
  if (!shown || document.hidden) return;
  const unseen = seen.unseen(shown.task, (r) => isMine(r, shown, me.value));
  if (unseen.length) fresh.value = new Set([...fresh.value, ...unseen.map(keyOf)]);
  seen.see(shown.task);
}
watch(() => props.shown?.task.remarks.at(-1)?.sent, see);
onMounted(() => { see(); document.addEventListener('visibilitychange', see); });
onScopeDispose(() => document.removeEventListener('visibilitychange', see));

const said = computed<Said[]>(() => {
  const { shown, people } = props;
  return (shown?.task.remarks ?? []).map((r) => {
    const by = r.person ? people.get(r.person) : shown!.person;
    const name = by?.name ?? (r.name || 'Somebody');
    return { id: keyOf(r), name: isMine(r, shown!, me.value) ? 'You' : name, portrait: name, picture: by?.picture, text: r.text, sent: r.sent, fresh: fresh.value.has(keyOf(r)) };
  });
});
const readers = computed(() => {
  const everybody = `Everybody in ${props.organization} sees it.`;
  const { name } = props.shown!.person;
  return own.value ? `${everybody} Your agent does not.` : `${everybody} The agent does not, unless ${name} passes it on.`;
});
const send = (text: string) => profile.ask('POST', `/api/o/${props.org}/board/remarks`, { workspace: props.shown!.workspace.id, task: props.id, text });
</script>

<template>
  <AppDialog open :title="shown ? titleOf(shown.task) : 'A task'" size="wide" @close="emit('close')">
    <template v-if="shown && status" #above-title>
      <div class="team-task__state">
        <span class="pill" :class="`pill-${status.tone}`"><span class="pill-dot" />{{ status.label }}</span>
        <span v-if="needs(shown, me)" class="team-task__needs">{{ needs(shown, me) }}</span>
        <time :title="dateTime(shown.task.since, now)">{{ SINCE[COLUMN_OF[shown.task.status]] }} {{ ago(shown.task.since, now) }}</time>
      </div>
    </template>
    <div v-if="shown" class="team-task">
      <dl class="team-task__facts">
        <div><dt>Whose</dt><dd><PersonMark :name="shown.person.name" :picture="shown.person.picture" :size="16" /> {{ own ? 'Yours' : shown.person.name }}</dd></div>
        <div><dt>Workspace</dt><dd>{{ shown.workspace.name }}</dd></div>
        <div v-if="shown.task.pulls.length">
          <dt>{{ shown.task.pulls.length === 1 ? 'Pull request' : 'Pull requests' }}</dt>
          <dd><a v-for="address in shown.task.pulls" :key="address" class="link" :href="address" target="_blank" rel="noopener noreferrer" :title="address">{{ pullName(address) }}</a></dd>
        </div>
      </dl>
      <RemarkThread
        :task="id" :said="said" :readers="readers" :send="send"
        :label="own ? 'Answer to the others' : `Message to ${shown.person.name}`" :placeholder="own ? 'Answer' : `Write to ${shown.person.name} about this task`"
      />
    </div>
    <p v-else class="team-task__gone">Nobody shows this task at the moment. It is here while the computer that has it is connected.</p>
  </AppDialog>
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
.team-task__needs {
  color: var(--ink-2);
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
.team-task__facts dt {
  font-size: var(--fs-sm);
  color: var(--ink-3);
}
.team-task__facts dd {
  display: flex;
  align-items: center;
  gap: 6px;
  margin: 2px 0 0;
  overflow-wrap: anywhere;
}
.team-task__gone {
  margin: 0;
  color: var(--ink-3);
}
</style>
