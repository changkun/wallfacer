<script setup lang="ts">
// How far the work of a task has come in one repository, from its pull request to
// its users, with what the person can do about it now.
import { computed, ref } from 'vue';
import type { ShippingTask } from '../api/types.gen';
import PullLink from '../landing/PullLink.vue';
import type { TaskPullRef } from '../landing/pulls';
import AppIcon from '../ui/AppIcon.vue';
import AgentButton from './AgentButton.vue';
import AnswerField from './AnswerField.vue';
import CommitChecks from './CommitChecks.vue';
import CommitHash from './CommitHash.vue';
import MergeButton from './MergeButton.vue';
import PullReviews from './PullReviews.vue';
import StateGlyph from '../ui/StateGlyph.vue';
import { GLYPH_OF, PROBLEM, mergeable } from './facts';
import UpdateButton from './UpdateButton.vue';
import { linesOf, needsUpdate, type Way } from './way';

const props = defineProps<{ way: Way; task: ShippingTask; /** Those of the task, in all of its repositories. */ pulls: TaskPullRef[]; /** What the agent said last. */ answer?: string }>();
defineEmits<{ changed: [] }>();
const lines = computed(() => linesOf(props.way, props.pulls));
const pull = computed(() => props.way.pull);
const open = ref('');
const commenting = ref(false);
// A repository that takes pushes is told of the missing connection by its page.
const problem = computed(() => {
  const missed = props.way.problem !== 'not_connected' || props.way.stages.some((s) => s.name === 'pull');
  return props.way.problem && missed ? PROBLEM[props.way.problem] : '';
});
</script>

<template>
  <div class="way">
    <ol class="way__stages">
      <li v-for="line in lines" :key="line.key" class="way__stage" :class="{ 'way__stage--ahead': line.ahead }">
        <StateGlyph :size="14" :glyph="GLYPH_OF[line.dot]" label="" />
        <span>{{ line.name }}</span>
        <span v-if="line.pull" class="way__fact way__pull">{{ line.text }} <PullLink :pull="line.pull" plain /></span>
        <CommitHash v-else-if="line.commit" class="way__fact" :folder="way.folder" :commit="line.commit" />
        <button v-else-if="line.below" type="button" class="reach way__fact way__more" :aria-label="t('{0}: {1}', line.name, line.text)" :aria-expanded="open === line.key" @click="open = open === line.key ? '' : line.key">
          {{ line.text }}<AppIcon name="chevron-down" :size="12" />
        </button>
        <span v-else class="way__fact">{{ line.text }}</span>
        <div v-if="line.below && open === line.key" class="way__below">
          <PullReviews v-if="line.below === 'reviews' && pull" :folder="way.folder" :number="pull.number" :answer="answer" />
          <CommitChecks v-else :folder="way.folder" :commit="pull?.head ?? way.commit" :pull="pull?.number" @changed="$emit('changed')" />
        </div>
      </li>
    </ol>
    <p v-if="problem" class="way__problem">{{ problem }}</p>
    <div v-if="pull" class="way__actions">
      <AgentButton v-if="pull.tell" to="tell" class="quiet" :of="{ folder: way.folder, number: pull.number }" @told="$emit('changed')">Fix</AgentButton>
      <MergeButton v-else-if="mergeable(pull)" :pull="pull" :folder="way.folder" :branch="way.branch" @merged="$emit('changed')" />
      <UpdateButton v-else-if="pull.update && needsUpdate(way)" :task="task" :branch="way.branch" @updated="$emit('changed')" />
      <button v-if="!commenting" type="button" class="btn quiet" @click="commenting = true">Comment</button>
    </div>
    <AnswerField v-if="pull && commenting" :folder="way.folder" :number="pull.number" label="Comment on the pull request" @close="commenting = false" />
  </div>
</template>

<style scoped>
.way__stages {
  margin: 0;
  padding: 0;
  list-style: none;
  font-size: var(--fs-base);
}
.way__stage {
  display: grid;
  grid-template-columns: 14px minmax(0, 1fr) auto;
  align-items: center;
  gap: 0 8px;
  min-height: 26px;
}
.way__stage--ahead {
  color: var(--ink-3);
}
.way__fact {
  color: var(--ink-3);
  font-size: var(--fs-sm);
  font-variant-numeric: tabular-nums;
}
.way__pull {
  display: inline-flex;
  align-items: baseline;
  gap: 4px;
}
.way__more {
  display: inline-flex;
  align-items: center;
  gap: 3px;
  min-height: 24px;
  padding: 0;
  border: none;
  background: none;
  font-family: inherit;
  text-align: right;
  cursor: pointer;
}
.way__more:hover {
  color: var(--ink);
}
.way__more > svg {
  flex: none;
  transition: transform var(--dur-hover);
}
.way__more[aria-expanded='true'] > svg {
  transform: rotate(180deg);
}
@media (max-width: 860px) {
  .way__stage {
    min-height: var(--touch);
  }
}
.way__below {
  grid-column: 2 / -1;
  min-width: 0;
}
.way__problem {
  margin: 4px 0 0;
  color: var(--ink-3);
  font-size: var(--fs-sm);
}
/* The words of the first one stand on the edge of the text above. */
.way__actions {
  display: flex;
  flex-wrap: wrap;
  margin: 4px 0 0 11px;
}
</style>
