<script setup lang="ts">
// A task of a member: what is known of it, and what people say about it. Whoever writes
// here writes to the person, and not to the agent.
import { computed } from 'vue';
import type { TeamPerson } from '../api/types';
import { COLUMN_OF, SINCE } from '../board/columns';
import { t } from '../i18n';
import { ago, dateTime } from '../lib/format';
import { TASK_STATUS } from '../lib/labels';
import { useNow } from '../lib/useNow';
import { useFresh, type Said } from '../task/remarks';
import RemarkThread from '../task/RemarkThread.vue';
import AppDialog from '../ui/AppDialog.vue';
import PersonMark from '../ui/PersonMark.vue';
import { useProfileStore } from './profile';
import { pullName } from '../team/board';
import { useSeenRemarksStore } from '../team/seen';
import { isMine, needs, titleOf, type ShownTask } from './shownTask';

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
const keyOf = (r: { person?: string; sent: string }) => `${r.person ?? ''} ${r.sent}`;
const remarks = computed(() => props.shown?.task.remarks ?? []);
const fresh = useFresh(
  () => remarks.value.filter((r) => !isMine(r, props.shown!, me.value) && seen.isNew(props.id, r.sent)).map(keyOf),
  () => seen.see(props.id, remarks.value.at(-1)?.sent),
);

const said = computed<Said[]>(() => {
  const { shown, people } = props;
  return remarks.value.map((r) => {
    const by = r.person ? people.get(r.person) : shown!.person;
    const name = by?.name ?? (r.name || t('Someone'));
    return { id: keyOf(r), name: isMine(r, shown!, me.value) ? t('You') : name, portrait: name, picture: by?.picture, text: r.text, sent: r.sent, fresh: fresh.value.has(keyOf(r)) };
  });
});
const readers = computed(() => {
  if (own.value) return t('Visible to everyone in {0}, not to your agent.', props.organization);
  return t('Visible to everyone in {0}. The agent sees it only if {1} forwards it.', props.organization, props.shown!.person.name);
});
const send = (text: string) => profile.ask('POST /api/o/{org}/board/remarks', { org: props.org, body: { workspace: props.shown!.workspace.id, task: props.id, text } });
</script>

<template>
  <AppDialog open :title="shown ? titleOf(shown.task) : t('Task')" size="wide" @close="emit('close')">
    <template v-if="shown && status" #above-title>
      <div class="team-task__state">
        <span class="state" :class="`state-${status.tone}`">{{ status.label }}</span>
        <span v-if="needs(shown, me)" class="team-task__needs">{{ needs(shown, me) }}</span>
        <time :title="dateTime(shown.task.since, now)">{{ SINCE[COLUMN_OF[shown.task.status]] }} {{ ago(shown.task.since, now) }}</time>
      </div>
    </template>
    <div v-if="shown" class="team-task">
      <dl class="team-task__facts">
        <div><dt>Assignee</dt><dd><PersonMark :name="shown.person.name" :picture="shown.person.picture" :size="16" /> {{ own ? t('You') : shown.person.name }}</dd></div>
        <div><dt>Workspace</dt><dd>{{ shown.workspace.name }}</dd></div>
        <div v-if="shown.task.pulls.length">
          <dt>{{ shown.task.pulls.length === 1 ? t('Pull request') : t('Pull requests') }}</dt>
          <dd><a v-for="address in shown.task.pulls" :key="address" class="link" :href="address" target="_blank" rel="noopener noreferrer" :title="address">{{ pullName(address) }}</a></dd>
        </div>
      </dl>
      <RemarkThread
        :task="id" :said="said" :readers="readers" :send="send"
        :label="own ? t('Reply to the team') : t('Message to {0}', shown.person.name)" :placeholder="own ? t('Reply') : t('Message {0}', shown.person.name)"
      />
    </div>
    <p v-else class="team-task__gone">This task is not available while its computer is offline.</p>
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
