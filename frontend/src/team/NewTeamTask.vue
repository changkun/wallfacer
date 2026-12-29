<script setup lang="ts">
// Writes a task for the board of a team, on the page of its server. Closing keeps what was
// written for the next time.
import { computed, ref } from 'vue';
import { PHONE, useMedia } from '../lib/useSize';
import { useAction } from '../ui/action';
import AppDialog from '../ui/AppDialog.vue';
import SendButton from '../ui/SendButton.vue';
import { hint } from '../ui/shortcuts';
import type { TeamBoard } from './board';
import { useTeamDraftStore, writeTask } from './form';
import TeamTaskFields from './TeamTaskFields.vue';
import WhoField from './WhoField.vue';

const props = defineProps<{ board: TeamBoard; open: boolean }>();
const emit = defineEmits<{ close: [] }>();

const phone = useMedia(PHONE);
const drafts = useTeamDraftStore();
const draft = computed(() => drafts.of(props.board.view.board.id));
const fields = ref<InstanceType<typeof TeamTaskFields> | null>(null);
const problem = computed(() => fields.value?.problem ?? '');

const adding = useAction(async () => {
  await writeTask(props.board, draft.value.text, draft.value.who);
  drafts.clear(props.board.view.board.id);
}, { failed: 'The task was not added.', inline: true });
async function add() {
  if (!problem.value && await adding.run()) emit('close');
}
</script>

<template>
  <AppDialog :open="open" title="New task" size="wide" sheet :initial-focus="() => fields?.element()" @close="emit('close')">
    <TeamTaskFields ref="fields" v-model="draft.text" :board="board" at-foot @submit="add">
      <template #who><WhoField v-model="draft.who" :board="board" /></template>
      <template #error><p class="new-team-task__error" role="alert">{{ adding.error.value }}</p></template>
      <template #send><SendButton label="Add task" :busy="adding.busy()" :disabled="!!problem" :title="problem" @click="add" /></template>
    </TeamTaskFields>
    <template v-if="!phone" #foot>
      <p class="new-team-task__error" role="alert">{{ adding.error.value }}</p>
      <button type="button" class="btn" :disabled="!!problem || adding.busy()" :title="problem || hint('submit')" @click="add">{{ adding.busy() ? 'Adding…' : 'Add task' }}</button>
    </template>
  </AppDialog>
</template>

<style scoped>
.new-team-task__error {
  flex: 1;
  margin: 0;
  color: var(--err-ink);
}
</style>
