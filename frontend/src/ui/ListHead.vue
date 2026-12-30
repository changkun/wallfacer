<script setup lang="ts">
// The heading of a group in a list: its name, how many things are in it, and what else is to
// be known of all of them, in grey. A mark stands before the name, and at the end what can be done
// with all.
withDefaults(defineProps<{
  name: string;
  count?: number | string;
  /** The tooltip of the number. */
  title?: string;
  /** Beside the name, such as the date of a day that has a name. */
  note?: string;
  /** The element of the name: a heading, unless it stands where there can be none. */
  tag?: 'h2' | 'h3' | 'span';
}>(), { count: undefined, title: undefined, note: '', tag: 'h2' });
</script>

<template>
  <div class="list-head">
    <slot />
    <component :is="tag" class="group-name">{{ name }}</component>
    <span v-if="count !== undefined" class="list-head__count" :title="title">{{ count }}</span>
    <span v-if="note" class="list-head__note">{{ note }}</span>
    <div v-if="$slots.end" class="list-head__end"><slot name="end" /></div>
  </div>
</template>

<style scoped>
.list-head {
  display: flex;
  align-items: center;
  gap: 8px;
  min-width: 0;
}
.list-head > :slotted(*) {
  flex: none;
}
.group-name {
  margin: 0;
  overflow: hidden;
  font-size: var(--fs-base);
  font-weight: var(--fw-medium);
  line-height: 1.4;
  color: var(--ink);
  text-overflow: ellipsis;
  white-space: nowrap;
}
.list-head__count,
.list-head__note {
  flex: none;
  font-size: var(--fs-sm);
  color: var(--ink-3);
  font-variant-numeric: tabular-nums;
}
.list-head__end {
  flex: none;
  margin-left: auto;
}
</style>
