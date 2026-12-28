<script setup lang="ts">
// The switch between the two views of the plan. It stands at the same place in both.
import AppSegments from '../ui/AppSegments.vue';
import { usePlanView, type PlanView } from './planView';

const VIEWS: { value: PlanView; label: string }[] = [{ value: 'list', label: 'List' }, { value: 'map', label: 'Map' }];
const view = usePlanView();
</script>

<template><AppSegments v-model="view" label="View of the plan" :options="VIEWS" compact /></template>
