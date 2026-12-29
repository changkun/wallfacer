<script setup lang="ts">
// What is in an open event: the way into its call and to its note, what agents do before,
// during and after it, and then where it is, who comes and what is written there.
import { computed, ref } from 'vue';
import { RouterLink, useRouter } from 'vue-router';
import type { Calendar, PlannedEvent } from '../api/types';
import { ANSWER, TASK_STATUS } from '../lib/labels';
import { noteLink, taskLink } from '../lib/links';
import { noteOf } from '../notes/server';
import { useTaskStore } from '../stores/tasks';
import { taskName } from '../task/dependencies';
import { useAction } from '../ui/action';
import AppIcon from '../ui/AppIcon.vue';
import PersonMark from '../ui/PersonMark.vue';
import StateGlyph from '../ui/StateGlyph.vue';
import { colorOf, startedAt } from './entries';
import EventElsewhere from './EventElsewhere.vue';
import PlanField from './PlanField.vue';

const props = defineProps<{ event: PlannedEvent; calendar?: Calendar; now: number }>();
const emit = defineEmits<{ changed: [] }>();

/** Calendars also give the address of the call as the place, for which there is Join. */
const place = computed(() => (props.event.place === props.event.call ? undefined : props.event.place));
const isAddress = (text = '') => /^https?:\/\/\S+$/.test(text);

// Nothing can happen any more at one that is over, unless it takes place again.
const comes = computed(() => !!props.event.occurrence || Date.parse(props.event.end) > props.now);

// An invitation can have a hundred people, and a page about how to dial in.
const FEW = 6;
const SHORT = 400;
const everybody = ref(false);
const wholeText = ref(false);
const people = computed(() => {
  const all = props.event.people ?? [];
  return everybody.value ? all : all.slice(0, FEW);
});
const text = computed(() => {
  const all = props.event.text ?? '';
  return wholeText.value || all.length <= SHORT ? all : `${all.slice(0, SHORT).trimEnd()}…`;
});

const tasks = useTaskStore();
const task = computed(() => startedAt(props.event, tasks.tasks));

const router = useRouter();
const noting = useAction(async () => router.push(noteLink((await noteOf(props.event)).id)), { failed: 'The note was not opened.' });
</script>

<template>
  <div class="event">
    <div class="event__ways">
      <a v-if="event.call" class="btn" :href="event.call" target="_blank" rel="noopener noreferrer"><AppIcon name="call" :size="14" /> Join</a>
      <button type="button" class="btn ghost" aria-label="Open note" :disabled="noting.busy()" @click="noting.run()"><AppIcon name="notes" :size="14" /> Note</button>
    </div>
    <PlanField v-if="comes" :key="`${event.uid}/${event.occurrence}`" :event="event" :started="!!task" @saved="emit('changed')" />
    <section v-if="task" aria-label="Task">
      <h3 class="event__label">Task</h3>
      <RouterLink class="card event__task" :to="taskLink(task.id)">
        <StateGlyph :glyph="TASK_STATUS[task.status].glyph" :label="TASK_STATUS[task.status].label" :size="14" />
        <span>{{ taskName(task) }}</span>
      </RouterLink>
    </section>
    <ul class="event__facts">
      <li v-if="place" title="Location">
        <AppIcon name="pin" :size="13" /> <a v-if="isAddress(place)" class="reach" :href="place" target="_blank" rel="noopener noreferrer">{{ place }}</a><template v-else>{{ place }}</template>
      </li>
      <li title="Calendar"><span class="event__dot" :style="{ '--of': calendar && colorOf(calendar) }" /> {{ calendar?.name ?? 'Unknown calendar' }}</li>
      <li v-if="event.occurrence"><AppIcon name="refresh" :size="13" /> Repeats</li>
    </ul>
    <section v-if="event.people?.length" aria-label="People">
      <h3 class="event__label">People</h3>
      <ul class="event__people">
        <li v-for="p in people" :key="p.email ?? p.name" :class="{ out: p.answer === 'declined' }">
          <PersonMark :name="p.name || p.email || ''" :size="18" />
          <span>{{ p.name || p.email }}{{ p.me ? ' (you)' : '' }}</span>
          <span v-if="p.answer" class="event__answer">{{ ANSWER[p.answer] }}</span>
        </li>
      </ul>
      <button v-if="event.people.length > FEW" type="button" class="btn quiet at-edge event__more" @click="everybody = !everybody">{{ everybody ? 'Less' : 'More' }}</button>
    </section>
    <section v-if="event.text" aria-label="Description">
      <p class="event__text">{{ text }}</p>
      <button v-if="event.text.length > SHORT" type="button" class="btn quiet at-edge event__more" @click="wholeText = !wholeText">{{ wholeText ? 'Less' : 'More' }}</button>
    </section>
    <EventElsewhere :event="event" :calendar="calendar" />
  </div>
</template>

<style scoped>
.event {
  display: flex;
  flex-direction: column;
  gap: 16px;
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
  margin: 0;
  padding: 0;
  list-style: none;
  font-size: var(--fs-base);
}
.event__people > li {
  display: flex;
  align-items: center;
  gap: 8px;
  min-height: 28px;
}
.event__people > .out > span:not(.event__answer) {
  color: var(--ink-3);
  text-decoration: line-through;
}
.event__answer {
  flex: none;
  margin-left: auto;
  font-size: var(--fs-sm);
  color: var(--ink-3);
}
.event__more {
  margin-top: 4px;
}
.event__text {
  margin: 0;
  font-size: var(--fs-sm);
  line-height: 1.5;
  white-space: pre-wrap;
  overflow-wrap: anywhere;
  color: var(--ink-2);
}
</style>
