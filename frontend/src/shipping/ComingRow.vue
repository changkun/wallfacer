<script setup lang="ts">
// One piece of work on its way to a branch, wherever it is: in the line of this
// wallfacer, in review, or in the merge queue of the host.
import { computed } from 'vue';
import { reviewLink, taskLink } from '../lib/links';
import AgentButton from './AgentButton.vue';
import CommitChecks from './CommitChecks.vue';
import MergeButton from './MergeButton.vue';
import PullReviews from './PullReviews.vue';
import ShippingRow from './ShippingRow.vue';
import UpdateButton from './UpdateButton.vue';
import { factOf, mergeable, moreOf, type Coming, type Repository } from './facts';
import { idOf, useReviewStore } from './review/draft';

const props = defineProps<{ work: Coming; repository: Repository; /** The workspace has several, so the row names its own. */ several: boolean }>();
defineEmits<{ changed: [] }>();
const fact = computed(() => factOf(props.work, props.repository.branch));
const pull = computed(() => props.work.pull);
const to = computed(() => (props.work.task ? taskLink(props.work.task.id) : pull.value ? reviewLink(props.repository.folder, pull.value.number) : undefined));
/** Whose it is, where no task here has made it. */
const author = computed(() => (props.work.task ? '' : pull.value?.author));
/** What the person has written on its page and not posted is only in this browser, and easily forgotten. */
const reviews = useReviewStore();
const unsent = computed(() => !props.work.task && !!pull.value && reviews.of(idOf({ folder: props.repository.folder, number: pull.value.number })).at > 0);
const text = computed(() => [props.several && props.repository.name, author.value, unsent.value && 'Unsent review', fact.value.text].filter(Boolean).join(' · '));
</script>

<template>
  <ShippingRow
    :dot="fact.dot" :name="work.task?.title || pull?.title || 'Untitled'" :to="to" :fact="text" :more="moreOf(pull)"
  >
    <RouterLink v-if="to && pull?.waits_for_me" class="btn quiet lead" :to="to">Review</RouterLink>
    <AgentButton v-else-if="work.task && pull?.tell" to="tell" class="quiet lead" :of="{ folder: repository.folder, number: pull.number }" @told="$emit('changed')">Fix</AgentButton>
    <AgentButton v-else-if="pull?.continue" to="continue" class="quiet" :of="{ folder: repository.folder, number: pull.number }" @told="$emit('changed')">Fix</AgentButton>
    <MergeButton v-else-if="pull && mergeable(pull)" :pull="pull" :folder="repository.folder" :branch="repository.branch" @merged="$emit('changed')" />
    <UpdateButton v-else-if="work.task && pull?.update && fact.behind" :task="work.task" :branch="repository.branch" @updated="$emit('changed')" />
    <template #below>
      <PullReviews v-if="pull?.reviews" :folder="repository.folder" :number="pull.number" />
      <CommitChecks v-if="pull && moreOf(pull) !== 'Reviews'" :folder="repository.folder" :commit="pull.head" :pull="pull.number" @changed="$emit('changed')" />
    </template>
    <template v-if="pull" #acts>
      <a class="btn quiet" :href="pull.url" target="_blank" rel="noopener">#{{ pull.number }} on GitHub</a>
    </template>
  </ShippingRow>
</template>
