<script setup lang="ts">
// What accepting work means in a workspace: the files that a person looks at
// before their changes land, and whether the commits say who accepted them.
import { ref, watch } from 'vue';
import type { Workspace } from '../api/types';
import AppSwitch from '../ui/AppSwitch.vue';

const props = defineProps<{ workspace: Workspace; /** What is being saved. */ busy: (part: string) => boolean }>();
const emit = defineEmits<{ save: [patch: { look_at: string[] } | { recorded: boolean }] }>();

// What was typed stays when the server does not take it.
const paths = ref('');
watch(() => props.workspace.look_at.join('\n'), (text) => { paths.value = text; }, { immediate: true });
const save = () => emit('save', { look_at: paths.value.split('\n') });
</script>

<template>
  <div class="card">
    <div class="rows">
      <label class="row accepting__paths">
        <span class="row-main">
          <span class="row-title">A person always looks at changes in</span>
          <span class="row-help">One path in each line, as in a .gitignore file. No automation accepts work that changes one of these files.</span>
        </span>
        <textarea v-model="paths" class="field" aria-label="A person always looks at changes in" :rows="Math.max(2, workspace.look_at.length + 1)" placeholder="migrations/&#10;*.sql" spellcheck="false" autocapitalize="off" @change="save" />
      </label>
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

<style scoped>
.accepting__paths {
  flex-wrap: wrap;
}
.accepting__paths > .field {
  flex: 1 1 100%;
  font-family: var(--font-mono);
  font-size: var(--fs-sm);
  resize: vertical;
}
</style>
