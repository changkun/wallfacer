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
        v-model="paths" label="A person always looks at changes in" placeholder="migrations/&#10;*.sql"
        help="One path in each line, as in a .gitignore file. No automation accepts work that changes one of these files." @written="emit('save', { look_at: paths })"
      />
      <div class="row">
        <span class="row-main">
          <span class="row-title">Commits say who accepted the work</span>
          <span class="row-help">With the task, and what had tested and reviewed it. Everybody who can read the repository sees it.</span>
        </span>
        <span class="row-end">
          <AppSwitch :on="workspace.recorded" label="Commits say who accepted the work" hide-label :busy="busy('recorded')" @change="emit('save', { recorded: $event })" />
        </span>
      </div>
    </div>
  </div>
</template>
