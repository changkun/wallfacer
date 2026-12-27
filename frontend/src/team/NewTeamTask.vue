<script setup lang="ts">
// Writes a task for the board of a team, on the page of its server. Closing keeps what was
// written for the next time.
import { computed, ref } from 'vue';
import { useAction } from '../ui/action';
import AppDialog from '../ui/AppDialog.vue';
import { hint } from '../ui/shortcuts';
import type { TeamBoard } from './board';
import { problemOf, useTeamDraftStore, writeTask } from './form';
import TeamTaskFields from './TeamTaskFields.vue';
import WhoField from './WhoField.vue';

const props = defineProps<{ board: TeamBoard; open: boolean }>();
const emit = defineEmits<{ close: [] }>();

const drafts = useTeamDraftStore();
const draft = computed(() => drafts.of(props.board.view.board.id));
const problem = computed(() => problemOf(draft.value.text));
const fields = ref<InstanceType<typeof TeamTaskFields> | null>(null);

const adding = useAction(async () => {
  await writeTask(props.board, draft.value.text, draft.value.who);
  drafts.clear(props.board.view.board.id);
}, { failed: 'Nothing was added.', inline: true });
async function add() {
  if (!problem.value && await adding.run()) emit('close');
}
</script>

<template>
  <AppDialog :open="open" title="New task" size="wide" :initial-focus="() => fields?.element()" @close="emit('close')">
    <div class="new-team-task">
      <WhoField v-model="draft.who" :board="board" />
      <TeamTaskFields ref="fields" v-model="draft.text" :board="board" @submit="add" />
    </div>
    <template #foot>
      <p class="new-team-task__error" role="alert">{{ adding.error.value }}</p>
      <button type="button" class="btn ghost" @click="emit('close')">Close</button>
      <button type="button" class="btn" :disabled="!!problem || adding.busy()" :title="problem || hint('submit')" @click="add">{{ adding.busy() ? 'Adding…' : 'Add the task' }}</button>
    </template>
  </AppDialog>
</template>

<style scoped>
.new-team-task {
  display: flex;
  flex-direction: column;
  gap: 10px;
}
.new-team-task__error {
  flex: 1;
  margin: 0;
  color: var(--err-ink);
}
</style>
