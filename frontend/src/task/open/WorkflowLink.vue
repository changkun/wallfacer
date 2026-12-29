<script setup lang="ts">
// The workflow of a task that is not the usual one, or the agent that works on it alone.
import { computed } from 'vue';
import { RouterLink } from 'vue-router';
import { aloneIn, nameOf, useDefinitions } from '../../agents/definitions';
import { agentLink, workflowLink } from '../../lib/links';

const props = defineProps<{ workflow: string }>();

const definitions = useDefinitions();
const agent = computed(() => aloneIn(props.workflow));
</script>

<template>
  <RouterLink :to="agent ? agentLink(agent) : workflowLink(workflow)">{{ definitions.data.value ? nameOf(definitions.data.value, workflow) : '' }}</RouterLink>
</template>
