<script setup lang="ts">
// What runs by itself at the moments of a task: a list for all repositories of a workspace, and
// one of its own for each that is different. A press on a hook opens it below its row.
import { computed, nextTick, ref, watch } from 'vue';
import type { Workspace } from '../api/types';
import type { Hook, HookMoment } from '../api/types.gen';
import { HOOK_MOMENT } from '../lib/labels';
import { folderNames } from '../lib/paths';
import { useAction } from '../ui/action';
import AppIcon from '../ui/AppIcon.vue';
import AppSelect from '../ui/AppSelect.vue';
import HookForm from './HookForm.vue';
import { labelOf, ownList, withList, withoutList, type HooksPatch } from './hooks';

const props = defineProps<{ workspace: Workspace; save: (patch: HooksPatch) => Promise<unknown> }>();

const MOMENTS = Object.keys(HOOK_MOMENT) as HookMoment[];
/** The repository whose lists are shown, or empty for those of the workspace. */
const folder = ref('');
/** The hook that is open, by its place in the list, which is behind the last one for a new one. */
const open = ref<{ moment: HookMoment; at: number } | null>(null);
watch([() => props.workspace.id, folder], () => { open.value = null; });
watch(() => [props.workspace.id, ...props.workspace.folders].join('\n'), () => { folder.value = ''; });

const places = computed(() => [
  { value: '', label: 'All repositories' },
  ...[...folderNames(props.workspace.folders)].map(([value, label]) => ({ value, label, hint: props.workspace.hooks_of[value] && 'Own hooks' })),
]);
const rows = computed(() => MOMENTS.map((moment) => {
  const own = folder.value ? ownList(props.workspace, folder.value, moment) : undefined;
  return { moment, own, follows: !!folder.value && !own, list: own ?? props.workspace.hooks[moment] ?? [] };
}));
type Row = typeof rows.value[number];

let opener: HTMLElement | null = null;
function toggle(event: Event, moment: HookMoment, at: number) {
  opener = event.currentTarget as HTMLElement;
  open.value = open.value?.moment === moment && open.value.at === at ? null : { moment, at };
}
async function close() {
  open.value = null;
  await nextTick();
  if (opener?.isConnected) opener.focus();
}

const saveList = (row: Row, list: Hook[]) => props.save(withList(props.workspace, folder.value, row.moment, list));
const replaced = (row: Row, at: number, ...by: Hook[]) => [...row.list.slice(0, at), ...by, ...row.list.slice(at + 1)];
const resetting = useAction(async (moment: HookMoment) => {
  await props.save(withoutList(props.workspace, folder.value, moment));
  open.value = null; // what is open is a hook of the list that has gone
}, { failed: 'The change was not saved.' });
</script>

<template>
  <div class="card">
    <div class="rows">
      <div v-if="workspace.folders.length > 1" class="row">
        <span class="row-main"><span class="row-title">Repository</span></span>
        <span class="row-end"><AppSelect v-model="folder" aria-label="Repository" :options="places" /></span>
      </div>
      <div v-for="row in rows" :key="row.moment" class="row hooks-row" role="group" :aria-label="HOOK_MOMENT[row.moment]">
        <span class="row-title hooks-row__name">{{ HOOK_MOMENT[row.moment] }}</span>
        <div class="hooks-row__list">
          <button
            v-for="(hook, at) in row.list" :key="at" type="button" class="hook" :class="{ 'hook--follows': row.follows, 'mono': !hook.name }" :title="hook.run"
            :aria-expanded="open?.moment === row.moment && open.at === at" @click="toggle($event, row.moment, at)"
          >{{ labelOf(hook) }}</button>
          <span v-if="row.own && !row.list.length" class="hooks-row__none">None</span>
          <button v-if="row.own" type="button" class="btn quiet" :disabled="resetting.busy()" @click="resetting.run(row.moment)">Reset</button>
        </div>
        <button type="button" class="icon-btn sm" aria-label="Add hook" title="Add hook" :aria-expanded="open?.moment === row.moment && open.at === row.list.length" @click="toggle($event, row.moment, row.list.length)"><AppIcon name="add" :size="14" /></button>
        <HookForm
          v-if="open?.moment === row.moment" :key="open.at" class="hooks-row__form" :hook="row.list[open.at]"
          :save="(hook) => saveList(row, replaced(row, open!.at, hook))" :remove="() => saveList(row, replaced(row, open!.at))" @close="close"
        />
      </div>
    </div>
  </div>
</template>

<style scoped>
.hooks-row {
  flex-wrap: wrap;
  row-gap: 6px;
}
.hooks-row__name {
  flex: 1 0 auto;
}
.hooks-row__list {
  display: flex;
  flex: 0 1 auto;
  flex-wrap: wrap;
  align-items: center;
  justify-content: flex-end;
  gap: 6px;
  min-width: 0;
  max-width: calc(100% - 180px);
}
.hooks-row__none {
  color: var(--ink-3);
}
.hooks-row__form {
  flex: 1 1 100%;
  padding-top: 6px;
}
.hook {
  max-width: 100%;
  height: 24px;
  padding: 0 8px;
  overflow: hidden;
  border: 1px solid var(--rule-2);
  border-radius: var(--r-sm);
  background: var(--bg-card);
  font-size: var(--fs-sm);
  text-overflow: ellipsis;
  white-space: nowrap;
  transition: background-color var(--dur-hover);
}
.hook.mono {
  font-family: var(--font-mono);
}
.hook:hover,
.hook[aria-expanded='true'] {
  background: var(--bg-active);
}
.hook--follows {
  color: var(--ink-3);
}
@media (max-width: 480px) {
  .hooks-row__list {
    flex: 1 1 100%;
    order: 1;
    justify-content: flex-start;
    max-width: 100%;
  }
  .hooks-row__list:empty {
    display: none;
  }
  .hooks-row__form {
    order: 2;
  }
  .hook {
    height: 32px;
  }
}
</style>
