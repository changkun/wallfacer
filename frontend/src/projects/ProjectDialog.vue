<script setup lang="ts">
// Names a project and says what should come out of it.
import { computed, ref, watch } from 'vue';
import { useAction } from '../ui/action';
import AppDialog from '../ui/AppDialog.vue';
import MarkdownField from '../ui/markdown/MarkdownField.vue';
import { FIRST, useProjectsStore } from './projects';

const projects = useProjectsStore();
const id = computed(() => projects.editing?.id);
const project = computed(() => (id.value === undefined ? undefined : projects.find(id.value)));

const name = ref('');
const goal = ref('');
const field = ref<HTMLElement | null>(null);
watch(() => projects.editing, () => {
  name.value = project.value?.name ?? '';
  goal.value = project.value?.goal ?? '';
}, { immediate: true });

const close = () => { projects.editing = null; };
const saving = useAction(async () => {
  const now = { name: name.value.trim(), goal: goal.value.trim() };
  await (id.value === undefined ? projects.create(now) : projects.change(id.value, now));
}, { failed: 'The project was not saved.', inline: true });
const shutting = useAction((closed: boolean) => projects.change(id.value!, { closed }), { failed: 'The project was not changed.', inline: true });
const busy = computed(() => saving.busy() || shutting.busy());

async function save() {
  if (name.value.trim() && !busy.value && await saving.run()) close();
}
async function shut(closed: boolean) {
  if (await shutting.run(closed)) close();
}
</script>

<template>
  <AppDialog :open="!!projects.editing" :title="project ? 'Edit the project' : 'New project'" :initial-focus="() => field" @close="close">
    <form id="project" class="project" @submit.prevent="save">
      <label class="project__part"><span>Name</span><input ref="field" v-model="name" type="text" class="field" maxlength="80" autocomplete="off"></label>
      <div class="project__part">
        <span>What should come out of it</span>
        <MarkdownField v-model="goal" :rows="3" small label="What should come out of it" placeholder="Its agents read this" />
      </div>
    </form>
    <template #foot>
      <button v-if="project?.closed" type="button" class="btn ghost" :disabled="busy" @click="shut(false)">Open again</button>
      <button v-else-if="project && project.id !== FIRST" type="button" class="btn ghost" :disabled="busy" @click="shut(true)">Close the project</button>
      <p class="project__error" role="alert">{{ saving.error.value || shutting.error.value }}</p>
      <button type="submit" form="project" class="btn" :disabled="!name.trim() || busy">{{ busy ? 'Saving…' : project ? 'Save' : 'Add the project' }}</button>
    </template>
  </AppDialog>
</template>

<style scoped>
.project {
  display: flex;
  flex-direction: column;
  gap: 14px;
  /* Room for the ring around the first field. */
  padding-top: 3px;
}
.project__part {
  display: flex;
  flex-direction: column;
  gap: 5px;
}
.project__part > span {
  font-size: var(--fs-sm);
  font-weight: var(--fw-medium);
  color: var(--ink-2);
}
.project__error {
  flex: 1;
  margin: 0;
  color: var(--err-ink);
}
</style>
