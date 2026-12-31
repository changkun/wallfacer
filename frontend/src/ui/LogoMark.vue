<script setup lang="ts">
// The logo of a company or its product, in its own colors. Its name is spoken and is its
// tooltip; where the name stands beside it, "plain" makes it decoration.
import { computed, useId } from 'vue';
import { t } from '../i18n';
import { LOGOS, OWN_ID, type LogoName } from './logos';

const props = withDefaults(defineProps<{
  name: LogoName;
  /** What it stands for here, in place of the name of the company: "Opus 5.6". */
  label?: string;
  plain?: boolean;
  size?: number;
}>(), { label: undefined, size: 16 });

const own = useId();
const logo = computed(() => LOGOS[props.name]);
const says = computed(() => (props.plain ? '' : props.label || logo.value.label || t('Other providers')));
const art = computed(() => (says.value ? `<title>${says.value.replace(/[&<]/g, (c) => (c === '&' ? '&amp;' : '&lt;'))}</title>` : '') + logo.value.art.replaceAll(OWN_ID, `${own}-`));
</script>

<template>
  <!-- eslint-disable-next-line vue/no-v-html -- the markup is the constant table, and a title that is escaped above -->
  <svg class="logo-mark" :width="size" :height="size" :viewBox="logo.box" fill="currentColor" :role="says ? 'img' : undefined" :aria-label="says || undefined" :aria-hidden="!says || undefined" v-html="art" />
</template>

<style scoped>
.logo-mark {
  flex: none;
  overflow: visible; /* A wide, thin mark is as large as the others only when it is a little wider than its box. */
  color: var(--ink);
}
</style>
