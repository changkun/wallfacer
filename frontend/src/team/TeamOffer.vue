<script setup lang="ts">
// Tells a person whose own board is empty that the team has one for a repository that they
// have here.
import { computed } from 'vue';
import { listed } from '../lib/format';
import { useOrganizationsStore } from '../stores/organizations';
import AppIcon from '../ui/AppIcon.vue';
import { shortRepository } from './board';
import { useUnopenedBoards } from './openBoard';

const organizations = useOrganizationsStore();
const { boards, open, busy } = useUnopenedBoards();
const complete = computed(() => boards.value.filter((b) => !b.missing.length));
</script>

<template>
  <div v-for="b in complete" :key="b.id" class="team-news">
    <AppIcon name="team" :size="14" />
    <p v-if="organizations.of(b.organization)">{{ organizations.of(b.organization)!.name }} shares the board <strong>{{ b.name }}</strong> for {{ listed(b.repositories.map(shortRepository)) }}.</p>
    <p v-else>Your team shares the board <strong>{{ b.name }}</strong> for {{ listed(b.repositories.map(shortRepository)) }}.</p>
    <button type="button" class="btn quiet lead" :disabled="busy()" :aria-label="t('Open {0}', b.name)" @click="open(b)">Open</button>
  </div>
</template>

<style scoped src="./news.css"></style>
