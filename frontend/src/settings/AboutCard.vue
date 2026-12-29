<script setup lang="ts">
// Which version runs, whether there is a newer one, and whose the program is.
import { computed } from 'vue';
import { useConfigStore } from '../stores/config';
import AppIcon from '../ui/AppIcon.vue';
import BrandMark from '../ui/BrandMark.vue';
import CommandLine from '../ui/CommandLine.vue';
import LoadState from '../ui/LoadState.vue';
import SettingsCard from '../ui/SettingsCard.vue';
import ChangedSetting from './ChangedSetting.vue';
import { useEnv } from './env';

const config = useConfigStore();
// The page can be older than the server, which was updated meanwhile.
const version = computed(() => {
  const is = config.server?.version ?? window.__WALLFACER__?.version;
  return is === 'dev' ? '' : is;
});
const newer = computed(() => config.server?.newer);
const { env, save } = useEnv();
/** Nothing is below the version before it is known whether there is a newer one, which would push it down. */
const known = computed(() => !!config.server || !!env.error.value);
</script>

<template>
  <SettingsCard title="Wallfacer">
    <template #icon><BrandMark :size="28" /></template>
    <div class="row"><span class="row-title">Version</span><span class="row-end">{{ version || 'Development build' }}</span></div>
    <template v-if="known">
      <div v-if="newer" class="row">
        <span class="row-main">
          <span class="about-newer">
            {{ newer.version }} is available
            <a class="link reach" :href="newer.page" target="_blank" rel="noopener noreferrer">What's new <AppIcon name="external" :size="12" /></a>
          </span>
          <template v-if="newer.command">
            <span class="row-help">Stop Wallfacer, run this command, then start it again.</span>
            <CommandLine :command="newer.command" />
          </template>
        </span>
      </div>
      <div class="row">
        <span class="row-title">Source</span>
        <a class="row-end link reach" href="https://github.com/changkun/wallfacer" target="_blank" rel="noopener noreferrer">github.com/changkun/wallfacer <AppIcon name="external" /></a>
      </div>
      <div class="row">
        <span class="row-title">License</span>
        <span class="row-end about-owner">MIT, © 2026 <a href="https://changkun.de" target="_blank" rel="noopener noreferrer" class="link reach">Changkun Ou</a></span>
      </div>
    </template>
    <LoadState v-if="version" v-slot="{ value }" :of="env" :lines="0" failed="The settings could not be loaded.">
      <ChangedSetting v-if="!value.look_for_updates" label="Updates" value="Off" title="Checks for a new version once a day" :reset="() => save({ look_for_updates: true })" />
    </LoadState>
  </SettingsCard>
</template>

<style scoped>
.row-end {
  font-size: var(--fs-base);
}
.about-newer {
  display: flex;
  flex-wrap: wrap;
  gap: 2px 12px;
  font-size: var(--fs-base);
}
.about-owner {
  gap: 4px;
}
</style>
