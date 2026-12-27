<script setup lang="ts">
// The rules of an organization. An owner writes them, and everybody reads them. They go out
// with a press and not while they are written, because they hold for others at once.
import { computed, ref } from 'vue';
import type { OrganizationRules, TeamRules } from '../api/types';
import RuleList from '../rules/RuleList.vue';
import { about, NO_RULES, sentences, tidy } from '../rules/words';
import LoadState from '../ui/LoadState.vue';
import SettingsCard from '../ui/SettingsCard.vue';
import { useAction } from '../ui/action';
import { useResource } from '../ui/resource';
import { useWhileSeen } from '../ui/whileSeen';
import { useProfileStore } from './profile';
import RuledComputers from './RuledComputers.vue';
import RulesForm from './RulesForm.vue';
import SpendingCard from './SpendingCard.vue';

const props = defineProps<{ org: string; organization: string; owner: boolean }>();

const profile = useProfileStore();
const address = `/api/o/${props.org}/rules`;
const answer = useResource((signal) => profile.ask<OrganizationRules>('GET', address, undefined, signal));
// The computers take the rules one after the other.
useWhileSeen(answer.reload, 15_000);

/** What an owner has written and nobody else sees yet, with the number of the rules that it was made of. */
const draft = ref<{ number: number; rules: TeamRules } | null>(null);
const said = computed(() => answer.data.value?.rules ?? NO_RULES);
const written = computed(() => draft.value?.rules ?? said.value);
const isNew = computed(() => JSON.stringify(tidy(written.value)) !== JSON.stringify(tidy(said.value)));
const write = (rules: TeamRules) => { draft.value = { number: draft.value?.number ?? answer.data.value!.number, rules }; };

const saving = useAction(async () => {
  await profile.ask('PUT', address, { number: draft.value!.number, rules: tidy(written.value) });
  await answer.reload();
  draft.value = null;
}, { failed: 'The rules were not changed.' });

</script>

<template>
  <div>
    <LoadState :of="answer" failed="The rules could not be loaded.">
      <template #default="{ value }">
        <p v-if="owner" class="about lead">
          Wallfacer holds the rules on the computers of the members, which keeps mistakes out. What nobody must be able to do, forbid at the host of the repository as well.
          In the settings of a workspace each rule says whether GitHub holds it, too.
        </p>
        <template v-if="owner">
          <RulesForm :rules="written" @change="write" />
          <div v-if="isNew" class="card unsaved">
            <span class="state">Nobody follows your changes yet.</span>
            <button type="button" class="btn quiet" :disabled="saving.busy()" @click="draft = null">Discard</button>
            <button type="button" class="btn" :disabled="saving.busy()" @click="saving.run()">Put in force</button>
          </div>
        </template>
        <SettingsCard v-else title="Rules">
          <template v-if="sentences(value.rules).length">
            <p class="row row-help about">An owner has said this about {{ about(value.rules) }}. It holds on the board of each workspace with one of these repositories.</p>
            <RuleList :rules="value.rules" />
          </template>
          <p v-else class="row row-help about">{{ organization }} has no rules.</p>
        </SettingsCard>
        <SpendingCard v-if="value.rules.repositories.length && !value.rules.spending_hidden" :org="org" :organization="organization" :owner="owner" :limit="value.rules.month_cost_usd" />
        <RuledComputers v-if="value.number" :computers="value.computers" :all="owner" />
      </template>
    </LoadState>
  </div>
</template>

<style scoped>
.about {
  margin: 0;
}
.lead {
  color: var(--ink-3);
  font-size: var(--fs-sm);
  line-height: 1.45;
}
/* Below the window's edge nobody would see that something is left to do. */
.unsaved {
  position: sticky;
  bottom: 12px;
  z-index: 1;
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 9px 14px;
  box-shadow: var(--sh-pop);
}
.state {
  flex: 1;
  color: var(--ink-3);
  font-size: var(--fs-sm);
}
</style>
