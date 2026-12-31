<script setup lang="ts" generic="Id extends string">
// A thing in the navigation that has a menu, such as a project. Its name gives way to the button of
// the menu while the row is pointed at or has the focus, and its sign makes room for it.
import { ref } from 'vue';
import { RouterLink, type RouteLocationRaw } from 'vue-router';
import AppMenu, { type MenuItem } from './AppMenu.vue';
import PageSign from './PageSign.vue';
import { spoken, type PageSign as Sign } from './pageSign';

defineProps<{
  name: string;
  to: RouteLocationRaw;
  /** The page on screen is about it. */
  current: boolean;
  sign?: Sign;
  /** What can be done with it. Without any it has no menu. */
  items?: MenuItem<Id>[];
  busy?: boolean;
}>();
const emit = defineEmits<{ select: [Id] }>();
const open = ref(false);
</script>

<template>
  <li class="nav-row" :class="{ 'nav-row--menu': open }" @contextmenu.prevent="open = !!items">
    <RouterLink :to="to" class="nav-btn" :class="{ active: current }" :aria-current="current ? 'page' : undefined" :title="name" :aria-label="spoken(name, sign)">
      <span v-if="$slots.default" class="nav-ico"><slot /></span>
      <span class="nav-label">{{ name }}</span>
      <PageSign v-if="sign" :sign="sign" />
    </RouterLink>
    <AppMenu v-if="items" v-model:open="open" :items="items" :label="t('More for “{0}”', name)" :disabled="busy" button-class="icon-btn sm nav-row__more" @select="emit('select', $event)" />
  </li>
</template>

<style scoped>
.nav-row {
  position: relative;
}
.nav-row > :deep(.nav-row__more) {
  position: absolute;
  top: calc(50% - 12px);
  right: 7px;
  opacity: 0;
}
/* The button takes the place of the sign, and is reachable by the keyboard before it is seen. */
.nav-row:hover > :deep(.nav-row__more) {
  opacity: 1;
}
.nav-row:focus-within > :deep(.nav-row__more),
.nav-row--menu > :deep(.nav-row__more) {
  opacity: 1;
}
.nav-row:has(> .nav-row__more):hover > .nav-btn {
  padding-right: 35px;
}
.nav-row:has(> .nav-row__more):focus-within > .nav-btn,
.nav-row--menu > .nav-btn {
  padding-right: 35px;
}
.nav-row:has(> .nav-row__more):hover :deep(.page-sign) {
  display: none;
}
.nav-row:has(> .nav-row__more):focus-within :deep(.page-sign),
.nav-row--menu :deep(.page-sign) {
  display: none;
}
</style>
