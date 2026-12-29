<script setup lang="ts">
// A spec in a column of the plan: its title, which is a link and covers all of the card, and
// below it what tells it apart from the others.
import { computed } from 'vue';
import { RouterLink } from 'vue-router';
import { moveFocus } from '../board/cardFocus';
import { plural } from '../lib/format';
import { useProjectsStore } from '../projects/projects';
import { useSpecStore, type Spec } from '../stores/specs';
import SpecMarks from './SpecMarks.vue';
import { nameOf } from './specStatus';
import { useSpecLink } from './useSpecLink';
import type { Property } from './view';

const props = defineProps<{
  spec: Spec;
  /** Tells it apart from those of the other folders. */
  id: string;
  /** Where it is, if they are in several places. */
  place: string;
  marks: readonly Property[];
}>();
const specs = useSpecStore();
const projects = useProjectsStore();
const link = useSpecLink();

const project = computed(() => projects.nameBeside(props.spec.project));
const blockedBy = computed(() => props.spec.blocked_by.map((path) => { const known = specs.find(path, props.spec.workspace); return known ? nameOf(known) : path; }));

function onKeydown(e: KeyboardEvent) {
  if (!e.metaKey && !e.ctrlKey && !e.altKey && moveFocus(e.target as HTMLElement, e.key)) e.preventDefault();
}
</script>

<template>
  <article class="spec-card" :data-spec="id">
    <h3 class="spec-card__title"><RouterLink class="spec-card__link" :to="link(spec.path, spec.workspace)" :title="nameOf(spec)" draggable="false" data-card-link @keydown="onKeydown">{{ nameOf(spec) }}</RouterLink></h3>
    <p v-if="blockedBy.length" class="spec-card__blocked" :title="blockedBy.join('\n')">Blocked by {{ plural(blockedBy.length, 'spec') }}</p>
    <div class="spec-card__foot">
      <span v-if="place" class="spec-card__place">{{ place }}</span>
      <span v-if="project" class="spec-card__place">{{ project }}</span>
      <SpecMarks class="spec-card__marks" :spec="spec" :shown="marks" />
    </div>
  </article>
</template>

<style scoped>
.spec-card {
  position: relative;
  display: flex;
  flex-direction: column;
  gap: 4px;
  padding: 9px 12px;
  background: var(--bg-card);
  border: 1px solid var(--rule);
  border-radius: var(--r-lg);
  transition: border-color var(--dur-hover);
}
.spec-card:hover {
  border-color: var(--ink-4);
}
.spec-card:has(.spec-card__link:focus-visible) {
  outline: 2px solid var(--focus-ring);
  outline-offset: 1px;
}
.spec-card__title {
  margin: 0;
  font-size: var(--fs-base);
  font-weight: var(--fw-medium);
  line-height: 1.35;
}
.spec-card__link {
  display: -webkit-box;
  -webkit-box-orient: vertical;
  -webkit-line-clamp: 2;
  overflow: hidden;
  overflow-wrap: anywhere;
  color: var(--ink);
  text-decoration: none;
  outline: none;
}
.spec-card__link::after {
  content: "";
  position: absolute;
  inset: 0;
  border-radius: inherit;
  cursor: pointer;
}
.spec-card__blocked {
  margin: 0;
  font-size: var(--fs-sm);
  color: var(--ink-3);
}
.spec-card__foot {
  display: flex;
  align-items: center;
  gap: 10px;
  min-width: 0;
  font-size: var(--fs-xs);
  color: var(--ink-3);
}
/* Without a place and without a mark there is no line for them. */
.spec-card__foot:not(:has(:not(.spec-card__marks))) {
  display: none;
}
.spec-card__place {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.spec-card__marks {
  margin-left: auto;
}
</style>
