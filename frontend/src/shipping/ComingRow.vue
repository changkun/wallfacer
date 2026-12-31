<script setup lang="ts">
// One piece of work on its way to a branch, wherever it is: in the line of this
// wallfacer, in review, or in the merge queue of the host.
import { computed } from 'vue';
import { t } from '../i18n';
import { reviewLink, taskLink } from '../lib/links';
import ChangeStep from './ChangeStep.vue';
import CommitChecks from './CommitChecks.vue';
import PullReviews from './PullReviews.vue';
import ShippingRow from './ShippingRow.vue';
import { factOf, partOf, type Coming, type Repository } from './facts';

const props = defineProps<{ work: Coming; repository: Repository; /** The workspace has several, so the row names its own. */ several: boolean }>();
defineEmits<{ changed: [] }>();
const fact = computed(() => factOf(props.work, props.repository.branch));
const pull = computed(() => props.work.pull);
const to = computed(() => (props.work.task ? taskLink(props.work.task.id) : pull.value ? reviewLink(props.repository.folder, pull.value.number) : undefined));
/** Whose it is, where no task here has made it. */
const author = computed(() => (props.work.task ? '' : pull.value?.author));
const text = computed(() => [props.several && props.repository.name, author.value, fact.value.text].filter(Boolean).join(' · '));
</script>

<template>
  <ShippingRow
    :dot="fact.dot" :name="work.task?.title || pull?.title || t('Untitled')" :to="to" :fact="text" :opens="partOf(pull)"
  >
    <ChangeStep :work="work" :repository="repository" :to="to" @changed="$emit('changed')" />
    <template #below>
      <PullReviews v-if="pull?.reviews || pull?.comments" :folder="repository.folder" :number="pull.number" />
      <CommitChecks v-if="pull && partOf(pull) !== 'reviews'" :folder="repository.folder" :commit="pull.head" :pull="pull.number" @changed="$emit('changed')" />
    </template>
    <template v-if="pull" #acts>
      <a class="btn quiet" :href="pull.url" target="_blank" rel="noopener">#{{ pull.number }} on GitHub</a>
    </template>
  </ShippingRow>
</template>
