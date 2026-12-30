<script setup lang="ts">
// The heading of a group with its mark and how many things are in it.
import { computed } from 'vue';
import { t } from '../i18n';
import GroupMark from './GroupMark.vue';
import type { Group } from './groups';
import ListHead from './ListHead.vue';

const props = withDefaults(defineProps<{
  of: Group<unknown>;
  filtered: boolean;
  /** The tooltip of the number. */
  spent?: string;
  /** The element of the name: a heading, unless it stands where there can be none. */
  tag?: 'h2' | 'span';
}>(), { spent: undefined, tag: 'h2' });
const number = computed(() => { const { all, shown } = props.of; return props.filtered && all.length ? t('{0} of {1}', shown.length, all.length) : all.length; });
</script>

<template>
  <ListHead :name="of.name" :count="number" :title="spent" :tag="tag"><GroupMark :of="of" :empty="!of.all.length" /></ListHead>
</template>
