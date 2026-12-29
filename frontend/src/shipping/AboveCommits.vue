<script setup lang="ts">
// What stands above the commits of a repository: when they came, why nothing more is known of
// the host, and the pull requests that are on their way to the branch and need nobody.
import { computed } from 'vue';
import LogoMark from '../ui/LogoMark.vue';
import ComingRow from './ComingRow.vue';
import CourseChart from './CourseChart.vue';
import { PROBLEM, type Page, type Repository } from './facts';
import { huesOf } from './kinds';
import { onItsWay } from './needs';
import ShippingSection from './ShippingSection.vue';

const props = defineProps<{ page: Page; repository: Repository }>();
defineEmits<{ changed: [] }>();

const works = computed(() => onItsWay(props.page, props.repository.folder));
/** The host was asked for the newest only, and says how many there are in all repositories. */
const unseen = computed(() => props.page.others_total - props.page.others.length);
const aboutOthers = computed(() => (unseen.value > 0 ? `the last ${props.page.others.length} of ${props.page.others_total}${props.page.repositories.length > 1 ? ' in all repositories' : ''}` : undefined));
const hueOf = computed(() => huesOf(props.repository));
const problem = computed(() => props.repository.problem);
</script>

<template>
  <CourseChart v-if="repository.course.kinds.some((k) => k.commits)" class="above__course" :course="repository.course" :hue-of="hueOf" label="Commits over time" />
  <p v-if="problem" class="above__host">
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
</template>

<style scoped>
.above__course {
  margin: 12px 0 28px;
}
.above__host {
  display: flex;
  align-items: center;
  gap: 8px;
  margin: 0 0 10px;
  color: var(--ink-3);
  font-size: var(--fs-base);
}
</style>
