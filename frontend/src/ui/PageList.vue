<script setup lang="ts" generic="K extends string">
// A page of many parts: their names at its side, in groups, and the open one beside them.
// Where the page is narrow, a choice above the open part has the names instead. What the
// caller listens to or sets as an attribute goes to the part that scrolls.
import { computed, ref, watch } from 'vue';
import { RouterLink, useRouter, type RouteLocationRaw } from 'vue-router';
import AppSelect from './AppSelect.vue';

const props = defineProps<{
  /** The name of the list. */
  label: string;
  /** The name of the choice. */
  choice: string;
  groups: readonly { name: string; entries: readonly { id: K; label: string; to: RouteLocationRaw }[] }[];
  open: K;
}>();
defineOptions({ inheritAttrs: false });
defineSlots<{
  default: () => unknown;
  /** Stands in place of the names while they are not known. */
  instead?: () => unknown;
}>();

const router = useRouter();
const reader = ref<HTMLElement | null>(null);
defineExpose({ reader });

const entries = computed(() => props.groups.flatMap((g) => g.entries.map((e) => ({ ...e, group: g.name }))));
const choices = computed(() => entries.value.map((e) => ({ value: e.id, label: e.label, hint: e.group })));
// Another part begins at its top, however far the last one was read.
watch(() => props.open, () => reader.value?.scrollTo?.({ top: 0 }), { flush: 'post' });
const go = (id: K) => router.push(entries.value.find((e) => e.id === id)!.to);
</script>

<template>
  <div class="page-list under-bar">
    <nav class="page-list__names" :aria-label="label">
      <slot name="instead">
        <section v-for="g in groups" :key="g.name" :aria-label="g.name">
          <h2 class="eyebrow">{{ g.name }}</h2>
          <RouterLink
            v-for="e in g.entries" :key="e.id" :to="e.to" class="page-list__name" :class="{ on: e.id === open }"
            :aria-current="e.id === open ? 'page' : undefined"
          >{{ e.label }}</RouterLink>
        </section>
      </slot>
    </nav>

    <div ref="reader" class="page-list__open" tabindex="-1" v-bind="$attrs">
      <AppSelect
        v-if="choices.length" class="page-list__choice" block :aria-label="choice" placeholder="Choose a page"
        :model-value="open" :options="choices" @update:model-value="go"
      />
      <slot />
    </div>
  </div>
</template>

<style scoped>
.page-list {
  flex: 1;
  min-height: 0;
  display: flex;
  background: var(--bg);
  container: page-list / inline-size;
}
.page-list__names {
  flex: none;
  box-sizing: border-box;
  width: 220px;
  overflow-y: auto;
  overscroll-behavior-y: contain;
  padding: calc(12px + var(--under-bar)) 8px 24px;
  background: var(--bg-sunk);
  border-right: 1px solid var(--rule);
}
.page-list__names h2 {
  margin: 0;
  padding: 8px 10px 4px;
}
.page-list__names section + section {
  margin-top: 10px;
}
.page-list__name {
  display: block;
  padding: 5px 10px;
  border-radius: var(--r-sm);
  font-size: var(--fs-base);
  line-height: 1.4;
  color: var(--ink-2);
  text-decoration: none;
}
.page-list__name:hover {
  background: var(--bg-hover);
  color: var(--ink);
}
.page-list__name.on {
  background: var(--bg-active);
  color: var(--ink);
}
.page-list__open {
  flex: 1;
  min-width: 0;
  overflow-y: auto;
  overscroll-behavior-y: contain;
  outline: none;
  container-type: inline-size;
  padding-top: var(--under-bar);
  scroll-padding-top: var(--under-bar);
}
.page-list__choice {
  display: none;
}
/* Beside the names, the open part would be narrower than on a phone. */
@container page-list (max-width: 620px) {
  .page-list__names {
    display: none;
  }
  .page-list__choice {
    display: block;
    margin: 12px 14px 0;
  }
}
</style>
