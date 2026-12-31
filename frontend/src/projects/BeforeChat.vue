<script setup lang="ts">
// Over the field of a new chat on a page: what was changed last in its project, to go on with, and
// in a project in which nothing was done yet the things to begin with.
import { RouterLink, useRoute } from 'vue-router';
import { t } from '../i18n';
import { GETTING_STARTED } from '../lib/links';
import { useNewTask } from '../shell/newTask';
import AppIcon from '../ui/AppIcon.vue';
import type { IconName } from '../ui/icons';
import PageSign from '../ui/PageSign.vue';
import StateGlyph from '../ui/StateGlyph.vue';
import { useRecent } from './recent';

const props = defineProps<{ project: string }>();
const emit = defineEmits<{ note: [] }>();
const newTask = useNewTask();
const route = useRoute();
const recent = useRecent(() => props.project, (chat) => ({ path: route.path, query: { chat } }));

const FIRST_STEPS: { icon: IconName; name: string; about: string; run?: () => void; to?: string }[] = [
  { icon: 'board', name: t('New task'), about: t('An agent makes the change on a branch of its own. Look at it, then merge.'), run: newTask },
  { icon: 'notes', name: t('New note'), about: t('Write down an idea or paste a transcript, and make tasks of it.'), run: () => { emit('note'); } },
  { icon: 'docs', name: t('Guide'), about: t('The way of a change, from the first task to the merge.'), to: GETTING_STARTED },
];
</script>

<template>
  <section v-if="recent?.length" class="before" aria-labelledby="before-chat">
    <h2 id="before-chat" class="eyebrow">Recent</h2>
    <ul class="list-rows">
      <li v-for="it in recent" :key="it.id">
        <!-- A link with this page in it marks itself as the open one unless it is told not to. -->
        <RouterLink class="list-row" :to="it.to" :aria-current="undefined" :title="`${it.name}\n${it.kind}`">
          <StateGlyph v-if="it.glyph" :glyph="it.glyph" :label="it.kind" :size="14" />
          <AppIcon v-else :name="it.icon!" :size="14" role="img" aria-hidden="false" :aria-label="it.kind" />
          <span class="list-row__name">{{ it.name }}</span>
          <PageSign v-if="it.sign" class="before__sign" :sign="it.sign" />
          <span class="list-row__beside list-row__end">{{ it.since }}</span>
        </RouterLink>
      </li>
    </ul>
  </section>
  <section v-else-if="recent" class="before" aria-labelledby="before-chat">
    <h2 id="before-chat" class="eyebrow">Get started</h2>
    <ul class="list-rows">
      <li v-for="step in FIRST_STEPS" :key="step.name">
        <component :is="step.to ? RouterLink : 'button'" :to="step.to" :type="step.to ? undefined : 'button'" class="list-row before__step" @click="step.run?.()">
          <AppIcon :name="step.icon" :size="14" /><span><strong>{{ step.name }}</strong>{{ step.about }}</span>
        </component>
      </li>
    </ul>
  </section>
</template>

<style scoped>
/* The marks stand in line with those of the ways to begin below, and the words with theirs. */
.before {
  --row-reach: 15px;
  padding: 20px 15px 16px;
}
.before > .eyebrow {
  margin: 0 0 6px;
}
.before .list-row {
  --gap-inline: 15px;
}
@media (max-width: 860px) {
  .before {
    --row-reach: 17px;
    padding-inline: 17px;
  }
  .before .list-row {
    --gap-inline: 19px;
  }
}
.before .list-row__beside {
  font-size: var(--fs-sm);
  font-variant-numeric: tabular-nums;
}
.before__step {
  border: none;
  background: none;
  font: inherit;
  align-items: flex-start;
  padding-block: 9px;
}
.before__step > svg {
  margin-top: 4px;
}
.before__step > span {
  color: var(--ink-3);
  font-size: var(--fs-sm);
  line-height: 1.5;
}
.before__step strong {
  display: block;
  color: var(--ink);
  font-size: var(--fs-base);
  font-weight: var(--fw-medium);
}
</style>
