<script setup lang="ts">
// What accepting work means in a workspace: the files that a person looks at
// before their changes land, and whether the commits say who accepted them.
import { ref, watch } from 'vue';
import type { Workspace } from '../api/types';
import AppSwitch from '../ui/AppSwitch.vue';
import LinesField from '../ui/LinesField.vue';

const props = defineProps<{ workspace: Workspace; /** What is being saved. */ busy: (part: string) => boolean }>();
const emit = defineEmits<{ save: [patch: { look_at: string[] } | { recorded: boolean }] }>();

// What was typed stays when the server does not take it.
const paths = ref<string[]>([]);
watch(() => props.workspace.look_at.join('\n'), () => { paths.value = props.workspace.look_at; }, { immediate: true });
</script>

<template>
  <div class="card">
    <div class="rows">
      <LinesField
        v-model="paths" label="Files a person must review" placeholder="migrations/&#10;*.sql"
        help="Changes to these files are never accepted automatically. One path per line, as in .gitignore." @written="emit('save', { look_at: paths })"
      />
      <div class="row">
        <span class="row-main">
          <span class="row-title">Record approval in commits</span>
          <span class="row-help">Adds the task, who accepted it, and its tests and reviews to the commit message.</span>
        </span>
        <span class="row-end">
          <AppSwitch :on="workspace.recorded" label="Record approval in commits" hide-label :busy="busy('recorded')" @change="emit('save', { recorded: $event })" />
        </span>
      </div>
    </div>
  </div>
</template>
