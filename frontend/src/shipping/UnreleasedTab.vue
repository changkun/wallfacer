<script setup lang="ts">
// What of a repository no release has yet: the pull requests that are on their way to the
// branch and need nobody, and the commits that are on it, the newest first.
import { computed, ref, watch } from 'vue';
import type { ShippingChanges } from '../api/types.gen';
import { plural } from '../lib/format';
import { call } from '../stores/call';
import { useAction } from '../ui/action';
import LogoMark from '../ui/LogoMark.vue';
import ChangeRows from './ChangeRows.vue';
import ComingRow from './ComingRow.vue';
import CourseChart from './CourseChart.vue';
import { PROBLEM, type Page, type Repository } from './facts';
import { huesOf } from './kinds';
import { onItsWay } from './needs';
import ShippingSection from './ShippingSection.vue';

const props = defineProps<{ page: Page; repository: Repository }>();
defineEmits<{ changed: [] }>();

const AT_ONCE = 30;
const works = computed(() => onItsWay(props.page, props.repository.folder));
/** The host was asked for the newest only, and says how many there are in all repositories. */
const unseen = computed(() => props.page.others_total - props.page.others.length);
const aboutOthers = computed(() => (unseen.value > 0 ? `the last ${props.page.others.length} of ${props.page.others_total}${props.page.repositories.length > 1 ? ' in all repositories' : ''}` : undefined));

// The page has the newest changes, and the server gives the rest in parts.
const rest = ref<ShippingChanges[]>([]);
const asMany = ref(AT_ONCE);
watch(() => props.repository.folder, () => { asMany.value = AT_ONCE; });
watch(() => props.repository.waiting[0]?.commit, () => { rest.value = []; });
const all = computed(() => [...props.repository.waiting, ...rest.value.flatMap((r) => r.changes)]);
const shown = computed(() => all.value.slice(0, asMany.value));
const commitsOf = (changes: Repository['waiting']) => changes.reduce((n, c) => n + c.commits, 0);
const left = computed(() => props.repository.waiting_total - commitsOf(shown.value));
const next = computed(() => rest.value.at(-1)?.next ?? commitsOf(props.repository.waiting));

const loading = useAction(async () => {
  const from = next.value;
  const part = await call('GET /shipping/changes', { query: { folder: props.repository.folder, after: String(from) } });
  if (next.value === from) rest.value = [...rest.value, part]; // nothing came onto the branch meanwhile
}, { failed: 'The commits could not be loaded.' });
async function showMore() {
  if (asMany.value + AT_ONCE > all.value.length && next.value && commitsOf(all.value) < props.repository.waiting_total) await loading.run();
  asMany.value += AT_ONCE;
}
const hueOf = computed(() => huesOf(props.repository));
const problem = computed(() => props.repository.problem);
</script>

<template>
  <CourseChart v-if="repository.course.kinds.some((k) => k.commits)" class="unreleased__course" :course="repository.course" :hue-of="hueOf" label="Commits by when they came" />
  <p v-if="problem" class="unreleased__host">
    <LogoMark v-if="problem !== 'not_read'" name="github" plain :size="15" />
    <span>{{ PROBLEM[problem] }}</span>
    <RouterLink v-if="problem === 'not_connected' || problem === 'connection_ended'" class="btn quiet" to="/settings?tab=github">Connect…</RouterLink>
  </p>
  <ShippingSection v-if="works.own.length" title="On the way">
    <ComingRow v-for="{ work } in works.own" :key="`${work.task?.id} ${work.pull?.number}`" :work="work" :repository="repository" :several="false" @changed="$emit('changed')" />
  </ShippingSection>
  <ShippingSection v-if="works.others.length" title="By others" :about="aboutOthers">
    <ComingRow v-for="{ work } in works.others" :key="work.pull?.number" :work="work" :repository="repository" :several="false" @changed="$emit('changed')" />
  </ShippingSection>
  <ShippingSection v-if="shown.length" title="Commits" :bare="!works.own.length && !works.others.length">
    <ChangeRows :changes="shown" :folder="repository.folder" :hue-of="hueOf" />
  </ShippingSection>
  <button v-if="shown.length && left > 0" type="button" class="btn quiet at-edge unreleased__more" :disabled="loading.busy()" @click="showMore">Show more <span>{{ plural(left, 'commit') }} left</span></button>
</template>

<style scoped>
.unreleased__course {
  margin: 12px 0 28px;
}
.unreleased__host {
  display: flex;
  align-items: center;
  gap: 8px;
  margin: 0 0 10px;
  color: var(--ink-3);
  font-size: var(--fs-base);
}
.unreleased__more {
  margin-top: 8px;
}
.unreleased__more > span {
  color: var(--ink-3);
}
</style>
