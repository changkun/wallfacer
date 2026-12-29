<script setup lang="ts">
import { computed } from 'vue';
import { storeToRefs } from 'pinia';
import SettingsCard from '../ui/SettingsCard.vue';
import { THEMES, usePrefsStore } from '../stores/prefs';
import AppSegments from '../ui/AppSegments.vue';
import PageFrame from '../ui/PageFrame.vue';
import { useAction } from '../ui/action';
import { useDialogStore } from '../ui/dialog';
import ComputerList from './ComputerList.vue';
import IdentityList from './IdentityList.vue';
import { useProfileStore } from './profile';

const profile = useProfileStore();
const dialog = useDialogStore();
const prefs = usePrefsStore();
const { theme } = storeToRefs(prefs);
const me = computed(() => profile.me!);

const renaming = useAction(async (name: string) => {
  await profile.ask('PATCH /api/me/profile', { body: { name } });
  await profile.loaded.reload();
}, { failed: 'The name was not changed.' });
async function rename() {
  const name = await dialog.prompt({ title: 'Change name', message: 'Name', initial: me.value.name, confirmLabel: 'Change' });
  if (name?.trim() && name !== me.value.name) await renaming.run(name);
}

const leaving = useAction(async () => {
  await profile.ask('DELETE /api/me/sessions');
  await profile.loaded.reload();
}, { failed: 'You were not signed out.' });
</script>

<template>
  <PageFrame v-if="profile.me" title="Account">
    <div class="cards">
      <SettingsCard title="Profile">
        <div class="row">
          <div class="row-main">
            <span class="row-title">{{ me.name }}</span>
            <span class="row-help">Display name</span>
          </div>
          <button type="button" class="btn quiet" :disabled="renaming.busy()" @click="rename">Change</button>
        </div>
        <div class="row">
          <span class="row-main row-title">Theme</span>
          <AppSegments label="Theme" :options="THEMES" compact :model-value="theme" @update:model-value="prefs.setTheme" />
        </div>
        <div class="row">
          <span class="row-main row-title">All browsers</span>
          <button type="button" class="btn quiet" aria-label="Sign out in all browsers" :disabled="leaving.busy()" @click="leaving.run()">Sign out</button>
        </div>
      </SettingsCard>
      <IdentityList />
      <ComputerList />
    </div>
  </PageFrame>
</template>

<style scoped>
.cards {
  display: grid;
  gap: 16px;
}
</style>
