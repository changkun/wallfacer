<script setup lang="ts">
// From where issues and errors come to the Inbox of a workspace, and what is done with them.
import { ref } from 'vue';
import type { Workspace } from '../../api/types';
import type { InboxSources } from '../../api/types.gen';
import { call } from '../../stores/call';
import { at } from '../../stores/openWorkspace';
import LoadState from '../../ui/LoadState.vue';
import { useResource } from '../../ui/resource';
import SettingsCard from '../../ui/SettingsCard.vue';
import InboxSource from './InboxSource.vue';

const props = defineProps<{ workspace: Workspace }>();
const within = () => at(props.workspace);
const asked = useResource((signal) => call('GET /inbox-sources', { signal, within: within() }));
/** What a change was answered with, which is newer than what was loaded. */
const changed = ref<InboxSources>();
</script>

<template>
  <LoadState :of="asked" failed="The sources could not be loaded.">
    <template #default="{ value }">
      <SettingsCard title="Inbox sources" bare>
        <InboxSource v-for="source in (changed ?? value).sources" :key="source.id" :source="source" :workspace="workspace" :held-by="(changed ?? value).held_by" @changed="changed = $event" />
      </SettingsCard>
    </template>
  </LoadState>
</template>
