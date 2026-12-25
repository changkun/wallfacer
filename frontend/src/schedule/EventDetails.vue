<script setup lang="ts">
// An event beside the list: when and where it is, who comes, the way into its call,
// and what should happen.
import { computed, onMounted, ref } from 'vue';
import { useRouter } from 'vue-router';
import { api } from '../api/client';
import type { Calendar, PlannedEvent } from '../api/types';
import { ANSWER } from '../lib/labels';
import { noteLink } from '../lib/links';
import { noteOf } from '../notes/server';
import { useAction } from '../ui/action';
import AppIcon from '../ui/AppIcon.vue';
import AppMenu from '../ui/AppMenu.vue';
import { useDialogStore } from '../ui/dialog';
import { colorOf, eventTitle, eventWhen, OWN } from './entries';
import PlanField from './PlanField.vue';

const props = defineProps<{ event: PlannedEvent; calendar?: Calendar; now: number }>();
const emit = defineEmits<{ close: []; edit: []; changed: [] }>();

// On a narrow page the event is above the list, which can be far away from the entry.
const box = ref<HTMLElement>();
onMounted(() => box.value?.scrollIntoView({ block: 'nearest' }));

const dialog = useDialogStore();
const title = computed(() => eventTitle(props.event));
const mine = computed(() => props.event.calendar === OWN);
const isAddress = (text = '') => /^https?:\/\/\S+$/.test(text);

// Nothing can happen any more at one that is over, unless it takes place again.
const comes = computed(() => !!props.event.occurrence || Date.parse(props.event.end) > props.now);

const router = useRouter();
const noting = useAction(async () => router.push(noteLink((await noteOf(props.event)).id)), { failed: 'The note was not opened.' });

const repeats = computed(() => (props.event.occurrence ? 'One of a series' : ''));

const removing = useAction(async (occurrence: string | undefined) => {
  const which = occurrence ? `?${new URLSearchParams({ occurrence })}` : '';
  await api('DELETE', `/api/schedule/events/${props.event.uid}${which}`);
  emit('changed');
  emit('close');
}, { failed: 'The event was not deleted.' });
const menu = computed(() => (props.event.occurrence
  ? [{ id: 'one' as const, label: 'Delete only this one', icon: 'trash' as const, danger: true }, { id: 'all' as const, label: 'Delete all of them', icon: 'trash' as const, danger: true }]
  : [{ id: 'all' as const, label: 'Delete the event', icon: 'trash' as const, danger: true }]));
async function remove(which: 'one' | 'all') {
  const sure = which === 'one' || await dialog.confirm({
    title: `Delete “${title.value}”?`, message: props.event.occurrence ? 'It takes place no more, and what was planned for it does not happen.' : 'What was planned for it does not happen.',
    confirmLabel: 'Delete', danger: true,
  });
  if (sure) void removing.run(which === 'one' ? props.event.occurrence : undefined);
}
</script>

<template>
  <aside ref="box" class="event" :aria-label="title">
    <header class="event__head">
      <h2 class="event__title">{{ title }}</h2>
      <button v-if="mine" type="button" class="icon-btn sm" title="Edit" aria-label="Edit the event" @click="emit('edit')"><AppIcon name="edit" :size="14" /></button>
      <AppMenu v-if="mine" :items="menu" label="More for the event" button-class="icon-btn sm" :disabled="removing.busy()" @select="remove" />
      <button type="button" class="icon-btn sm" title="Close" aria-label="Close the event" @click="emit('close')"><AppIcon name="close" :size="14" /></button>
    </header>
    <ul class="event__facts">
      <li title="When"><AppIcon name="routines" :size="13" /> {{ eventWhen(event, now) }}</li>
      <li v-if="repeats" title="How often"><AppIcon name="refresh" :size="13" /> {{ repeats }}</li>
      <li v-if="event.place" title="Where">
        <AppIcon name="pin" :size="13" /> <a v-if="isAddress(event.place)" :href="event.place" target="_blank" rel="noopener noreferrer">{{ event.place }}</a><template v-else>{{ event.place }}</template>
      </li>
      <li title="Calendar"><span class="event__dot" :style="{ '--of': calendar && colorOf(calendar) }" /> {{ calendar?.name ?? 'Unknown calendar' }}</li>
    </ul>
    <div class="event__ways">
      <a v-if="event.call" class="btn" :href="event.call" target="_blank" rel="noopener noreferrer"><AppIcon name="call" :size="14" /> Join the call</a>
      <button type="button" class="btn ghost" :disabled="noting.busy()" @click="noting.run()"><AppIcon name="notes" :size="14" /> Open its note</button>
    </div>
    <PlanField v-if="comes" :key="`${event.uid}/${event.occurrence}`" :event="event" @saved="emit('changed')" />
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
