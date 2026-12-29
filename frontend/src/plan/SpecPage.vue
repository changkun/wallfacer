<script setup lang="ts">
// One spec: what it is, what comes next for it, and its text. Mounted for one
// spec at a time. It also shows a file that the list does not have.
import { computed, watch } from 'vue';
import { useRouter } from 'vue-router';
import { useChatStore } from '../chat/chats';
import { taskLink } from '../lib/links';
import { basename } from '../lib/paths';
import { isOver } from '../lib/taskStatus';
import { useSpecStore } from '../stores/specs';
import { useTaskStore } from '../stores/tasks';
import AtFoot from '../ui/AtFoot.vue';
import AppIcon from '../ui/AppIcon.vue';
import LoadState from '../ui/LoadState.vue';
import PageFrame from '../ui/PageFrame.vue';
import { useShortcuts } from '../ui/shortcuts';
import { nextFor, type Step } from './next';
import ReadingView from './ReadingView.vue';
import SpecFacts from './SpecFacts.vue';
import SpecFile from './SpecFile.vue';
import SpecNotices from './SpecNotices.vue';
import { nameOf } from './specStatus';
import { specText } from './specText';
import { useSpecActions } from './useSpecActions';
import { useSpecFile } from './useSpecFile';

const props = defineProps<{ path: string; folder: string }>();

const router = useRouter();
const specs = useSpecStore();
const tasks = useTaskStore();
const chats = useChatStore();
const actions = useSpecActions();

const file = useSpecFile(props.folder, props.path);
const content = computed(() => specText(file.data.value ?? ''));
const spec = computed(() => specs.find(props.path, props.folder));
const title = computed(() => (spec.value ? nameOf(spec.value) : /^#\s+(.+)$/m.exec(content.value.body)?.[1].trim() ?? basename(props.path)));
/** A spec by the look of it, and yet not in the list: the server could not read its header. */
const unreadable = computed(() => specs.loaded && !spec.value && /^---\r?\n/.test(file.data.value ?? ''));

const linked = computed(() => spec.value?.spec.dispatched_task_id ?? '');
const task = computed(() => (linked.value ? tasks.find(linked.value) : null));
watch(linked, (id) => { if (id && tasks.find(id) === undefined) tasks.load(id).catch(() => { /* It stays unknown. */ }); }, { immediate: true });
const unfinished = computed(() => !!task.value && !isOver(task.value));

const stale = computed(() => (spec.value ? specs.staleOf(spec.value) : undefined));
const waitsFor = computed(() => (spec.value?.blocked_by ?? []).map((path) => {
  const other = specs.find(path, props.folder);
  return other ? nameOf(other) : path;
}));
const next = computed(() => (spec.value ? nextFor(spec.value, task.value, waitsFor.value) : null));
/** What speaks against the next step, or else what is missing, unless an agent is writing it. */
const note = computed(() => next.value?.doubt ?? (next.value && !next.value.step && !chats.busy ? next.value.why : undefined));

const STEPS: Record<Step, { label: string; run: () => unknown }> = {
  validate: { label: 'Validate', run: () => actions.validate(spec.value!) },
  dispatch: { label: 'Dispatch', run: () => actions.dispatch(spec.value!) },
  reopen: { label: 'Reopen as draft', run: () => actions.reopen(spec.value!) },
  'open-task': { label: 'Open task', run: () => router.push(taskLink(linked.value)) },
  'add-header': { label: 'Add spec header', run: () => actions.addHeader(spec.value!) },
};
const main = computed(() => (next.value?.step ? STEPS[next.value.step] : null));

const is = (...of: string[]) => !!spec.value && !spec.value.spec.doc && of.includes(spec.value.spec.status);
const canBreakDown = computed(() => is('drafted', 'validated'));
const canArchive = computed(() => is('vague', 'drafted', 'validated', 'testing', 'complete', 'stale'));
useShortcuts({
  dispatch: () => { if (spec.value?.dispatchable && !actions.busy()) void actions.dispatch(spec.value); },
  breakdown: () => { if (canBreakDown.value) void actions.breakDown(spec.value!); },
});
</script>

<template>
  <PageFrame :title="title" width="full" class="spec-page">
    <template v-if="spec" #actions>
      <button v-if="is('archived')" type="button" class="btn ghost" :disabled="actions.busy()" @click="actions.unarchive(spec)">Unarchive</button>
      <button v-if="is('complete') && !stale" type="button" class="btn ghost" title="Build it again" :disabled="actions.busy()" @click="actions.markStale(spec)">Mark as stale</button>
      <button v-if="canArchive" type="button" class="btn ghost" :disabled="actions.busy()" @click="actions.archive(spec)">Archive</button>
      <button v-if="canBreakDown" type="button" class="btn ghost" title="Split it into smaller specs (B)" @click="actions.breakDown(spec)">Break down</button>
      <button v-if="linked && task && is('validated')" type="button" class="btn ghost" :disabled="actions.busy()" @click="actions.undispatch(spec, unfinished)">Undispatch</button>
      <AtFoot v-if="main" as="step"><button type="button" class="btn" :disabled="actions.busy()" :title="next?.why" @click="main.run()">{{ main.label }}</button></AtFoot>
    </template>

    <div class="spec-page__top">
      <template v-if="spec">
        <SpecFacts :spec="spec" :task="linked ? task : null">
          <template #task>
            <button v-if="task === null && is('validated')" type="button" class="btn quiet" :disabled="actions.busy()" @click="actions.clearLink(spec)">Remove link</button>
          </template>
        </SpecFacts>
        <SpecNotices :spec="spec" :stale="stale" :note="note" :actions="actions" />
      </template>
      <p v-else class="spec-page__path"><SpecFile :path="path" :folder="folder" /></p>
      <p v-if="unreadable" class="spec-page__broken" role="alert">
        <AppIcon name="alert" />
        <span>This spec has an invalid header and is not in the list. {{ content.unclosed ? 'The closing “---” line is missing.' : 'Fix the lines between the two “---” at the top of the file.' }}</span>
      </p>
    </div>

    <LoadState :of="file" failed="The spec could not be opened." :is-empty="(text) => !specText(text).body.trim()">
      <template #empty><p class="spec-page__none">No text yet.</p></template>
      <ReadingView :text="unreadable ? `\`\`\`\n${file.data.value}\n\`\`\`` : content.body" :path="path" :folder="folder" :archived="is('archived')" :above="unreadable ? undefined : content.above" />
    </LoadState>
  </PageFrame>
</template>

<style scoped>
.spec-page {
  max-width: 1160px;
}
.spec-page__top {
  display: flex;
  flex-direction: column;
  gap: 14px;
  margin-bottom: 22px;
}
.spec-page__path {
  display: flex;
  gap: 12px;
  margin: 0;
  font-size: var(--fs-sm);
}
.spec-page__broken {
  display: flex;
  align-items: center;
  gap: 10px;
  margin: 0;
  padding: 10px 14px;
  border-radius: var(--r-sm);
  background: var(--tint-red);
}
.spec-page__none {
  color: var(--ink-3);
}
</style>
