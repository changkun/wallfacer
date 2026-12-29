<script setup lang="ts">
// A word about specs that are in the app, and the way to move them to their repository.
import { computed, ref } from 'vue';
import { useOpenWorkspaceStore } from '../stores/openWorkspace';
import SpecsFolder from './SpecsFolder.vue';

defineProps<{ repository: string }>();

const open = useOpenWorkspaceStore();
const workspace = computed(() => open.state?.workspace);
const asking = ref(false);
async function ask() {
  await open.load(); // a chat may have written specs since
  asking.value = true;
}
</script>

<template>
  <div class="move-specs">
    <span><slot /></span>
    <SpecsFolder v-if="asking && workspace" :workspace="workspace" :repository="repository" @close="asking = false" />
    <button v-else type="button" class="btn quiet lead" title="Move to repository" @click="ask">Move…</button>
  </div>
</template>

<style scoped>
.move-specs {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 6px 10px;
}
.move-specs > form {
  flex: 1 1 320px;
}
</style>
