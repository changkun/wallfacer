<script setup lang="ts">
// What the members of an organization say about a task that is shown to them, and what
// the person answers. They pass on what the agent should know.
import { computed, onMounted, onScopeDispose, ref, watch } from 'vue';
import { api } from '../../api/client';
import type { Task } from '../../api/types';
import { inWorkspace } from '../../stores/openWorkspace';
import { takesMessages } from '../messages';
import { passedOn, type Said } from '../remarks';
import RemarkThread from '../RemarkThread.vue';
import OpenSection from './OpenSection.vue';
import { useReplyStore } from './reply';

const props = defineProps<{ task: Task }>();
/** A message is in the field for the agent. */
const emit = defineEmits<{ pass: [] }>();

const at = inWorkspace(`/tasks/${props.task.id}/remarks`);
const remarks = computed(() => props.task.remarks ?? []);

// They are read from the moment on that the person can see them, and still marked as new.
const fresh = ref(new Set<string>());
const unread = computed(() => remarks.value.filter((r) => r.unread).map((r) => r.id));
function see() {
  if (document.hidden || !unread.value.length) return;
  fresh.value = new Set([...fresh.value, ...unread.value]);
  api('POST', `${at}/read`).catch(() => { /* They stay unread, and are said to be read when the task is opened again. */ });
}
watch(() => unread.value.join(), see);
onMounted(() => { see(); document.addEventListener('visibilitychange', see); });
onScopeDispose(() => document.removeEventListener('visibilitychange', see));

const nameOf = (r: { person?: string; name?: string }) => (r.person ? r.name || 'Somebody' : 'You');
const said = computed<Said[]>(() => remarks.value.map((r) => ({ id: r.id, name: nameOf(r), text: r.text, sent: r.sent, fresh: fresh.value.has(r.id) })));
const ofOthers = computed(() => new Set(remarks.value.filter((r) => r.person).map((r) => r.id)));

const replies = useReplyStore();
function pass(s: Said) {
  const { id } = props.task;
  replies.write(id, [replies.of(id).text.trim(), passedOn(s)].filter(Boolean).join('\n\n'));
  emit('pass');
}
</script>

<template>
  <OpenSection title="What others say">
    <RemarkThread
      :task="task.id" :said="said" label="Answer to the others" placeholder="Answer"
      readers="Everybody in your organization sees it. The agent does not." :send="(text) => api('POST', at, { text })"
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
