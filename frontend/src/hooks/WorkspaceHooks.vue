<script setup lang="ts">
// What runs by itself at the moments of a task: a list for all repositories of a workspace, and
// one of its own for each that is different. A press on a hook opens it below its row. A repository
// can bring its hooks in a file, which are read here and changed there.
import { computed, nextTick, ref, watch } from 'vue';
import type { Workspace } from '../api/types';
import type { FoundHook, Hook, HookFile, HookMoment } from '../api/types.gen';
import { t } from '../i18n';
import { HOOK_MOMENT, REVIEW_METHOD } from '../lib/labels';
import { folderNames } from '../lib/paths';
import { call } from '../stores/call';
import { useAction } from '../ui/action';
import AppIcon from '../ui/AppIcon.vue';
import AppSelect from '../ui/AppSelect.vue';
import LoadState from '../ui/LoadState.vue';
import { useResource } from '../ui/resource';
import HookForm from './HookForm.vue';
import { fromFile, HOOK_FILE } from './hookFiles';
import { isInstruction, labelOf, listOf, missingIn, momentsOf, ownList, reviewIn, withFound, withList, withoutList, withReview, type HooksPatch } from './hooks';
import RepositoryHooks from './RepositoryHooks.vue';
import ReviewRow from './ReviewRow.vue';

const props = defineProps<{ workspace: Workspace; /** It is the one that this tab shows, whose repositories can be asked. */ asks: boolean; save: (patch: HooksPatch) => Promise<unknown> }>();

/** The repository whose file is open. */
const read = defineModel<string>('read', { default: '' });
/** The repository whose lists are shown, or empty for those of the workspace. */
const folder = ref('');
/** The hook that is open, by its place in the list, which is behind the last one for a new one. */
const open = ref<{ moment: HookMoment; at: number } | null>(null);
watch([() => props.workspace.id, folder], () => { open.value = null; });
watch(() => [props.workspace.id, ...props.workspace.folders].join('\n'), () => { folder.value = ''; });

const places = computed(() => [
  { value: '', label: t('All') },
  ...[...folderNames(props.workspace.folders)].map(([value, label]) => ({ value, label, hint: props.workspace.hooks_of[value] && t('Own hooks') })),
]);
// A failure is not shown: a suggestion is a help, and nothing is missing without it.
const found = useResource(async (signal) => (props.asks ? (await call('GET /hooks/proposals', { signal })).hooks : []), {
  reloadOn: [() => props.asks, () => props.workspace.folders.join('\n')],
});
const files = useResource<HookFile[]>(async (signal) => (props.asks ? (await call('GET /hooks', { signal })).files : []), {
  reloadOn: [() => props.asks, () => props.workspace.folders.join('\n')],
});
const names = computed(() => (props.workspace.folders.length > 1 ? folderNames(props.workspace.folders) : null));
/** The files are read again also when the server refuses the answer, because there is another version then. */
const answer = (file: HookFile, what: 'allowed' | 'never') => call('PUT /hooks/trust', { body: { folder: file.folder, hash: file.hash, answer: what } }).finally(files.reload);
/** The repository that the lists shown are for, if it is only one. */
const only = computed(() => folder.value || (props.workspace.folders.length === 1 ? props.workspace.folders[0] : ''));
const offers = computed(() => missingIn(props.workspace, found.data.value ?? []).filter((f) => f.folder === only.value));
const file = computed(() => files.data.value?.find((f) => f.folder === only.value));
const rows = computed(() => momentsOf(props.workspace).map((moment) => {
  const brought = fromFile(props.workspace, file.value, moment);
  // Beside a file, a list of the person is for that repository, also when there is only one.
  const place = brought || ownList(props.workspace, only.value, moment) ? only.value : folder.value;
  const own = ownList(props.workspace, place, moment);
  const list = brought === 'asks' ? [] : brought ?? listOf(props.workspace, place, moment);
  return {
    moment, place, brought, own, follows: !!folder.value && !own, list: withReview(list),
    // A file without a review leaves that to the workspace.
    review: reviewIn(list) ?? (brought ? reviewIn(props.workspace.hooks[moment] ?? []) : undefined),
    offers: brought ? [] : offers.value.filter((f) => f.moment === moment),
  };
}));
type Row = typeof rows.value[number];
/** The review before the work is merged. Where the file of the repository has it, or may have it, it is only shown. */
const review = computed(() => {
  const { brought, own, place, list, review: hook } = rows.value.find((row) => row.moment === 'landing')!;
  const fixed = !!brought && !!reviewIn(file.value?.hooks.landing ?? []);
  if (fixed || (brought === 'asks' && folder.value)) return { shown: brought === 'asks' ? t('Pending') : REVIEW_METHOD[hook!.review!], brought };
  // The hooks of a file stay in the file as long as the review can be the one of the workspace.
  const to = own ? place : folder.value;
  return { hook, save: (changed?: Hook) => props.save(withList(props.workspace, to, 'landing', withReview(to ? list : props.workspace.hooks.landing ?? [], changed))) };
});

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

