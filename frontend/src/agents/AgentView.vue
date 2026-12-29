<script setup lang="ts">
// The page of one agent, or of a copy of it that is not saved yet. The list of agents leaves
// out what they are told, so it is loaded here.
import { computed } from 'vue';
import type { Flow } from '../api/types';
import { call } from '../stores/call';
import LoadState from '../ui/LoadState.vue';
import PageFrame from '../ui/PageFrame.vue';
import { useResource } from '../ui/resource';
import AgentEditor from './AgentEditor.vue';
import { copyOf, formOf } from './agentForm';
import BuiltinAgent from './BuiltinAgent.vue';

const props = defineProps<{ slug: string; name: string; copy?: boolean; taken: ReadonlySet<string>; flows: Flow[] }>();
const emit = defineEmits<{ saved: [slug: string]; copy: []; deleted: [] }>();

const agent = useResource((signal) => call('GET /api/agents/{slug}', { slug: props.slug, signal }));
const usedBy = computed(() => props.flows.filter((f) => f.steps.some((s) => s.agent_slug === props.slug)));
</script>

<template>
  <PageFrame v-if="!agent.data.value" :title="name" width="full"><LoadState :of="agent" failed="The agent could not be loaded." /></PageFrame>
  <BuiltinAgent v-else-if="agent.data.value.builtin && !copy" :agent="agent.data.value" :used-by="usedBy" @copy="emit('copy')" />
  <AgentEditor
    v-else :start="copy ? copyOf(agent.data.value) : formOf(agent.data.value)" :agent="agent.data.value" :copy="copy" :taken="taken" :used-by="copy ? undefined : usedBy"
    @saved="emit('saved', $event)" @copy="emit('copy')" @deleted="emit('deleted')"
  />
</template>
