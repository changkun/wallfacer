<script setup lang="ts">
// The links with which others can join. A link is shown when it is made and
// never again, because the server keeps no copy of it.
import { ref } from 'vue';
import type { Invitation } from '../api/types';
import { t } from '../i18n';
import { date } from '../lib/format';
import SettingsCard from '../ui/SettingsCard.vue';
import AppIcon from '../ui/AppIcon.vue';
import CopyButton from '../ui/CopyButton.vue';
import LoadState from '../ui/LoadState.vue';
import { useAction } from '../ui/action';
import { useResource } from '../ui/resource';
import { useProfileStore } from './profile';

const props = defineProps<{ org: string }>();

const profile = useProfileStore();
const invitations = useResource((signal) => profile.ask('GET /api/o/{org}/invitations', { org: props.org, signal }));

const made = ref<Invitation | null>(null);
const inviting = useAction(async () => {
  made.value = await profile.ask('POST /api/o/{org}/invitations', { org: props.org });
  await invitations.reload();
}, { failed: t('The link was not created.') });

const withdrawing = useAction(async (i: Invitation) => {
  await profile.ask('DELETE /api/o/{org}/invitations/{id}', { org: props.org, id: i.id });
  if (made.value?.id === i.id) made.value = null;
  await invitations.reload();
}, { failed: t('The invitation was not revoked.'), key: (i) => i.id });
</script>

<template>
  <SettingsCard title="Invitations">
    <template #state>
      <button type="button" class="btn quiet" aria-label="New invitation" :disabled="inviting.busy()" @click="inviting.run()"><AppIcon name="add" :size="12" />New</button>
    </template>
    <div v-if="made?.link" class="row made">
      <div class="row-main">
        <span class="row-title">New link</span>
        <span class="row-help">For one person. It is not shown again.</span>
        <div class="made-link">
          <input class="field" readonly :value="made.link" aria-label="Invitation link" @focus="($event.target as HTMLInputElement).select()">
          <CopyButton :text="made.link" label="Copy link" word />
        </div>
      </div>
    </div>
    <LoadState :of="invitations" failed="The invitations could not be loaded." :is-empty="(list) => !list.length">
      <template #default="{ value }">
        <div v-for="i in value" :key="i.id" class="row">
          <div class="row-main in-line">
            <span class="row-title">From {{ i.by }}</span>
            <span class="row-help">{{ date(i.created) }} · Expires {{ date(i.ends) }}</span>
          </div>
          <button type="button" class="btn quiet danger" :disabled="withdrawing.busy(i.id)" @click="withdrawing.run(i)">Revoke</button>
        </div>
      </template>
      <template #empty><p class="row row-help none">No open invitations.</p></template>
    </LoadState>
  </SettingsCard>
</template>

<style scoped>
.made-link {
  display: flex;
  align-items: center;
  gap: 6px;
  margin-top: 4px;
}
.none {
  margin: 0;
}
</style>
