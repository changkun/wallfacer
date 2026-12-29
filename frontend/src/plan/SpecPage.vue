<script setup lang="ts">
// One spec: one line with its status and what comes next for it, and its text. What else is
// known of it is behind More. Mounted for one spec at a time. It also shows a file that the
// list does not have.
import { computed, ref, watch } from 'vue';
import { useRouter } from 'vue-router';
import { useChatStore } from '../chat/chats';
import { taskLink } from '../lib/links';
import { basename } from '../lib/paths';
import { useSpecStore, type Spec } from '../stores/specs';
import { useTaskStore } from '../stores/tasks';
import AtFoot from '../ui/AtFoot.vue';
import AppIcon from '../ui/AppIcon.vue';
import LoadState from '../ui/LoadState.vue';
import PageFrame from '../ui/PageFrame.vue';
import { useShortcuts } from '../ui/shortcuts';
import StateGlyph from '../ui/StateGlyph.vue';
import ChangedCode from './ChangedCode.vue';
import { nextFor, type Step } from './next';
import ReadingView from './ReadingView.vue';
import SpecFacts from './SpecFacts.vue';
import SpecFile from './SpecFile.vue';
import SpecMenu from './SpecMenu.vue';
import { canBreakDown, nameOf, statusOf } from './specStatus';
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

const stale = computed(() => (spec.value ? specs.staleOf(spec.value) : undefined));
const outdated = computed(() => !!spec.value && specs.isOutdated(spec.value));
const waitsFor = computed(() => (spec.value?.blocked_by ?? []).map((path) => {
  const other = specs.find(path, props.folder);
  return other ? nameOf(other) : path;
}));
const next = computed(() => (spec.value ? nextFor(spec.value, { task: task.value, waitsFor: waitsFor.value, outdated: outdated.value }) : null));
/** Nobody has to describe what an agent is writing now. */
const reason = computed(() => (next.value && !next.value.step && chats.busy ? undefined : next.value?.reason));
const more = ref(false);

const STEPS: Record<Step, { label: string; /** What the button does, where its word does not say it. */ hint?: string; run: (spec: Spec) => unknown }> = {
  validate: { label: 'Validate', hint: 'Mark it as ready to dispatch', run: actions.validate },
  dispatch: { label: 'Dispatch', hint: 'Put it on the board (D)', run: actions.dispatch },
  reopen: { label: 'Reopen', hint: 'Make it a draft again', run: actions.reopen },
  dismiss: { label: 'Dismiss', hint: 'Mark as up to date', run: actions.keepAsIs },
  'open-task': { label: 'Open task', run: () => router.push(taskLink(linked.value)) },
  complete: { label: 'Complete', hint: 'Without a check', run: actions.markComplete },
  unlink: { label: 'Unlink', run: actions.clearLink },
  'add-header': { label: 'Add header', hint: 'Needed to validate and dispatch it', run: actions.addHeader },
};
const main = computed(() => (next.value?.step ? STEPS[next.value.step] : null));
const other = computed(() => (next.value?.other ? STEPS[next.value.other] : null));

useShortcuts({
  dispatch: () => { if (spec.value?.dispatchable && !actions.busy()) void actions.dispatch(spec.value); },
  breakdown: () => { if (spec.value && canBreakDown(spec.value)) void actions.breakDown(spec.value); },
});
</script>

<template>
  <PageFrame :title="title" width="full" class="spec-page">
    <div class="spec-page__top">
      <template v-if="spec">
        <SpecMenu :spec="spec" :task="task" :outdated="outdated" :actions="actions" />
        <div class="spec-page__now">
          <span class="spec-page__state">
            <template v-if="outdated"><AppIcon name="warning" class="spec-page__outdated" :size="16" /> Outdated</template>
            <template v-else><StateGlyph :glyph="statusOf(spec).glyph" :share="statusOf(spec).share" label="" /> {{ statusOf(spec).label }}</template>
          </span>
          <span v-if="reason" class="spec-page__reason" role="status">{{ reason }}</span>
          <ChangedCode v-if="stale" :spec="spec" :of="stale" />
          <AtFoot v-if="main" as="step"><button type="button" class="btn" :disabled="actions.busy()" :title="main.hint" @click="main.run(spec)">{{ main.label }}</button></AtFoot>
          <button v-if="other" type="button" class="btn quiet" :disabled="actions.busy()" :title="other.hint" @click="other.run(spec)">{{ other.label }}</button>
          <button type="button" class="btn quiet" :aria-expanded="more" @click="more = !more">More <AppIcon :name="more ? 'chevron-up' : 'chevron-down'" :size="12" /></button>
        </div>
        <SpecFacts v-if="more" :spec="spec" :task="linked ? task : null" />
      </template>
      <p v-else class="spec-page__path"><SpecFile :path="path" :folder="folder" /></p>
      <p v-if="unreadable" class="spec-page__broken" role="alert">
        <AppIcon name="alert" />
        <span>This spec has an invalid header and is not in the list. {{ content.unclosed ? 'The closing “---” line is missing.' : 'Fix the lines between the two “---” at the top of the file.' }}</span>
      </p>
    </div>

    <LoadState :of="file" failed="The spec could not be opened." :is-empty="(text) => !specText(text).body.trim()">
      <template #empty><p class="spec-page__none">No text yet.</p></template>
      <ReadingView :text="unreadable ? `\`\`\`\n${file.data.value}\n\`\`\`` : content.body" :path="path" :folder="folder" :archived="spec?.spec.status === 'archived'" :above="unreadable ? undefined : content.above" />
    </LoadState>
  </PageFrame>
</template>

<style scoped>
.spec-page {
  max-width: 1160px;
}
/* The line belongs to the title above it. */
.spec-page__top {
  display: flex;
  flex-direction: column;
  gap: 10px;
  margin: -8px 0 16px;
}
.spec-page__now {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 0 10px;
  min-height: 30px;
  color: var(--ink-2);
}
.spec-page__state {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  color: var(--ink);
}
.spec-page__outdated {
  color: var(--warn);
}
.spec-page__reason {
  min-width: 0;
  overflow-wrap: anywhere;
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