const saveList = (row: Row, list: Hook[]) => props.save(withList(props.workspace, row.place, row.moment, withReview(list, row.review)));
const taking = useAction((offer: FoundHook) => props.save(withFound(props.workspace, [offer])), { failed: t('The hook was not saved.') });
const replaced = (row: Row, at: number, ...by: Hook[]) => [...row.list.slice(0, at), ...by, ...row.list.slice(at + 1)];
const resetting = useAction(async ({ place, moment }: Row) => {
  await props.save(withoutList(props.workspace, place, moment));
  open.value = null; // what is open is a hook of the list that has gone
}, { failed: t('The change was not saved.') });
</script>

<template>
  <LoadState v-if="files.data.value === undefined" :of="files" failed="The hooks could not be loaded." :lines="3" />
  <div v-else class="group">
    <div class="rows">
      <RepositoryHooks
        v-for="file in files.data.value" :key="file.folder" :file="file" :name="names?.get(file.folder)"
        :open="read === file.folder" :answer="(what) => answer(file, what)" @update:open="(is) => { read = is ? file.folder : ''; }"
      />
      <div v-if="workspace.folders.length > 1" class="row">
        <span class="row-main"><span class="row-title">Repository</span></span>
        <span class="row-end"><AppSelect v-model="folder" small aria-label="Repository" :options="places" /></span>
      </div>
      <template v-for="row in rows" :key="row.moment">
        <div class="row hooks-row" role="group" :aria-label="HOOK_MOMENT[row.moment]">
          <span class="row-title hooks-row__name">{{ HOOK_MOMENT[row.moment] }}</span>
          <div class="hooks-row__list" :class="{ 'hooks-row__list--set': row.list.length || row.own || (row.brought && row.brought !== 'asks') }">
            <span v-if="row.brought === 'asks'" class="hooks-row__none">Pending</span>
            <template v-else-if="row.brought">
              <span v-for="(hook, at) in row.list" :key="at" class="hook hook--brought" :class="{ mono: !hook.name && !isInstruction(hook) }" :title="t('{0}: {1}', HOOK_FILE, hook.run || hook.ask)"><AppIcon name="file" :size="12" />{{ labelOf(hook) }}</span>
            </template>
            <button
              v-for="(hook, at) in row.brought ? [] : row.list" :key="at" type="button" class="hook reach" :class="{ 'hook--follows': row.follows, 'mono': !hook.name && !isInstruction(hook) }" :title="hook.run || hook.ask"
              :aria-expanded="open?.moment === row.moment && open.at === at" @click="toggle($event, row.moment, at)"
            ><span>{{ labelOf(hook) }} <span v-if="hook.within && !hook.name" class="hook__place">in {{ hook.within }}</span></span></button>
            <span v-if="(row.own || row.brought) && row.brought !== 'asks' && !row.list.length" class="hooks-row__none">None</span>
            <button
              v-for="offer in row.offers" :key="`${offer.hook.within} ${offer.hook.run}`" type="button" class="btn quiet hook-offer" :title="t('Suggested by {0}', offer.file)"
              :aria-label="offer.hook.within ? t('Add {0} in {1}', offer.hook.run, offer.hook.within) : t('Add {0}', offer.hook.run)" :disabled="taking.busy()" @click="taking.run(offer)"
            ><AppIcon name="add" :size="12" /><span>{{ offer.hook.run }} <span v-if="offer.hook.within" class="hook__place">in {{ offer.hook.within }}</span></span></button>
            <button v-if="row.own" type="button" class="btn quiet" :disabled="resetting.busy()" @click="resetting.run(row)">Reset</button>
          </div>
          <button type="button" class="icon-btn sm at-end" aria-label="Add hook" title="Add hook" :aria-expanded="open?.moment === row.moment && open.at === row.list.length" @click="toggle($event, row.moment, row.list.length)"><AppIcon name="add" :size="14" /></button>
          <HookForm
            v-if="open?.moment === row.moment" :key="open.at" class="hooks-row__form" :moment="row.moment" :hook="row.list[open.at]"
            :save="(hook) => saveList(row, replaced(row, open!.at, hook))" :remove="() => saveList(row, replaced(row, open!.at))" @close="close"
          />
        </div>
        <template v-if="row.moment === 'landing'">
          <ReviewRow v-if="review.save" :key="`${workspace.id} ${folder}`" :hook="review.hook" :save="review.save" />
          <div v-else class="row hooks-row" role="group" aria-label="Review">
            <span class="row-title hooks-row__name">Review</span>
            <span v-if="review.brought === 'asks'" class="hooks-row__none">{{ review.shown }}</span>
            <span v-else class="hook hook--brought" :title="HOOK_FILE"><AppIcon name="file" :size="12" />{{ review.shown }}</span>
          </div>
        </template>
      </template>
    </div>
  </div>
