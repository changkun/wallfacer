<script setup lang="ts">
// The services that the console is connected to, a row each. An address can name one, which is
// open then.
import { reactive, watch } from 'vue';
import SettingsCard from '../ui/SettingsCard.vue';
import CalendarsRow from './CalendarsRow.vue';
import GithubRow from './GithubRow.vue';
import LinearRow from './LinearRow.vue';

const props = defineProps<{ part?: string }>();
const open = reactive({ github: false, linear: false, calendars: false });
watch(() => props.part, (part) => { if (part && part in open) open[part as keyof typeof open] = true; }, { immediate: true });
</script>

<template>
  <SettingsCard title="Connections" bare>
    <GithubRow v-model:open="open.github" />
    <LinearRow v-model:open="open.linear" />
    <CalendarsRow v-model:open="open.calendars" />
  </SettingsCard>
</template>
