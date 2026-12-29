<script setup lang="ts">
// One spec: one line with its status and what comes next for it, and its text. What else is
// known of it is behind More. Mounted for one spec at a time. It also shows a file that the
// list does not have.
import { computed, ref, watch } from 'vue';
import { useChatStore } from '../chat/chats';
import { basename } from '../lib/paths';
import { useThreadStore } from '../comments/threads';
import { useSpecStore } from '../stores/specs';
import { useTaskStore } from '../stores/tasks';
import AtFoot from '../ui/AtFoot.vue';
import AppIcon from '../ui/AppIcon.vue';
import LoadState from '../ui/LoadState.vue';
import PageFrame from '../ui/PageFrame.vue';
import { useShortcuts } from '../ui/shortcuts';
import StateGlyph from '../ui/StateGlyph.vue';
import ChangedCode from './ChangedCode.vue';
import ReadingView from './ReadingView.vue';
import SpecFacts from './SpecFacts.vue';
import SpecFile from './SpecFile.vue';
import SpecMenu from './SpecMenu.vue';
import { canBreakDown, nameOf, statusOf } from './specStatus';
import { specText } from './specText';
import { useSpecSteps } from './steps';
import { toSend } from './threads';
import { useSpecFile } from './useSpecFile';

const props = defineProps<{ path: string; folder: string }>();

const specs = useSpecStore();
const tasks = useTaskStore();
const chats = useChatStore();
const comments = useThreadStore();
const { actions, steps, nextOf } = useSpecSteps();

const file = useSpecFile(props.folder, props.path);
const content = computed(() => specText(file.data.value ?? ''));
const spec = computed(() => specs.find(props.path, props.folder));
const title = computed(() => (spec.value ? nameOf(spec.value) : /^#\s+(.+)$/m.exec(content.value.body)?.[1].trim() ?? basename(props.path)));
/** A spec by the look of it, and yet not in the list: the server could not read its header. */
const unreadable = computed(() => specs.loaded && !spec.value && /^---\r?\n/.test(file.data.value ?? ''));

const linked = computed(() => spec.value?.spec.dispatched_task_id ?? '');
const task = computed(() => (linked.value ? tasks.find(linked.value) : null));
watch(linked, (id) => { if (id && tasks.find(id) === undefined) tasks.load(id).catch(() => { /* It stays unknown. */ }); }, { immediate: true });

const changed = computed(() => (spec.value ? specs.changesOf(spec.value) : undefined));
const next = computed(() => (spec.value ? nextOf(spec.value) : null));
/** Nobody has to describe what an agent is writing now. */
const beingWritten = computed(() => chats.running.some((id) => chats.kept(id).spec === props.path));
const reason = computed(() => (next.value && !next.value.step && beingWritten.value ? undefined : next.value?.reason));
const more = ref(false);
/** They go to an agent before the spec goes on, so a phone has them at its foot. */
const unsent = computed(() => toSend(comments.of(''), props).length > 0);

const main = computed(() => (next.value?.step ? steps[next.value.step] : null));
const other = computed(() => (next.value?.other ? steps[next.value.other] : null));

useShortcuts({
  dispatch: () => { if (spec.value?.dispatchable && !actions.busy()) void actions.dispatch(spec.value); },
  breakdown: () => { if (spec.value && canBreakDown(spec.value)) void actions.breakDown(spec.value); },
});
</script>

<template>
  <PageFrame :title="title" width="full" class="spec-page">
    <div class="spec-page__top">
      <template v-if="spec">
        <SpecMenu :spec="spec" :task="task" :actions="actions" />
        <div class="spec-page__now">
          <span class="spec-page__state">
            <StateGlyph :glyph="statusOf(spec).glyph" :share="statusOf(spec).share" label="" /> {{ statusOf(spec).label }}
          </span>
          <span v-if="reason" class="spec-page__reason" role="status">{{ reason }}</span>
          <ChangedCode v-if="changed" :spec="spec" :of="changed" />
          <AtFoot v-if="main" v-slot="{ there }" as="step" :stays="unsent"><button type="button" class="btn" :class="{ sm: !there }" :disabled="actions.busy()" :title="main.hint" @click="main.run(spec)">{{ main.label }}</button></AtFoot>
          <button v-if="other" type="button" class="btn quiet lead" :disabled="actions.busy()" :title="other.hint" @click="other.run(spec)">{{ other.label }}</button>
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
  gap: 4px 10px;
  min-height: 30px;
  color: var(--ink-2);
}
.spec-page__state {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  color: var(--ink);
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
