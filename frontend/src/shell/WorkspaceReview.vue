<script setup lang="ts">
// The files of a workspace that a person looks at before their changes land, and
// whether the commits record who approved them.
import { ref, watch } from 'vue';
import type { Workspace } from '../api/types';
import AppSwitch from '../ui/AppSwitch.vue';
import LinesField from '../ui/LinesField.vue';
import SettingsCard from '../ui/SettingsCard.vue';

const props = defineProps<{ workspace: Workspace; /** What is being saved. */ busy: (part: string) => boolean }>();
const emit = defineEmits<{ save: [patch: { look_at: string[] } | { recorded: boolean }] }>();

// What was typed stays when the server does not take it.
const paths = ref<string[]>([]);
watch(() => props.workspace.look_at.join('\n'), () => { paths.value = props.workspace.look_at; }, { immediate: true });
</script>

<template>
  <SettingsCard title="Review">
    <LinesField
      v-model="paths" label="Files" title="Changes to these wait for a person" placeholder="migrations/&#10;*.sql"
      @written="emit('save', { look_at: paths })"
    />
    <div class="row" title="Commits name who approved them">
      <span class="row-main"><span class="row-title">Approval</span></span>
      <AppSwitch id="record-approval" class="row-end" :on="workspace.recorded" label="Approval" hide-label :busy="busy('recorded')" @change="emit('save', { recorded: $event })" />
    </div>
  </SettingsCard>
</template>