</template>

<style scoped>
.hooks-row {
  flex-wrap: wrap;
  row-gap: 0;
}
.hooks-row__name {
  flex: 1 0 auto;
  line-height: var(--h-control);
}
.hooks-row__list {
  display: flex;
  flex: 0 1 auto;
  flex-wrap: wrap;
  align-items: center;
  justify-content: flex-end;
  gap: calc(max(var(--touch), var(--h-control-sm) + 6px) - var(--h-control-sm)) 6px;
  min-width: 0;
  max-width: calc(100% - 180px);
}
.hooks-row__none {
  color: var(--ink-3);
}
.hooks-row__form {
  flex: 1 1 100%;
  padding: 6px 0 16px;
}
.hook {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  max-width: 100%;
  height: var(--h-control-sm);
  padding: 0 8px;
  border-radius: var(--r-sm);
  font-size: var(--fs-base);
  white-space: nowrap;
  transition: background-color var(--dur-hover);
}
.hook.mono,
.btn.quiet.hook-offer {
  font-family: var(--font-mono);
  font-size: var(--fs-sm);
  font-weight: 400;
}
.hook__place {
  color: var(--ink-3);
  font-family: var(--font-sans);
  font-size: var(--fs-base);
}
.hook-offer {
  max-width: 100%;
  height: var(--h-control-sm);
  padding: 0 8px;
}
:is(.hook, .hook-offer) > span {
  overflow: hidden;
  line-height: 1.6;
  text-overflow: ellipsis;
}
button.hook:hover,
.hook[aria-expanded='true'] {
  background: var(--bg-active);
}
.hook--follows {
  color: var(--ink-3);
}
@media (max-width: 480px) {
  .hooks-row__list {
    max-width: calc(100% - 140px);
  }
  .hooks-row__list--set {
    flex: 1 1 100%;
    order: 1;
    justify-content: flex-start;
    max-width: none;
    margin: -4px -8px 6px;
  }
  .hooks-row__form {
    order: 2;
  }
}
</style>
