<script setup lang="ts">
// The versions of a repository on a line of time, the newest first, and over them which commit
// runs where. A tag starts work on GitHub, and a release is out only when that has ended, so
// the newest one shows how far it is.
import { computed, onScopeDispose } from 'vue';
import { call } from '../stores/call';
import LoadState from '../ui/LoadState.vue';
import { useResource } from '../ui/resource';
import { useWhileSeen } from '../ui/whileSeen';
import EnvironmentCards from './EnvironmentCards.vue';
import ReleaseEntry from './ReleaseEntry.vue';
import type { Repository } from './facts';
import KindLegend from './KindLegend.vue';
import { allKinds, huesOf, partsOf } from './kinds';

const props = defineProps<{ repository: Repository }>();
const EVERY_MS = 30_000;
const HOOKS_EVERY_MS = 3_000; // they run here
const newest = computed(() => props.repository.releases[0]?.tag ?? '');

// Its failure is not shown: the reason why GitHub says nothing is under Unreleased.
const started = useResource(async (signal) => {
  if (!newest.value || !props.repository.known_at) return [];
  return (await call('GET /shipping/runs', { query: { folder: props.repository.folder, tag: newest.value }, signal })).runs;
}, { reloadOn: [() => props.repository.known_at === null], forgetOn: [() => props.repository.folder, newest] });
const runs = computed(() => started.data.value ?? []);
const again = setInterval(() => {
  // What a tag starts appears a moment after it.
  const fresh = Date.now() - Date.parse(props.repository.releases[0]?.at ?? '') < 10 * 60_000;
  if (!document.hidden && (runs.value.some((r) => r.state === 'running') || (fresh && !runs.value.length))) void started.reload();
}, EVERY_MS);
onScopeDispose(() => { clearInterval(again); });

const hooked = useResource(async (signal) => (await call('GET /shipping/hooks', { query: { folder: props.repository.folder }, signal })).runs, { reloadOn: [newest], forgetOn: [() => props.repository.folder] });
const hooks = computed(() => hooked.data.value ?? []);
useWhileSeen(() => { if (hooks.value.some((r) => !r.outcome)) void hooked.reload(); }, HOOKS_EVERY_MS);

const hueOf = computed(() => huesOf(props.repository));
const legend = computed(() => partsOf(allKinds(props.repository.releases.map((r) => r.kinds)), hueOf.value));
const most = computed(() => Math.max(1, ...props.repository.releases.map((r) => r.commits)));
</script>

<template>
  <EnvironmentCards v-if="repository.deployed.length" :deployed="repository.deployed" />
  <LoadState v-if="hooked.error.value" :of="hooked" failed="The hooks after the releases could not be loaded." />
  <ol v-if="repository.releases.length" class="releases" aria-label="Releases">
    <ReleaseEntry
      v-for="release in repository.releases" :key="`${repository.folder} ${release.tag}`" :release="release" :folder="repository.folder" :runs="release.tag === newest ? runs : []"
      :hooks="hooks.filter((r) => r.version === release.tag)" @again="hooked.reload()"
      :hue-of="hueOf" :share="release.commits / most"
    />
  </ol>
  <KindLegend v-if="legend.length > 1" class="releases__kinds" :parts="legend" plain />
</template>

<style scoped>
.releases {
  display: grid;
  grid-template-columns: 27px auto auto auto minmax(0, 1fr) 24px auto;
  column-gap: 10px;
  margin: 0;
  padding: 0;
  list-style: none;
}
/* Below the bars that it explains. */
.releases__kinds {
  margin-top: 14px;
}
@media (max-width: 600px) {
  .releases {
    grid-template-columns: 27px auto auto minmax(0, 1fr) 24px auto;
  }
  .releases__kinds {
    display: none;
  }
}
</style>
