<script setup lang="ts">
// Beside an open note: where it comes from, what there is to do, and what became of it.
import { computed, ref, watch } from 'vue';
import { RouterLink } from 'vue-router';
import { noteLink } from '../lib/links';
import { useNow } from '../lib/useNow';
import ProjectOf from '../projects/ProjectOf.vue';
import { useProjectsStore } from '../projects/projects';
import { eventTitle, eventWhen } from '../schedule/entries';
import { useTaskStore } from '../stores/tasks';
import { useOpenWorkspaceStore } from '../stores/openWorkspace';
import { useTeamStore } from '../team/team';
import { useAction } from '../ui/action';
import AppIcon from '../ui/AppIcon.vue';
import BecameItem from './BecameItem.vue';
import { isOpen } from './facts';
import ProposalItem from './ProposalItem.vue';
import { dismiss, type Note } from './server';
import { authorOf } from './shared';

const props = defineProps<{ note: Note }>();
const emit = defineEmits<{ change: [Note] }>();
const now = useNow();
const tasks = useTaskStore();
const workspace = useOpenWorkspaceStore();
const projects = useProjectsStore();
const team = useTeamStore();
const author = computed(() => authorOf(props.note, team));

watch(() => props.note.proposals.flatMap((p) => [p.task, p.same?.kind === 'task' ? p.same.id : '']), (ids) => {
  for (const id of ids) if (id) tasks.load(id).catch(() => { /* It stays unknown. */ });
}, { immediate: true });
const isGone = (id: string) => tasks.find(id) === null;

const event = computed(() => props.note.event);
const open = computed(() => props.note.proposals.filter((p) => isOpen(p, isGone)));
const became = computed(() => props.note.proposals.filter((p) => !p.dismissed && !isOpen(p, isGone)));
const dismissed = computed(() => props.note.proposals.filter((p) => p.dismissed));
/** A task that is made here is given to an agent at once. */
const startsAtOnce = computed(() => !!workspace.state?.automation.autoimplement);

const showDismissed = ref(false);
const restoring = useAction(async (id: string) => emit('change', await dismiss(props.note.id, id, false)), { failed: 'The proposal was not taken back.', key: (id) => id });
</script>

<template>
  <aside class="side" aria-label="About this note">
    <section v-if="event" aria-label="Comes from">
      <h3>Comes from</h3>
      <p class="side__event">{{ eventTitle(event) }}</p>
      <p class="side__about">{{ [eventWhen(event, now), event.place].filter(Boolean).join(' · ') }}</p>
    </section>
    <section v-if="note.people.length" aria-label="People">
      <h3>People</h3>
      <p>{{ note.people.join(', ') }}</p>
    </section>
    <section v-if="projects.several" aria-label="Project">
      <h3>Project</h3>
      <ProjectOf :project="note.project" :work="{ notes: [note.id] }" @moved="emit('change', { ...note, project: $event })" />
    </section>
    <section v-if="author" aria-label="Shared">
      <h3>Shared</h3>
      <p>{{ author }} shared it with {{ team.name }}</p>
      <p v-if="note.shared?.kept" class="side__about">Somebody else changed it at the same time as you. What you wrote is in <RouterLink class="link" :to="noteLink(note.shared.kept)">a note of its own</RouterLink>.</p>
    </section>
    <section v-if="open.length || dismissed.length" aria-label="To do">
      <h3>To do</h3>
      <p v-if="open.length && startsAtOnce" class="side__about">An agent may start on a task at once</p>
      <p v-if="!open.length" class="side__about">Nothing is left.</p>
      <ProposalItem v-for="p in open" :key="p.id" :note="note" :proposal="p" @change="emit('change', $event)" />
      <button v-if="dismissed.length" type="button" class="btn quiet at-edge side__more" :aria-expanded="showDismissed" @click="showDismissed = !showDismissed">
        {{ dismissed.length }} dismissed <AppIcon name="chevron-down" :size="12" />
      </button>
      <ul v-if="showDismissed">
        <li v-for="p in dismissed" :key="p.id">
          <span>{{ p.title }}</span>
          <button type="button" class="btn quiet" :aria-label="`Take back “${p.title}”`" :disabled="restoring.busy(p.id)" @click="restoring.run(p.id)">Take back</button>
        </li>
      </ul>
    </section>
    <section v-if="became.length" aria-label="Became">
      <h3>Became</h3>
      <BecameItem v-for="p in became" :key="p.id" :proposal="p" />
    </section>
  </aside>
</template>

<style scoped>
.side {
  display: flex;
  flex-direction: column;
  gap: 20px;
  min-width: 0;
  font-size: var(--fs-base);
  line-height: 1.5;
}
h3 {
  margin: 0 0 4px;
  color: var(--ink-3);
  font-size: var(--fs-sm);
  font-weight: var(--fw-medium);
}
p {
  margin: 0;
  overflow-wrap: anywhere;
}
.side__event {
  font-weight: var(--fw-medium);
}
.side__about {
  color: var(--ink-3);
  font-size: var(--fs-sm);
}
.side__more {
  margin-top: 6px;
}
ul {
  margin: 0;
  padding: 0;
  list-style: none;
}
li {
  display: flex;
  align-items: center;
  gap: 8px;
  color: var(--ink-3);
}
li > span {
  flex: 1;
  min-width: 0;
  overflow-wrap: anywhere;
}
</style>
