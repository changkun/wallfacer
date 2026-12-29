<script setup lang="ts">
// How work gets to a release in the organization. An owner writes it, and it is proposed to the members in the
// workspaces that share a board here. It goes out with a press and not while it is written,
// because others are asked to follow it.
import { computed, ref } from 'vue';
import type { SuggestedShipping } from '../api/types.gen';
import { same } from '../shipping/choices';
import ShipFlow from '../shipping/ShipFlow.vue';
import LoadState from '../ui/LoadState.vue';
import SettingsCard from '../ui/SettingsCard.vue';
import { useAction } from '../ui/action';
import { useResource } from '../ui/resource';
import { useProfileStore } from './profile';

const props = defineProps<{ org: string; organization: string; owner: boolean }>();

const profile = useProfileStore();
const answer = useResource((signal) => profile.ask('GET /api/o/{org}/shipping', { org: props.org, signal }));
const proposed = computed(() => answer.data.value?.shipping ?? null);

/** What the owner has written and nobody else sees yet. */
const draft = ref<SuggestedShipping | null>(null);
const written = computed<SuggestedShipping>(() => draft.value ?? proposed.value ?? { land: 'pull', check: '', release: 'none', command: '' });
const isNew = computed(() => !proposed.value || !same(written.value, proposed.value) || written.value.check !== proposed.value.check);

const proposing = useAction(async (shipping: SuggestedShipping | null) => {
  // What is no longer proposed stays in the fields, so that it can be proposed again.
  const kept = shipping ? null : written.value;
  await profile.ask('PUT /api/o/{org}/shipping', { org: props.org, body: { shipping } });
  await answer.reload();
  draft.value = kept;
}, { failed: 'The suggestion was not saved.' });
</script>

<template>
  <SettingsCard title="Merge and release">
    <LoadState :of="answer" :lines="1" failed="The setup could not be loaded.">
      <template v-if="owner">
        <div class="row">
          <div class="row-main">
            <ShipFlow :shipping="written" :check="written.check" :of="organization" proposed @change="draft = { ...written, ...$event }" @check="draft = { ...written, check: $event }" />
          </div>
        </div>
        <p class="row row-help about">
          Members see this on the Shipping page of workspaces with a team board, and choose whether to use it.
        </p>
      </template>
      <div v-else-if="proposed" class="row">
        <div class="row-main">
          <ShipFlow :shipping="proposed" :check="proposed.check || undefined" :of="organization" fixed />
          <span class="row-help">Available on the Shipping page of workspaces with a team board.</span>
        </div>
      </div>
      <p v-else class="row row-help about">No suggestion yet.</p>
    </LoadState>
    <template v-if="owner && answer.data.value" #foot>
      <span class="standing">{{ !proposed ? 'Not suggested' : isNew ? 'Unsaved changes' : 'Suggested to members' }}</span>
      <button v-if="proposed" type="button" class="btn quiet" :disabled="proposing.busy()" @click="proposing.run(null)">Remove</button>
      <button v-if="isNew" type="button" class="btn quiet lead" :disabled="proposing.busy()" @click="proposing.run(written)">Suggest to members</button>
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
