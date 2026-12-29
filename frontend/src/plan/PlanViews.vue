<script setup lang="ts">
// The switch between the two views of the plan, in the bar in both.
import AppSegments from '../ui/AppSegments.vue';
import InBar from '../ui/InBar.vue';
import { usePlanView, type PlanView } from './planView';

const VIEWS: { value: PlanView; label: string }[] = [{ value: 'list', label: 'List' }, { value: 'map', label: 'Map' }];
const view = usePlanView();
</script>

<template><InBar place="beside"><AppSegments v-model="view" label="View of the plan" :options="VIEWS" /></InBar></template>
