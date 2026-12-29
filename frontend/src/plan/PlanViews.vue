<script setup lang="ts">
// The switch between the two views of the plan, in the bar in both.
import AppSegments from '../ui/AppSegments.vue';
import { NARROW, useMedia } from '../lib/useSize';
import { oneThing } from '../ui/bar';
import InBar from '../ui/InBar.vue';
import { usePlanView, type PlanView } from './planView';

const VIEWS: { value: PlanView; label: string }[] = [{ value: 'list', label: 'List' }, { value: 'map', label: 'Map' }];
const view = usePlanView();
// A narrow window has the way back there while a spec is open.
const narrow = useMedia(NARROW);
</script>

<template><InBar v-if="!(narrow && oneThing)" place="beside"><AppSegments v-model="view" label="View of the plan" :options="VIEWS" /></InBar></template>
