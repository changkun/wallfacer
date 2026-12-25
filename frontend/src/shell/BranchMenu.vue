<script setup lang="ts">
// The branch a folder is on, and the list to switch to another one, create one
// or open the folder.
import { computed, ref, watch } from 'vue';
import { RouterLink } from 'vue-router';
import { api } from '../api/client';
import AppIcon from '../ui/AppIcon.vue';
import LoadState from '../ui/LoadState.vue';
import { useAction } from '../ui/action';
import { useLayer } from '../ui/layers';
import { usePlace } from '../ui/place';
import { useResource } from '../ui/resource';
import { isComposing } from '../ui/composing';
import { lineIn } from '../landing/line';
import { taskLink } from '../lib/links';
import { inWorkspace } from '../stores/openWorkspace';
import { useTaskStore } from '../stores/tasks';
import { taskName } from '../task/dependencies';
import StateDot from '../shipping/StateDot.vue';
import type { Fact } from '../shipping/facts';

const props = defineProps<{ folder: string; branch: string; label: string; /** What is wrong or unfinished on the branch that work lands on. */ state?: Fact }>();
const emit = defineEmits<{ changed: [] }>();

const tasks = useTaskStore();
const line = computed(() => lineIn(props.folder, tasks.tasks));
const open = ref(false);
const query = ref('');
const button = ref<HTMLElement | null>(null);
const panel = ref<HTMLElement | null>(null);
const field = ref<HTMLElement | null>(null);
const close = () => { open.value = false; };
const style = usePlace(button, panel, () => open.value);
useLayer(panel, () => open.value, { modal: false, anchor: button, close, initialFocus: () => field.value });

const branches = useResource(async (signal) => {
  if (!open.value) return [];
  const query = new URLSearchParams({ workspace: props.folder });
  const got = await api<{ branches: string[] | null }>('GET', inWorkspace(`/git/branches?${query}`), undefined, signal);
  return got.branches ?? [];
}, { reloadOn: [open] });
watch(open, () => { query.value = ''; });

const wanted = computed(() => query.value.trim());
const matching = computed(() =>
  (branches.data.value ?? []).filter((b) => b.toLowerCase().includes(wanted.value.toLowerCase())));
const isNew = computed(() => wanted.value !== '' && !branches.data.value?.includes(wanted.value));

const change = useAction(async (path: string, branch?: string) => {
  await api('POST', path, { workspace: props.folder, branch });
  close();
  emit('changed');
}, { failed: 'The branch was not changed.' });
const openFolder = useAction(async () => {
  await api('POST', inWorkspace('/git/open-folder'), { workspace: props.folder });
  close();
}, { failed: 'The folder was not opened.' });

function switchTo(branch: string) {
  if (branch === props.branch) close();
  else void change.run(inWorkspace('/git/checkout'), branch);
}
function onEnter(e: Event) {
  if (e instanceof KeyboardEvent && isComposing(e)) return;
  if (isNew.value) void change.run(inWorkspace('/git/create-branch'), wanted.value);
  else if (matching.value[0]) switchTo(matching.value[0]);
}
</script>

<template>
  <button
    ref="button" type="button" class="branch-button" :title="`${folder}\nBranch: ${branch}`"
    aria-haspopup="dialog" :aria-expanded="open" @click="open = !open"
  >
    <AppIcon name="branch" :size="12" /><span>{{ label }}</span>
    <StateDot v-if="state" :dot="state.dot" :label="state.text" />
  </button>
  <Teleport to="body">
    <div v-if="open" ref="panel" class="branch-panel pop" role="dialog" aria-label="Branches" :style="style">
      <input
        ref="field" v-model="query" class="field" type="text" placeholder="Find or name a branch" aria-label="Find or name a branch"
        autocomplete="off" spellcheck="false" @keydown.enter.prevent="onEnter"
      >
      <div class="branch-list">
        <LoadState :of="branches" failed="The branches could not be loaded.">
          <button
            v-for="b in matching" :key="b" type="button" class="branch-item" :aria-current="b === branch || undefined"
            :disabled="change.busy()" @click="switchTo(b)"
          >
            <AppIcon name="check" :size="14" :class="{ 'branch-unchecked': b !== branch }" /><span>{{ b }}</span>
          </button>
          <p v-if="!matching.length && !isNew">No branch of that name</p>
        </LoadState>
      </div>
      <button v-if="isNew" type="button" class="branch-item" :disabled="change.busy()" @click="onEnter">
        <AppIcon name="add" :size="14" /><span>Create the branch “{{ wanted }}”</span>
      </button>
      <section v-if="line.length" class="branch-line" aria-labelledby="branch-line">
        <h3 id="branch-line" class="eyebrow">Landing here</h3>
        <RouterLink v-for="{ task, text } in line" :key="task.id" class="branch-item" :to="taskLink(task.id)" @click="close">
          <span>{{ taskName(task) }}</span><small>{{ text }}</small>
        </RouterLink>
      </section>
      <button type="button" class="branch-item" :disabled="openFolder.busy()" @click="openFolder.run()">
        <AppIcon name="folder" :size="14" /><span>Open the folder</span>
      </button>
    </div>
  </Teleport>
</template>

<style scoped>
.branch-button {
  display: inline-flex;
  align-items: center;
  gap: 8px;
  flex: 1;
  min-width: 0;
  height: 24px;
  padding: 0 6px;
  border: none;
  border-radius: var(--r-sm);
  background: none;
  color: var(--ink-2);
  font: var(--fw-medium) var(--fs-sm) / 1 var(--font-sans);
  cursor: pointer;
}
.branch-button:hover {
  background: var(--bg-hover);
  color: var(--ink);
}
.branch-button > svg {
  /* As wide as the icons of the pages, so that the names stand in one line. */
  margin: 0 2px;
  color: var(--ink-3);
}
.branch-button > span:not([role='img']),
.branch-item > span {
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  /* A tight line cuts off the descenders. */
  line-height: 1.4;
  white-space: nowrap;
}
.branch-panel {
  z-index: var(--z-layer);
  gap: 4px;
  width: 280px;
  padding: 6px;
}
.branch-list {
  flex: 1;
  min-height: 40px;
  overflow-y: auto;
  overscroll-behavior-y: contain;
}
.branch-list p {
  margin: 0;
  padding: 8px;
  color: var(--ink-3);
}
.branch-item {
  display: flex;
  align-items: center;
  gap: 8px;
  flex: none;
  width: 100%;
  min-height: 30px;
  padding: 4px 8px;
  border: none;
  border-radius: var(--r-sm);
  background: none;
  color: var(--ink);
  font: inherit;
  text-align: left;
  cursor: pointer;
}
.branch-item:hover,
.branch-item:focus-visible {
  background: var(--bg-hover);
}
.branch-item > svg {
  color: var(--ink-3);
}
.branch-item[aria-current] > svg {
  color: var(--ink);
}
.branch-line {
  max-height: 160px;
  overflow-y: auto;
  overscroll-behavior-y: contain;
  border-top: 1px solid var(--rule);
}
.branch-line h3 {
  margin: 0;
  padding: 8px 8px 2px;
}
.branch-line .branch-item {
  text-decoration: none;
}
.branch-line small {
  flex: none;
  margin-left: auto;
  color: var(--ink-3);
  font-size: var(--fs-sm);
}
.branch-unchecked {
  visibility: hidden;
}
</style>
