<script setup lang="ts">
// What others say about a task, of an organization to which it is shown or of a team that
// shares its board, and what the person answers. They pass on what the agent should know.
import { computed } from 'vue';
import type { Task } from '../../api/types';
import { call } from '../../stores/call';
import { here } from '../../stores/openWorkspace';
import { takesMessages } from '../messages';
import { passedOn, useFresh, type Said } from '../remarks';
import RemarkThread from '../RemarkThread.vue';
import OpenSection from './OpenSection.vue';
import { useReplyStore } from './reply';

const props = defineProps<{ task: Task }>();
/** A message is in the field for the agent. */
const emit = defineEmits<{ pass: [] }>();

const at = { within: here(), id: props.task.id };
const remarks = computed(() => props.task.remarks ?? []);

// They are read from the moment on that the person can see them, and still marked as new.
const fresh = useFresh(() => remarks.value.filter((r) => r.unread).map((r) => r.id), () => {
  call('POST /tasks/{id}/remarks/read', at).catch(() => { /* They stay unread, and are said to be read when the task is opened again. */ });
});

const nameOf = (r: { person?: string; name?: string }) => (r.person ? r.name || 'Somebody' : 'You');
const said = computed<Said[]>(() => remarks.value.map((r) => ({ id: r.id, name: nameOf(r), text: r.text, sent: r.sent, fresh: fresh.value.has(r.id) })));
const ofOthers = computed(() => new Set(remarks.value.filter((r) => r.person).map((r) => r.id)));

const words = computed(() => (props.task.shared
  ? { label: 'Message to the team', placeholder: 'Write to the others about this task', readers: 'Everybody who sees this board reads it. The agent does not.', opener: 'Write to the team' }
  : { label: 'Answer to the others', placeholder: 'Answer', readers: 'Everybody in your organization sees it. The agent does not.' }));

const replies = useReplyStore();
function pass(s: Said) {
  const { id } = props.task;
  replies.write(id, [replies.of(id).text.trim(), passedOn(s)].filter(Boolean).join('\n\n'));
  emit('pass');
}
</script>

<template>
  <OpenSection :title="task.shared ? 'Team' : 'What others say'">
    <RemarkThread
      v-bind="words" :task="task.id" :said="said" :send="(text) => call('POST /tasks/{id}/remarks', { ...at, body: { text } })"
    >
      <template #default="{ of }">
        <button
          v-if="ofOthers.has(of.id) && takesMessages(task)" type="button" class="btn quiet task-remarks__pass"
          title="Puts it into your next message to the agent" @click="pass(of)"
        >Pass on to the agent</button>
      </template>
    </RemarkThread>
  </OpenSection>
</template>

<style scoped>
.task-remarks__pass {
  margin-left: -8px;
}
</style>
