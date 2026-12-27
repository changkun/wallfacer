<script setup lang="ts">
// How the organization ships. An owner writes it, and it is proposed to the members in the
// workspaces that share a board here. It goes out with a press and not while it is written,
// because others are asked to follow it.
import { computed, ref } from 'vue';
import type { OrganizationShipping } from '../api/types';
import type { Shipping } from '../api/types.gen';
import { same, sentence } from '../shipping/choices';
import ShippingSentence from '../shipping/ShippingSentence.vue';
import LoadState from '../ui/LoadState.vue';
import SettingsCard from '../ui/SettingsCard.vue';
import { useAction } from '../ui/action';
import { useResource } from '../ui/resource';
import { useProfileStore } from './profile';

const props = defineProps<{ org: string; organization: string; owner: boolean }>();

const profile = useProfileStore();
const address = `/api/o/${props.org}/shipping`;
const answer = useResource((signal) => profile.ask<OrganizationShipping>('GET', address, undefined, signal));
const proposed = computed(() => answer.data.value?.shipping ?? null);

/** What the owner has written and nobody else sees yet. */
const draft = ref<Shipping | null>(null);
const written = computed<Shipping>(() => draft.value ?? proposed.value ?? { land: 'pull', check: '', release: 'none', command: '' });
const isNew = computed(() => !proposed.value || !same(written.value, proposed.value));

const proposing = useAction(async (shipping: Shipping | null) => {
  // What is no longer proposed stays in the fields, so that it can be proposed again.
  const kept = shipping ? null : written.value;
  await profile.ask('PUT', address, { shipping });
  await answer.reload();
  draft.value = kept;
}, { failed: 'The proposal was not changed.' });
</script>

<template>
  <SettingsCard title="How work ships">
    <LoadState :of="answer" :lines="1" failed="How work ships could not be loaded.">
      <template v-if="owner">
        <div class="row">
          <div class="row-main">
            <ShippingSentence :shipping="written" :of="organization" proposed @change="draft = $event" />
          </div>
        </div>
        <p class="row row-help about">
          Members are offered this in the workspaces with a board of the team. Nothing changes until they take it, and commands run on their computers.
        </p>
      </template>
      <div v-else-if="proposed" class="row">
        <div class="row-main">
          <span class="row-title">{{ sentence(proposed) }}</span>
          <span class="row-help">You are offered this under Shipping, in the settings of each workspace with a board of the team.</span>
        </div>
      </div>
      <p v-else class="row row-help about">No owner has said how work ships in {{ organization }}.</p>
    </LoadState>
    <template v-if="owner && answer.data.value" #foot>
      <span class="standing">{{ !proposed ? 'Not proposed' : isNew ? 'Changed, not proposed yet' : 'Proposed' }}</span>
      <button v-if="proposed" type="button" class="btn quiet" :disabled="proposing.busy()" @click="proposing.run(null)">Stop proposing it</button>
      <button v-if="isNew" type="button" class="btn quiet lead" :disabled="proposing.busy()" @click="proposing.run(written)">Propose it</button>
    </template>
  </SettingsCard>
</template>

<style scoped>
.about {
  margin: 0;
}
.standing {
  flex: 1;
  color: var(--ink-3);
  font-size: var(--fs-sm);
}
</style>
