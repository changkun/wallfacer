<script setup lang="ts">
// What the agents of a workspace may do by themselves.
import type { Workspace } from '../../api/types';
import NumberSetting from '../NumberSetting.vue';
import { useWorkspacesStore } from '../../stores/workspaces';
import AppSwitch from '../../ui/AppSwitch.vue';
import SettingsCard from '../../ui/SettingsCard.vue';
import { useSaving } from './saving';

const props = defineProps<{ workspace: Workspace }>();
const workspaces = useWorkspacesStore();
const { save, busy } = useSaving(() => props.workspace);
const limit = (n: number | null) => workspaces.update(props.workspace.id, { max_turns_alone: n });
</script>

<template>
  <SettingsCard title="Agents">
    <NumberSetting
      label="Unattended turns" title="Turns in a row before a task waits for you" :value="workspace.max_turns_alone" :min="0" zero="No limit" fallback="5"
      :save="limit" :clear="() => limit(null)"
    />
    <div class="row">
      <span class="row-main"><span class="row-title">Read notes</span></span>
      <AppSwitch class="row-end" :on="!workspace.notes_hidden" label="Read notes" hide-label :busy="busy('notes_hidden')" @change="save({ notes_hidden: !$event })" />
    </div>
  </SettingsCard>
</template>
