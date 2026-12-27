<script setup lang="ts">
// What a repository has on its branch and has not released, where it runs, and
// its releases.
import { computed, ref } from 'vue';
import { ago, dateTime, plural } from '../lib/format';
import { taskLink } from '../lib/links';
import { useNow } from '../lib/useNow';
import CommitChecks from './CommitChecks.vue';
import DeployedPart from './DeployedPart.vue';
import ReleasedPart from './ReleasedPart.vue';
import ShippingRow from './ShippingRow.vue';
import ShippingSection from './ShippingSection.vue';
import StateDot from './StateDot.vue';
import { CHECK, branchFact, waitingText, type Repository } from './facts';

const props = defineProps<{ repository: Repository; /** It is the only one of the workspace. */ alone: boolean }>();
defineEmits<{ release: []; changed: [] }>();

const FEW = 8;
const now = useNow();
const state = computed(() => branchFact(props.repository));
const all = ref(false);
const waiting = computed(() => (all.value ? props.repository.waiting : props.repository.waiting.slice(0, FEW)));
/** Some repositories make no releases, and what is on the branch is all there is. */
const releases = computed(() => props.repository.by_tag || props.repository.releases.length > 0);
const why = computed(() => {
  if (props.repository.by_owners === 'never') return 'Only owners of your organization make releases';
  if (props.repository.releasable || props.repository.releasing) return undefined;
  const last = props.repository.releases[0]?.tag;
  return last ? `No commit after ${last} has passed its checks` : 'No commit has passed its checks';
});
</script>

<template>
  <section class="repository" :aria-label="repository.name">
    <header class="repository__head">
      <StateDot v-if="state" :dot="state.dot" :label="state.text" />
      <h2 class="repository__name">{{ alone ? repository.branch : repository.name }}</h2>
      <span class="repository__branch">{{ alone ? '' : repository.branch }}</span>
      <a v-if="repository.url" class="btn quiet" :href="repository.url" target="_blank" rel="noopener">Open on GitHub</a>
    </header>
    <ShippingSection v-if="repository.waiting.length" :title="releases ? 'Not released yet' : `On ${repository.branch}`" :about="releases ? waitingText(repository) : undefined">
      <template v-if="repository.by_tag" #action>
        <button type="button" class="btn quiet lead" :disabled="!repository.releasable || repository.releasing || repository.by_owners === 'never'" :title="why" @click="$emit('release')">
          {{ repository.releasing ? 'Releasing…' : 'Release' }}
        </button>
      </template>
      <ShippingRow
        v-for="change in waiting" :key="change.commit" :dot="change.checks ? CHECK[change.checks].dot : 'none'" :state="change.checks ? CHECK[change.checks].text : 'No checks'"
        :name="change.title" :to="change.task ? taskLink(change.task.id) : undefined" :mark="change.commit.slice(0, 8)" :fact="ago(change.at, now)" :hint="dateTime(change.at, now)"
        :more="change.checks ? 'Checks' : undefined"
      >
        <template #below><CommitChecks :folder="repository.folder" :commit="change.commit" @changed="$emit('changed')" /></template>
      </ShippingRow>
      <li v-if="repository.waiting.length > FEW" class="repository__more">
        <button type="button" class="btn quiet" @click="all = !all">{{ all ? 'Show fewer' : `Show ${plural(repository.waiting.length - FEW, 'more', 'more')}` }}</button>
      </li>
    </ShippingSection>
    <DeployedPart :repository="repository" />
    <ReleasedPart :repository="repository" />
  </section>
</template>

<style scoped>
.repository {
  margin-top: 26px;
}
.repository__head {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 0 10px 6px 14px;
  border-bottom: 1px solid var(--rule);
}
.repository__name {
  margin: 0 0 0 6px;
  font-size: var(--fs-md);
  font-weight: var(--fw-medium);
}
.repository__branch {
  flex: 1;
  color: var(--ink-3);
  font-size: var(--fs-base);
}
.repository__more {
  padding: 2px 10px 2px 28px;
}
</style>
