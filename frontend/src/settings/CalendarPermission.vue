<script setup lang="ts">
// Something for which somebody else asks the person: macOS in a window of its own, or
// Google on a page. It connects calendars, or allows more in those that are connected.
import { computed } from 'vue';
import { api } from '../api/client';
import type { CalendarConnecting } from '../api/types';
import { CALENDAR_PROBLEM } from '../lib/labels';
import { useAction } from '../ui/action';
import AppIcon from '../ui/AppIcon.vue';

const props = defineProps<{
  kind: 'mac' | 'google';
  title: string;
  /** Whether the person can be asked. */
  available: boolean;
  /** Where the question begins, and what is so when it did not work. */
  address: string;
  failed: string;
  /** The button for it, and what it is called for whoever does not see the title. */
  button: string;
  label: string;
  /** Set while the person is asked, and after that did not work. */
  connecting?: CalendarConnecting;
  reload: () => Promise<void>;
}>();

const asks = computed(() => props.connecting && !props.connecting.problem);
const starting = useAction(async () => {
  await api('POST', props.address);
  await props.reload();
}, { failed: props.failed, inline: true });
const canceling = useAction(async () => {
  await api('DELETE', '/api/calendars/connecting');
  await props.reload();
}, { failed: 'The question is still open.' });
const wrong = computed(() => starting.error.value || (props.connecting?.problem ? `${props.failed} ${CALENDAR_PROBLEM[props.connecting.problem]}` : ''));
</script>

<template>
  <div class="row row-stacks">
    <span class="row-main">
      <span class="row-title">{{ title }}</span>
      <span v-if="asks" class="row-help" role="status">
        {{ kind === 'mac' ? 'macOS asks you now, in a window of its own. Allow full access there.' : 'Allow it on the page of Google, in a browser on this computer. Check every right that it lists.' }}
      </span>
      <template v-else>
        <span v-if="wrong" class="row-help calendar-wrong" role="alert">{{ wrong }}</span>
        <span class="row-help"><slot /></span>
      </template>
    </span>
    <span v-if="asks" class="row-end">
      <button type="button" class="btn quiet" :disabled="canceling.busy()" @click="canceling.run()">Cancel</button>
      <a v-if="connecting?.page" class="btn sm" :href="connecting.page" target="_blank" rel="noopener">Open Google <AppIcon name="external" /></a>
    </span>
    <span v-else-if="available" class="row-end">
      <button type="button" class="btn sm" :aria-label="label" :disabled="starting.busy()" @click="starting.run()">{{ button }}</button>
    </span>
  </div>
</template>

<style scoped>
.calendar-wrong {
  color: var(--err-ink);
}
</style>
