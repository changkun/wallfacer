<script setup lang="ts">
// One version among the releases. A press shows what came with it, what its tag started on
// GitHub, and the hooks that have run after it here.
import { computed, ref, watch } from 'vue';
import type { HookRun, RecordOnly, WorkflowRun } from '../api/types.gen';
import { date, dateTime, plural } from '../lib/format';
import { useNow } from '../lib/useNow';
import ChangeList from './ChangeList.vue';
import { hooksFact, runsFact, worst, type Repository } from './facts';
import { kindsText } from './kinds';
import ReleaseHooks from './ReleaseHooks.vue';
import ShippingRow from './ShippingRow.vue';
import TagRuns from './TagRuns.vue';

const props = defineProps<{ release: Repository['releases'][number]; repository: Repository; /** What is looked for in all of them. */ only: RecordOnly | ''; runs: WorkflowRun[]; hooks: HookRun[] }>();
defineEmits<{ /** A hook runs again. */ again: [] }>();
const now = useNow();
const open = ref(!!props.only);
watch(() => props.only, (only) => { open.value = !!only; });
const started = computed(() => worst(hooksFact(props.hooks), runsFact(props.runs)));
const kinds = computed(() => kindsText(props.release.kinds));
const size = computed(() => [
  props.release.tasks ? plural(props.release.tasks, 'task') : plural(props.release.commits, 'commit'),
  props.release.automatic && 'automatic',
  // What went well is only the mark, and below the line, which has all of them, nothing is said again.
  !open.value && started.value && started.value.dot !== 'ok' && started.value.text,
].filter(Boolean).join(' · '));
</script>

<template>
  <ShippingRow
    v-model:open="open" class="release" icon="tag" :dot="started?.dot" :state="started?.text" :name="release.tag" :fact="size"
    :mark="date(release.at, now)" :hint="dateTime(release.at, now)" more="Changes"
  >
    <template #below>
      <TagRuns v-if="runs.length" :runs="runs" />
      <ReleaseHooks v-if="hooks.length" :runs="hooks" @again="$emit('again')" />
      <ChangeList :folder="repository.folder" :url="repository.url" :release="release.tag" :only="only" :lines="Math.min(release.commits, 4)" />
      <p v-if="kinds" class="release__kinds">{{ plural(release.commits, 'commit') }}: {{ kinds }}</p>
    </template>
    <template v-if="release.url" #acts>
      <a class="btn quiet" :href="release.url" target="_blank" rel="noopener">{{ release.tag }} on GitHub</a>
    </template>
  </ShippingRow>
</template>

<style scoped>
.release .release__kinds {
  color: var(--ink-3);
  line-height: var(--h-control);
}
</style>
