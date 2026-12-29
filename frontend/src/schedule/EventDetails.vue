<script setup lang="ts">
// An event beside the list: when and where it is, who comes, the way into its call,
// and what should happen.
import { computed, onMounted, ref } from 'vue';
import { RouterLink, useRouter } from 'vue-router';
import type { Calendar, PlannedEvent } from '../api/types';
import { ANSWER, TASK_STATUS } from '../lib/labels';
import { noteLink, taskLink } from '../lib/links';
import { noteOf } from '../notes/server';
import { useTaskStore } from '../stores/tasks';
import { taskName } from '../task/dependencies';
import { useAction } from '../ui/action';
import AppIcon from '../ui/AppIcon.vue';
import StateGlyph from '../ui/StateGlyph.vue';
import type { Reach } from './changes';
import { colorOf, eventTitle, eventWhen, startedAt } from './entries';
import EventActions from './EventActions.vue';
import EventElsewhere from './EventElsewhere.vue';
import PlanField from './PlanField.vue';

const props = defineProps<{ event: PlannedEvent; calendar?: Calendar; now: number }>();
const emit = defineEmits<{ close: []; edit: [Reach]; changed: [] }>();

// On a narrow page the event is above the list, which can be far away from the entry.
const box = ref<HTMLElement>();
onMounted(() => box.value?.scrollIntoView({ block: 'nearest' }));

const title = computed(() => eventTitle(props.event));
const isAddress = (text = '') => /^https?:\/\/\S+$/.test(text);

// Nothing can happen any more at one that is over, unless it takes place again.
const comes = computed(() => !!props.event.occurrence || Date.parse(props.event.end) > props.now);

const tasks = useTaskStore();
const task = computed(() => startedAt(props.event, tasks.tasks));

const router = useRouter();
const noting = useAction(async () => router.push(noteLink((await noteOf(props.event)).id)), { failed: 'The note was not opened.' });

const repeats = computed(() => (props.event.occurrence ? 'Repeats' : ''));
</script>

<template>
  <aside ref="box" class="event" :aria-label="title">
    <header class="event__head">
      <h2 class="event__title">{{ title }}</h2>
      <EventActions :event="event" @edit="emit('edit', $event)" @deleted="emit('changed'); emit('close')" />
      <button type="button" class="icon-btn sm" title="Close" aria-label="Close event" @click="emit('close')"><AppIcon name="close" :size="14" /></button>
    </header>
    <ul class="event__facts">
      <li title="When"><AppIcon name="routines" :size="13" /> {{ eventWhen(event, now) }}</li>
      <li v-if="repeats" title="Repeats"><AppIcon name="refresh" :size="13" /> {{ repeats }}</li>
      <li v-if="event.place" title="Location">
        <AppIcon name="pin" :size="13" /> <a v-if="isAddress(event.place)" :href="event.place" target="_blank" rel="noopener noreferrer">{{ event.place }}</a><template v-else>{{ event.place }}</template>
      </li>
      <li title="Calendar"><span class="event__dot" :style="{ '--of': calendar && colorOf(calendar) }" /> {{ calendar?.name ?? 'Unknown calendar' }}</li>
    </ul>
    <div class="event__ways">
      <a v-if="event.call" class="btn" :href="event.call" target="_blank" rel="noopener noreferrer"><AppIcon name="call" :size="14" /> Join call</a>
      <button type="button" class="btn ghost" :disabled="noting.busy()" @click="noting.run()"><AppIcon name="notes" :size="14" /> Open note</button>
    </div>
    <PlanField v-if="comes" :key="`${event.uid}/${event.occurrence}`" :event="event" :started="!!task" @saved="emit('changed')" />
    <section v-if="task" aria-label="Task">
      <h3 class="event__label">Task</h3>
      <RouterLink class="card event__task" :to="taskLink(task.id)">
        <StateGlyph :glyph="TASK_STATUS[task.status].glyph" :label="TASK_STATUS[task.status].label" :size="14" />
        <span>{{ taskName(task) }}</span>
      </RouterLink>
    </section>
    <section v-if="event.people?.length" aria-label="People">
      <h3 class="event__label">People</h3>
      <ul class="event__people">
        <li v-for="p in event.people" :key="p.email ?? p.name" :class="{ out: p.answer === 'declined' }">
          <span>{{ p.name || p.email }}{{ p.me ? ' (you)' : '' }}</span>
          <span v-if="p.answer" class="event__answer">{{ ANSWER[p.answer] }}</span>
        </li>
      </ul>
    </section>
    <p v-if="event.text" class="event__text">{{ event.text }}</p>
    <EventElsewhere :event="event" :calendar="calendar" />
  </aside>
</template>

<style scoped>
.event {
  display: flex;
  flex-direction: column;
  gap: 14px;
  scroll-margin: 16px;
  padding: 14px 16px 16px;
  border: 1px solid var(--rule);
  border-radius: var(--r-lg);
  background: var(--bg-card);
}
.event__head {
  display: flex;
  align-items: flex-start;
  gap: 2px;
}
.event__title {
  flex: 1;
  min-width: 0;
  margin: 1px 0 0;
  font-size: var(--fs-md);
  font-weight: var(--fw-medium);
  overflow-wrap: anywhere;
}
.event__facts {
  display: flex;
  flex-direction: column;
  gap: 5px;
  margin: 0;
  padding: 0;
  list-style: none;
  font-size: var(--fs-base);
  color: var(--ink-2);
}
.event__facts > li {
  display: flex;
  align-items: center;
  gap: 8px;
  overflow-wrap: anywhere;
}
.event__facts :is(svg, .event__dot) {
  flex: none;
  color: var(--ink-3);
}
.event__dot {
  width: 9px;
  height: 9px;
  margin: 0 2px;
  border-radius: 50%;
  background: var(--of, var(--ink-4));
}
.event__ways {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
}
.event__label {
  margin: 0 0 4px;
  font-size: var(--fs-sm);
  font-weight: var(--fw-medium);
  color: var(--ink-3);
}
.event__task {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 8px 12px;
  font-size: var(--fs-base);
  color: var(--ink);
  text-decoration: none;
  overflow-wrap: anywhere;
}
.event__task:hover {
  background: var(--bg-hover);
}
.event__people {
  max-height: 180px;
  margin: 0;
  padding: 0;
  overflow-y: auto;
  list-style: none;
  font-size: var(--fs-base);
}
.event__people > li {
  display: flex;
  justify-content: space-between;
  gap: 10px;
  padding: 2px 0;
}
.event__people > .out > span:first-child {
  color: var(--ink-3);
  text-decoration: line-through;
}
.event__answer {
  flex: none;
  font-size: var(--fs-sm);
  color: var(--ink-3);
}
.event__text {
  max-height: 260px;
  margin: 0;
  overflow-y: auto;
  font-size: var(--fs-sm);
  line-height: 1.5;
  white-space: pre-wrap;
  overflow-wrap: anywhere;
  color: var(--ink-2);
}
</style>
