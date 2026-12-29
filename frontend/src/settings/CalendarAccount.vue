<script setup lang="ts">
// One connection to calendars: whether it is read, and which of its calendars are shown.
import { computed } from 'vue';
import type { CalendarAccount, CalendarConnecting } from '../api/types';
import { ago } from '../lib/format';
import { CALENDAR_KIND, CALENDAR_PROBLEM } from '../lib/labels';
import { useNow } from '../lib/useNow';
import { call, type BodyOf } from '../stores/call';
import { useAction } from '../ui/action';
import AppMenu from '../ui/AppMenu.vue';
import AppSwitch from '../ui/AppSwitch.vue';
import { useDialogStore } from '../ui/dialog';
import CalendarPermission from './CalendarPermission.vue';

const props = defineProps<{
  account: CalendarAccount;
  /** Set while the person is asked for more in this account, and after that did not work. */
  connecting?: CalendarConnecting;
  reload: () => Promise<void>;
}>();
const dialog = useDialogStore();
const now = useNow();

const calendars = computed(() => props.account.calendars);
/** With only one there is nothing to choose, unless it was hidden. */
const choosable = computed(() => calendars.value.length > 1 || calendars.value.some((c) => c.hidden));
/** Its own calendars could be written to, but nobody has allowed that. */
const onlyRead = computed(() => calendars.value.some((c) => c.only_read));
const about = computed(() => {
  const { kind, name, of, reading, read_at } = props.account;
  const read = reading ? 'Reading…' : read_at ? `Read ${ago(read_at, now.value)}` : 'Not read yet';
  return [CALENDAR_KIND[kind], of !== name && of, read].filter(Boolean).join(' · ');
});

const change = (body: BodyOf<'PATCH /api/calendars/accounts/{id}'>) => call('PATCH /api/calendars/accounts/{id}', { id: props.account.id, body });
const showing = useAction(async (id: string, shown: boolean) => {
  await change({ name: '', hidden: { [id]: !shown } });
  await props.reload();
}, { failed: 'The calendar was not changed.', key: (id) => id });

const renaming = useAction(async (name: string) => {
  await change({ name, hidden: {} });
  await props.reload();
}, { failed: 'The name was not saved.' });
const removing = useAction(async () => {
  await call('DELETE /api/calendars/accounts/{id}', { id: props.account.id });
  await props.reload();
}, { failed: 'The calendar is still connected.' });

async function choose(what: 'rename' | 'remove') {
  const { name } = props.account;
  if (what === 'rename') {
    const typed = (await dialog.prompt({ title: 'Rename', message: 'Name', initial: name, confirmLabel: 'Rename' }))?.trim();
    if (typed && typed !== name) await renaming.run(typed);
  } else if (await dialog.confirm({
    title: `Remove “${name}”?`, message: 'Its events disappear here. In the calendar itself nothing changes.', confirmLabel: 'Remove', danger: true,
  })) await removing.run();
}
</script>

<template>
  <div class="row">
    <span class="row-main">
      <span class="row-title">{{ account.name }}</span>
      <span class="row-help">{{ about }}</span>
      <span v-if="account.problem" class="row-help calendar-account__wrong">
        {{ CALENDAR_PROBLEM[account.problem.code] }} {{ account.read_at ? 'The events that were read last are still shown.' : '' }}
      </span>
      <span v-if="choosable" class="calendar-account__list" role="group" :aria-label="`Calendars of “${account.name}”`">
        <AppSwitch
          v-for="c in calendars" :key="c.id" :on="!c.hidden" :busy="showing.busy(c.id)"
          :label="c.account === account.name ? c.name : `${c.name}, ${c.account}`" @change="showing.run(c.id, $event)"
        />
      </span>
    </span>
    <span class="row-end calendar-account__menu">
      <AppMenu
        :label="`More for “${account.name}”`" :disabled="renaming.busy() || removing.busy()"
        :items="[{ id: 'rename', label: 'Rename', icon: 'edit' }, { id: 'remove', label: 'Remove', icon: 'trash', danger: true, separated: true }]" @select="choose"
      />
    </span>
  </div>
  <CalendarPermission
    v-if="onlyRead" kind="google" title="Only read" available failed="Nothing has changed."
    :ask="() => call('POST /api/calendars/accounts/{id}/changes', { id: account.id })"
    button="Allow changes…" :label="`Allow changes: ${account.name}`" :connecting="connecting" :reload="reload"
  >
    Lets you add and change events in your own calendars of “{{ account.name }}”. Google asks you once more.
  </CalendarPermission>
</template>

<style scoped>
.calendar-account__wrong {
  color: var(--warn-ink);
}
.calendar-account__list {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(220px, 1fr));
  gap: 6px 24px;
  margin-top: 6px;
}
.calendar-account__menu {
  align-self: flex-start;
}
</style>
