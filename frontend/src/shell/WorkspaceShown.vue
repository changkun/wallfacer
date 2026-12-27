<script setup lang="ts">
// Whether the organization whose server this computer has joined sees the workspace on
// its board. Without such a server there is nobody to show it to, and nothing to choose.
import { api } from '../api/client';
import type { CoordinationStatus } from '../api/types';
import AppSwitch from '../ui/AppSwitch.vue';
import LoadState from '../ui/LoadState.vue';
import { useResource } from '../ui/resource';

defineProps<{ shown: boolean; busy: boolean }>();
defineEmits<{ show: [boolean] }>();

const joined = useResource(async (signal) => (await api<CoordinationStatus>('GET', '/api/coordination/status', undefined, signal)).joined ?? null);
</script>

<template>
  <div v-if="joined.data.value || joined.error.value" class="row">
    <LoadState v-slot="{ value }" :of="joined" failed="Whether you can show this workspace to others could not be loaded.">
      <template v-if="value">
        <span class="row-main">
          <span class="row-title">Show it to {{ value.organization }}</span>
          <span class="row-help">Members who can read all of its repositories see its name, and the title, the state and the pull requests of each task. Nobody does while a folder has no address at a host such as GitHub. Prompts, results and files stay on this computer.</span>
        </span>
        <span class="row-end">
          <AppSwitch :on="shown" :label="`Show it to ${value.organization}`" hide-label :busy="busy" @change="$emit('show', $event)" />
        </span>
      </template>
    </LoadState>
  </div>
</template>
