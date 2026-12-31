<script setup lang="ts">
// What is in an open event: where it is, the way into its call and to its note, who comes and what
// is written there, and at its foot what is done before, during and after it, which ends with a
// field to write in.
import { computed, ref } from 'vue';
import { RouterLink, useRouter } from 'vue-router';
import type { Calendar, PlannedEvent } from '../api/types';
import { t } from '../i18n';
import { ANSWER } from '../lib/labels';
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
import { stateOf } from '../task/state';

const props = defineProps<{ event: PlannedEvent; calendar?: Calendar; now: number; /** All events are of this one. */ onlyCalendar?: boolean }>();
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
const noting = useAction(async () => router.push(noteLink((await noteOf(props.event)).id)), { failed: t('The note was not opened.') });
</script>

<template>
  <div class="event">
    <ul v-if="place || !onlyCalendar || event.occurrence" class="event__facts">
      <li v-if="place" title="Location">
        <span class="event__mark"><AppIcon name="pin" /></span> <a v-if="isAddress(place)" class="reach" :href="place" target="_blank" rel="noopener noreferrer">{{ place }}</a><span v-else>{{ place }}</span>
      </li>
      <li v-if="!onlyCalendar" title="Calendar">
        <span class="event__mark"><span class="event__dot" :style="{ '--of': calendar && colorOf(calendar) }" /></span> <span>{{ calendar?.name ?? t('Unknown calendar') }}</span>
      </li>
      <li v-if="event.occurrence"><span class="event__mark"><AppIcon name="refresh" /></span> <span>Repeats</span></li>
    </ul>
    <div class="event__ways">
      <a v-if="event.call" class="btn" :href="event.call" target="_blank" rel="noopener noreferrer"><AppIcon name="call" :size="14" /> Join</a>
      <button type="button" class="btn ghost" aria-label="Open note" :disabled="noting.busy()" @click="noting.run()"><AppIcon name="notes" :size="14" /> Note</button>
    </div>
    <section v-if="task" class="list-rows" aria-label="Task">
      <h3 class="event__label">Task</h3>
      <RouterLink class="list-row" :to="taskLink(task.id)">
        <StateGlyph :glyph="stateOf(task).glyph" :label="stateOf(task).label" />
        <span class="list-row__name">{{ taskName(task) }}</span>
      </RouterLink>
    </section>
    <section v-if="event.people?.length" class="list-rows" aria-label="People">
      <h3 class="event__label">People</h3>
      <ul class="event__people">
        <li v-for="p in people" :key="p.email ?? p.name" class="list-row" :class="{ out: p.answer === 'declined' }">
          <PersonMark :name="p.name || p.email || ''" :size="18" />
          <span class="list-row__name">{{ p.me ? t('{0} (you)', p.name || p.email || '') : p.name || p.email }}</span>
          <span v-if="p.answer" class="event__answer">{{ ANSWER[p.answer] }}</span>
        </li>
      </ul>
      <button v-if="event.people.length > FEW" type="button" class="btn quiet event__more" @click="everybody = !everybody">{{ everybody ? t('Less') : t('More') }}</button>
    </section>
    <section v-if="event.text" aria-label="Description">
      <p class="event__text">{{ text }}</p>
      <button v-if="event.text.length > SHORT" type="button" class="btn quiet at-edge event__more" @click="wholeText = !wholeText">{{ wholeText ? t('Less') : t('More') }}</button>
    </section>
    <EventElsewhere :event="event" :calendar="calendar" />
    <PlanField v-if="comes" :key="`${event.uid}/${event.occurrence}`" :event="event" :started="!!task" @saved="emit('changed')" />
  </div>
</template>

<style scoped>
.event {
  display: flex;
  flex-direction: column;
  gap: 14px;
}
.event__facts,
.event__people {
  margin: 0;
  padding: 0;
  list-style: none;
}
.event__facts {
  margin-top: -6px;
  color: var(--ink-2);
}
.event__facts > li {
  display: flex;
  align-items: flex-start;
  gap: var(--gap-inline);
  padding-block: 3px;
  line-height: 22px;
  overflow-wrap: anywhere;
}
/* As high as a line, so that it stands on the middle of the first one. */
.event__mark {
  flex: none;
  display: grid;
  place-items: center;
  width: 16px;
  height: 22px;
  color: var(--ink-3);
}
.event__dot {
  width: 8px;
  height: 8px;
  border-radius: 50%;
  background: var(--of, var(--ink-4));
}
.event__ways {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
}
.event__label {
  display: flex;
  align-items: center;
  min-height: var(--h-control);
  margin: 0;
  padding: 0 var(--row-reach);
  font-size: var(--fs-base);
  font-weight: var(--fw-medium);
}
.event__people > .out > .list-row__name {
  color: var(--ink-3);
  text-decoration: line-through;
}
.event__answer {
  flex: none;
  margin-left: auto;
  color: var(--ink-3);
}
.event__more {
  margin-top: 4px;
}
/* The rows reach beyond the edge, and their words stand on it. */
.list-rows > .event__more {
  margin-left: calc(var(--row-reach) - var(--beside));
}
.event__text {
  margin: 0;
  line-height: 1.5;
  white-space: pre-wrap;
  overflow-wrap: anywhere;
  color: var(--ink-2);
}
</style>
