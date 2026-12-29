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
    title: `Give the board to ${titleOf(view.value, to)}?`, message: 'They decide about its name and about taking it down from then on, and you do not any more.', confirmLabel: 'Give the board',
  });
  if (sure) await changing.run({ owner: to });
}

const taking = useAction(async () => { emit('down', await props.board.ask.takeDown()); }, { failed: 'The board was not taken down.' });
async function takeDown() {
  const sure = await dialog.confirm({
    title: `Take ${view.value.board.name} down?`,
    message: 'The board is gone for everybody, with all tasks that nobody works on and all that was said. Tasks that somebody works on stay on their computer.',
    confirmLabel: 'Take it down', danger: true,
  });
  if (sure) await taking.run();
}
</script>

<template>
  <label class="row">
    <span class="row-main"><span class="row-title">Name of the board</span></span>
    <span class="row-end board-rows__field">
      <input v-if="decides" v-model="name" class="field" type="text" autocomplete="off" :disabled="changing.busy('name')" @change="rename" @keydown.enter.prevent="rename">
      <template v-else>{{ view.board.name }}</template>
    </span>
  </label>
  <div class="row">
    <span class="row-main">
      <span class="row-title">Owner of the board</span>
      <span class="row-help">{{ isFree ? `${owner} has left. Anybody can take the board over.` : 'Decides about its name and about taking it down.' }}</span>
    </span>
    <span class="row-end">
      <AppSelect
        v-if="decides" :model-value="view.board.owner" :options="see.map((p) => ({ value: p.id, label: titleOf(view, p.id) }))"
        aria-label="Owner of the board" small @update:model-value="handOn"
      />
      <button v-else-if="isFree" type="button" class="btn ghost" :disabled="changing.busy('owner')" @click="changing.run({ owner: view.you })">Take it over</button>
      <template v-else>{{ owner }}</template>
    </span>
  </div>
  <div class="row">
    <span class="row-main">
      <span class="row-title">Who sees it</span>
      <span class="row-help">Members who can read {{ repositories }}, once their computer has shown it.</span>
      <ul class="board-rows__people">
        <li v-for="p in see" :key="p.id"><PersonMark :name="p.name" :picture="p.picture" :size="18" /> {{ titleOf(view, p.id) }}</li>
      </ul>
    </span>
  </div>
  <div v-if="decides" class="row">
    <span class="row-main">
      <span class="row-title">Take it down</span>
      <span class="row-help">The team does not share the board any more. Each member keeps what they work on.</span>
    </span>
    <span class="row-end"><button type="button" class="btn ghost danger" :disabled="taking.busy()" @click="takeDown">Take it down…</button></span>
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
