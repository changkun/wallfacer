<script setup lang="ts">
// The next step of a change on its way to a branch, wherever the change is listed: its review, its
// repair, its merge or an update. There is none while something else has to happen first.
import { computed } from 'vue';
import type { RouteLocationRaw } from 'vue-router';
import AgentButton from './AgentButton.vue';
import { factOf, mergeable, type Coming, type Repository } from './facts';
import MergeButton from './MergeButton.vue';
import UpdateButton from './UpdateButton.vue';

const props = defineProps<{ work: Coming; repository: Pick<Repository, 'folder' | 'branch'>; /** Where it is reviewed. */ to?: RouteLocationRaw }>();
defineEmits<{ changed: [] }>();
const pull = computed(() => props.work.pull);
const isBehind = computed(() => factOf(props.work, props.repository.branch).behind);
</script>

<template>
  <RouterLink v-if="to && pull?.waits_for_me" class="btn quiet lead" :to="to">Review</RouterLink>
  <AgentButton v-else-if="work.task && pull?.tell" to="tell" class="quiet lead" :of="{ folder: repository.folder, number: pull.number }" @told="$emit('changed')">Fix</AgentButton>
  <AgentButton v-else-if="pull?.continue" to="continue" class="quiet" :of="{ folder: repository.folder, number: pull.number }" @told="$emit('changed')">Fix</AgentButton>
  <MergeButton v-else-if="pull && mergeable(pull)" :pull="pull" :folder="repository.folder" :branch="repository.branch" @merged="$emit('changed')" />
  <UpdateButton v-else-if="work.task && pull?.update && isBehind" :task="work.task" :branch="repository.branch" @updated="$emit('changed')" />
</template>
