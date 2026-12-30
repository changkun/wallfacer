<script setup lang="ts">
// The open projects, each a way to its page. Those that nobody has used for long are behind More,
// which is open while the page on screen is about one of them.
import { computed, ref } from 'vue';
import AppIcon from '../ui/AppIcon.vue';
import { useProjectRows } from './projectRows';
import ProjectRow from './ProjectRow.vue';
import { FIRST } from './projects';

const props = defineProps<{ /** There is room for the tiles alone. */ folded?: boolean; /** What the page of the first project shows has a row of its own elsewhere, which is marked. */ elsewhere?: boolean }>();
const { listed: rows, others } = useProjectRows();
const listed = computed(() => rows.value.map((r) => (props.elsewhere && r.project.id === FIRST ? { ...r, current: false } : r)));
const turned = ref(false);
const all = computed(() => turned.value || others.value.some((r) => r.current));
</script>

<template>
  <ul class="project-list">
    <ProjectRow v-for="row in listed" :key="row.project.id" :row="row" :folded="folded" />
    <li v-if="others.length">
      <button type="button" class="nav-btn" :aria-expanded="all" :title="folded ? t('More') : undefined" @click="turned = !all">
        <span class="nav-ico project-list__turn" :class="{ open: all }"><AppIcon name="chevron-right" :size="18" /></span>
        <span class="nav-label">More</span>
      </button>
    </li>
    <template v-if="all"><ProjectRow v-for="row in others" :key="row.project.id" :row="row" :folded="folded" /></template>
  </ul>
</template>

<style scoped>
.project-list {
  display: flex;
  flex-direction: column;
  gap: 2px;
  margin: 0;
  padding: 0;
  list-style: none;
}
.project-list__turn {
  transition: transform var(--dur-hover);
}
.project-list__turn.open {
  transform: rotate(90deg);
}
</style>
