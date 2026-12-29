<script setup lang="ts">
// The settings of a board that a team shares, as rows of a card: its name, its owner, who
// sees it, and taking it down.
import { computed, ref, watch } from 'vue';
import type { Workspace } from '../api/types';
import { useAction } from '../ui/action';
import AppSelect from '../ui/AppSelect.vue';
import { useDialogStore } from '../ui/dialog';
import PersonMark from '../ui/PersonMark.vue';
import { shortRepository, titleOf, type TeamBoard } from './board';
import { hasLeft, may } from './rights';

const props = defineProps<{ board: TeamBoard }>();
/** The board was taken down. The workspace is the one that has shown it, on its computer. */
const emit = defineEmits<{ down: [workspace: Workspace | null] }>();
const dialog = useDialogStore();

const view = computed(() => props.board.view);
const owner = computed(() => titleOf(view.value, view.value.board.owner));
const decides = computed(() => may(view.value, 'board'));
/** Its owner has left, and anybody can become the next one. */
const isFree = computed(() => hasLeft(view.value, view.value.board.owner));
const see = computed(() => view.value.people.filter((p) => p.sees));
const repositories = computed(() => view.value.board.repositories.map(shortRepository).join(' and '));

const name = ref('');
watch(() => view.value.board.name, (now) => { name.value = now; }, { immediate: true });
const changing = useAction((change: { name?: string; owner?: string }) => props.board.ask.change(change), {
  failed: 'The board was not changed.', key: (change) => Object.keys(change)[0],
});
function rename() {
  const wanted = name.value.trim();
  if (wanted && wanted !== view.value.board.name) void changing.run({ name: wanted });
}
async function handOn(to: string) {
  if (to === view.value.board.owner) return;
  const sure = await dialog.confirm({
    title: `Transfer the board to ${titleOf(view.value, to)}?`, message: 'They can then rename and delete it, and you no longer can.', confirmLabel: 'Transfer board',
  });
  if (sure) await changing.run({ owner: to });
}

const taking = useAction(async () => { emit('down', await props.board.ask.takeDown()); }, { failed: 'The board was not deleted.' });
async function takeDown() {
  const sure = await dialog.confirm({
    title: `Delete ${view.value.board.name}?`,
    message: 'The board, its unassigned tasks and all messages are deleted for everyone. Assigned tasks stay on the computer of their assignee.',
    confirmLabel: 'Delete board', danger: true,
  });
  if (sure) await taking.run();
}
</script>

<template>
  <label class="row">
    <span class="row-main"><span class="row-title">Board name</span></span>
    <span class="row-end board-rows__field">
      <input v-if="decides" v-model="name" class="field" type="text" autocomplete="off" :disabled="changing.busy('name')" @change="rename" @keydown.enter.prevent="rename">
      <template v-else>{{ view.board.name }}</template>
    </span>
  </label>
  <div class="row">
    <span class="row-main">
      <span class="row-title">Board owner</span>
      <span class="row-help">{{ isFree ? `${owner} left the organization. Any member can take over.` : 'Can rename and delete the board.' }}</span>
    </span>
    <span class="row-end">
      <AppSelect
        v-if="decides" :model-value="view.board.owner" :options="see.map((p) => ({ value: p.id, label: titleOf(view, p.id) }))"
        aria-label="Board owner" small @update:model-value="handOn"
      />
      <button v-else-if="isFree" type="button" class="btn ghost" :disabled="changing.busy('owner')" @click="changing.run({ owner: view.you })">Take over</button>
      <template v-else>{{ owner }}</template>
    </span>
  </div>
  <div class="row">
    <span class="row-main">
      <span class="row-title">Access</span>
      <span class="row-help">Members who can read {{ repositories }} on a connected computer.</span>
      <ul class="board-rows__people">
        <li v-for="p in see" :key="p.id"><PersonMark :name="p.name" :picture="p.picture" :size="18" /> {{ titleOf(view, p.id) }}</li>
      </ul>
    </span>
  </div>
  <div v-if="decides" class="row">
    <span class="row-main">
      <span class="row-title">Delete board</span>
      <span class="row-help">Deleted for everyone. Members keep the tasks assigned to them.</span>
    </span>
    <span class="row-end"><button type="button" class="btn ghost danger" :disabled="taking.busy()" @click="takeDown">Delete…</button></span>
  </div>
</template>

<style scoped>
.board-rows__field {
  width: min(320px, 60%);
  justify-content: flex-end;
}
.board-rows__people {
  display: flex;
  flex-wrap: wrap;
  gap: 4px 14px;
  margin: 6px 0 0;
  padding: 0;
  list-style: none;
}
.board-rows__people > li {
  display: flex;
  align-items: center;
  gap: 6px;
}
</style>
