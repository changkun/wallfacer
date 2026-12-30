<script setup lang="ts">
// One connection to calendars: whether it is read, and which of its calendars are shown.
import { computed } from 'vue';
import type { CalendarAccount, CalendarConnecting } from '../api/types';
import { t } from '../i18n';
import { ago, sentences } from '../lib/format';
import { CALENDAR_KIND, CALENDAR_PROBLEM } from '../lib/labels';
import { useNow } from '../lib/useNow';
import { call, type BodyOf } from '../stores/call';
import { useAction } from '../ui/action';
import AppMenu from '../ui/AppMenu.vue';
import AppSwitch from '../ui/AppSwitch.vue';
import { useDialogStore } from '../ui/dialog';
import { calendarName } from './calendarName';
import CalendarPermission from './CalendarPermission.vue';

const props = defineProps<{
  account: CalendarAccount;
  /** Set while the person is asked about this account, and after that did not work. */
  connecting?: CalendarConnecting;
  /** Whether the person can be asked. */
  canAsk: boolean;
  /** Whether all of them are being read. */
  syncing: boolean;
  reload: () => Promise<void>;
}>();
const emit = defineEmits<{ sync: [] }>();
const dialog = useDialogStore();
const now = useNow();

const name = computed(() => calendarName(props.account));
const calendars = computed(() => props.account.calendars);
/** With only one there is nothing to choose, unless it was hidden. */
const choosable = computed(() => calendars.value.length > 1 || calendars.value.some((c) => c.hidden));
/** What the person can be asked about it: that it may be read again, or that events may be changed. */
const question = computed(() => {
  const { id, kind, problem } = props.account;
  if (!props.canAsk || kind === 'address') return undefined;
  if (kind === 'mac') return problem && { button: t('Reconnect'), failed: t('The calendar was not connected.'), label: t('Reconnect {0}', name.value), ask: () => call('POST /api/calendars/mac') };
  return calendars.value.some((c) => c.only_read)
    ? { button: t('Allow changes…'), failed: t('Access was not changed.'), label: t('Allow changes: {0}', name.value), ask: () => call('POST /api/calendars/accounts/{id}/changes', { id }) }
    : undefined;
});
const asking = useAction(async () => {
  await question.value!.ask();
  await props.reload();
}, { failed: () => question.value!.failed });
const items = computed(() => [
  { id: 'sync', label: t('Sync'), icon: 'refresh' as const },
  ...(question.value && props.account.kind === 'google' && !props.connecting ? [{ id: 'ask', label: question.value.button, icon: 'edit' as const }] : []),
  { id: 'rename', label: t('Rename'), icon: 'edit' as const },
  { id: 'remove', label: t('Remove'), icon: 'trash' as const, danger: true, separated: true },
]);
const about = computed(() => {
  const { kind, of, reading, read_at } = props.account;
  const read = reading || props.syncing ? t('Syncing…') : read_at ? t('Synced {0}', ago(read_at, now.value)) : t('Not synced yet');
  return [CALENDAR_KIND[kind] !== name.value && CALENDAR_KIND[kind], of !== props.account.name && of, read].filter(Boolean).join(' · ');
});

const change = (body: BodyOf<'PATCH /api/calendars/accounts/{id}'>) => call('PATCH /api/calendars/accounts/{id}', { id: props.account.id, body });
const showing = useAction(async (id: string, shown: boolean) => {
  await change({ name: '', hidden: { [id]: !shown } });
  await props.reload();
}, { failed: t('The calendar was not changed.'), key: (id) => id });

const renaming = useAction(async (name: string) => {
  await change({ name, hidden: {} });
  await props.reload();
}, { failed: t('The name was not saved.') });
const removing = useAction(async () => {
  await call('DELETE /api/calendars/accounts/{id}', { id: props.account.id });
  await props.reload();
}, { failed: t('The calendar was not removed.') });

async function choose(what: string) {
  if (what === 'sync') return emit('sync');
  if (what === 'ask') return void asking.run();
  if (what === 'rename') {
    const typed = (await dialog.prompt({ title: t('Rename'), message: t('Name'), initial: name.value, confirmLabel: t('Rename') }))?.trim();
    if (typed && typed !== name.value) await renaming.run(typed);
  } else if (await dialog.confirm({
    title: t('Remove “{0}”?', name.value), message: t('Its events are removed from Wallfacer. The calendar itself does not change.'), confirmLabel: t('Remove'), danger: true,
  })) await removing.run();
}
</script>

<template>
  <div class="row" :class="{ 'row-stacks': account.problem }">
    <span class="row-main">
      <span class="row-title">{{ name }}</span>
      <span class="row-help">{{ about }}</span>
      <span v-if="account.problem" class="row-help calendar-account__wrong">
        {{ sentences(CALENDAR_PROBLEM[account.problem.code], account.read_at ? t('Showing events from the last sync.') : '') }}
      </span>
    </span>
    <span class="row-end calendar-account__menu">
      <button v-if="question && account.kind === 'mac' && !connecting" type="button" class="btn quiet" :aria-label="question.label" :disabled="asking.busy()" @click="asking.run()">{{ question.button }}</button>
      <AppMenu button-class="icon-btn at-end" :label="t('More for “{0}”', name)" :disabled="syncing || asking.busy() || renaming.busy() || removing.busy()" :items="items" @select="choose" />
    </span>
  </div>
  <CalendarPermission
    v-if="question && connecting" :kind="account.kind === 'mac' ? 'mac' : 'google'" :title="account.kind === 'mac' ? t('Access') : t('Changes', { as: 'permission' })"
    v-bind="question" :connecting="connecting" :reload="reload"
  />
  <div v-if="choosable" class="rows calendar-account__list" role="group" :aria-label="t('Calendars of “{0}”', name)">
    <div v-for="c in calendars" :key="c.id" class="row">
      <span class="row-main"><span class="row-title">{{ c.name }}</span></span>
      <span v-if="c.account !== account.name" class="row-help">{{ c.account }}</span>
      <AppSwitch
        class="row-end" :on="!c.hidden" hide-label :busy="showing.busy(c.id)"
        :label="c.account === account.name ? c.name : [c.name, c.account].join(t(', '))" @change="showing.run(c.id, $event)"
      />
    </div>
  </div>
</template>

<style scoped>
.calendar-account__wrong {
  color: var(--warn-ink);
}
/* What belongs to the account begins farther in than its name. */
.calendar-account__list {
  padding-left: 20px;
}
.calendar-account__menu {
  align-self: flex-start;
}
/* Below a long text the button begins on its left edge, and the menu keeps its place. */
@container (max-width: 560px) {
  .row-stacks > .calendar-account__menu {
    align-self: stretch;
  }
  .row-stacks > .calendar-account__menu > :deep(.icon-btn) {
    margin-left: auto;
  }
}
</style>
