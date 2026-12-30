<script setup lang="ts">
// Names a project and says what should come out of it. In a team that is up to whoever leads it,
// and the others read it.
import { computed, ref, watch } from 'vue';
import { useRouter } from 'vue-router';
import { t } from '../i18n';
import { projectLink } from '../lib/links';
import { useAction } from '../ui/action';
import AppDialog from '../ui/AppDialog.vue';
import AppSelect from '../ui/AppSelect.vue';
import MarkdownField from '../ui/markdown/MarkdownField.vue';
import MarkdownText from '../ui/MarkdownText.vue';
import { titleOf } from '../team/board';
import { leadOf, mayChangeProject } from '../team/rights';
import { useTeamStore } from '../team/team';
import { FIRST, useProjectsStore } from './projects';

const router = useRouter();
const projects = useProjectsStore();
const id = computed(() => projects.editing?.id);
const project = computed(() => (id.value === undefined ? undefined : projects.find(id.value)));

const team = useTeamStore();
const view = computed(() => team.board?.view);
const mayChange = computed(() => !view.value || id.value === undefined || mayChangeProject(view.value, id.value));
/** Who leads it, where that can be somebody else. */
const leads = computed(() => (view.value && id.value && view.value.projects.some((p) => p.id === id.value) ? leadOf(view.value, id.value) : ''));
const people = computed(() => view.value?.people.filter((p) => p.sees || p.id === leads.value).map((p) => ({ value: p.id, label: titleOf(view.value!, p.id) })) ?? []);

const lead = ref('');
const name = ref('');
const goal = ref('');
const field = ref<HTMLElement | null>(null);
watch(() => projects.editing, () => {
  name.value = project.value?.name ?? '';
  goal.value = project.value?.goal ?? '';
  lead.value = leads.value;
}, { immediate: true });

const close = () => { projects.editing = null; };
const saving = useAction(async () => {
  const now = { name: name.value.trim(), goal: goal.value.trim() };
  if (id.value === undefined) {
    const made = await projects.create(now);
    // Work begins on its page.
    void router.push(projectLink(made));
    return;
  }
  await projects.change(id.value, now);
  if (leads.value && lead.value !== leads.value) await projects.handOn(id.value, lead.value);
}, { failed: t('The project was not saved.'), inline: true });
const shutting = useAction((closed: boolean) => projects.change(id.value!, { closed }), { failed: t('The project was not changed.'), inline: true });
const busy = computed(() => saving.busy() || shutting.busy());

async function save() {
  if (name.value.trim() && !busy.value && await saving.run()) close();
}
async function shut(closed: boolean) {
  if (await shutting.run(closed)) close();
}
</script>

<template>
  <AppDialog :open="!!projects.editing" :title="!project ? t('New project') : mayChange ? t('Edit project') : project.name" :initial-focus="() => field" @close="close">
    <div v-if="project && !mayChange" class="project">
      <p v-if="leads" class="project__lead">Lead: {{ titleOf(view!, leads) }}</p>
      <MarkdownText v-if="project.goal" :text="project.goal" />
      <p v-else class="project__lead">No goal set.</p>
    </div>
    <form v-else id="project" class="project" @submit.prevent="save">
      <label class="project__part"><span>Name</span><input ref="field" v-model="name" type="text" class="field" maxlength="80" autocomplete="off"></label>
      <div class="project__part">
        <span title="Shared with agents">Goal</span>
        <MarkdownField v-model="goal" :rows="3" small label="Goal" placeholder="Export the week as CSV and PDF" />
      </div>
      <div v-if="leads" class="project__part">
        <span>Lead</span>
        <AppSelect v-model="lead" :options="people" aria-label="Lead" />
      </div>
    </form>
    <template v-if="mayChange" #foot>
      <button v-if="project?.closed" type="button" class="btn ghost" :disabled="busy" @click="shut(false)">Reopen</button>
      <button v-else-if="project && project.id !== FIRST" type="button" class="btn ghost" :disabled="busy" @click="shut(true)">Close project</button>
      <p class="project__error" role="alert">{{ saving.error.value || shutting.error.value }}</p>
      <button type="submit" form="project" class="btn" :disabled="!name.trim() || busy">{{ busy ? t('Saving…') : project ? t('Save') : t('Create') }}</button>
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
.project__lead {
  margin: 0;
  color: var(--ink-2);
}
.project__error {
  flex: 1;
  margin: 0;
  color: var(--err-ink);
}
</style>
