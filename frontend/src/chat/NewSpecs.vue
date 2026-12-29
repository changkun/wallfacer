<script setup lang="ts">
// The specs that were made with a message, as links. One that is gone since is left out.
import { computed } from 'vue';
import type { NewSpec } from '../api/types';
import { useSpecLink } from '../plan/useSpecLink';
import { useOpenWorkspaceStore } from '../stores/openWorkspace';
import { useSpecStore } from '../stores/specs';

const props = defineProps<{ specs: NewSpec[] }>();
const store = useSpecStore();
const link = useSpecLink();
const { folderName } = useOpenWorkspaceStore();
const there = computed(() => props.specs.flatMap(({ path, folder }) => store.find(path, folder) ?? []));
</script>

<template>
  <p v-for="spec in there" :key="spec.workspace + spec.path" class="new-spec">New spec: <RouterLink class="link" :to="link(spec.path, spec.workspace)">{{ spec.spec.title }}</RouterLink><template v-if="folderName(spec.workspace)"> in {{ folderName(spec.workspace) }}</template></p>
</template>

<style scoped>
.new-spec {
  margin: 0;
  overflow-wrap: anywhere;
  font-size: var(--fs-sm);
  color: var(--ink-3);
}
</style>
