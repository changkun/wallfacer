<script setup lang="ts">
import AppDialog from '../ui/AppDialog.vue';
import { PLACES, SHORTCUTS, keysOf, type Shortcut, type ShortcutId } from '../ui/shortcuts';
import { useUiStore } from '../stores/ui';

const ui = useUiStore();

const groups = new Map<Shortcut['where'], ShortcutId[]>();
for (const id of Object.keys(SHORTCUTS) as ShortcutId[]) {
  const { where } = SHORTCUTS[id];
  groups.set(where, [...(groups.get(where) ?? []), id]);
}
</script>

<template>
  <AppDialog :open="ui.showShortcuts" size="wide" title="Shortcuts" @close="ui.showShortcuts = false">
    <div class="shortcuts">
      <section v-for="[where, ids] in groups" :key="where">
        <h3>{{ PLACES[where] }}</h3>
        <dl>
          <div v-for="id in ids" :key="id">
            <dt>{{ SHORTCUTS[id].label }}</dt>
            <dd><kbd v-for="k in keysOf(id)" :key="k" class="key">{{ k }}</kbd></dd>
          </div>
        </dl>
      </section>
    </div>
  </AppDialog>
</template>

<style scoped>
.shortcuts {
  columns: 2;
  column-gap: 32px;
}
.shortcuts section {
  break-inside: avoid;
  margin-bottom: 18px;
}
.shortcuts h3 {
  margin: 0 0 4px;
  font-size: var(--fs-base);
  font-weight: var(--fw-medium);
}
.shortcuts dl {
  margin: 0;
}
.shortcuts dl > div {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  min-height: 30px;
  border-top: 1px solid var(--rule);
}
.shortcuts dd {
  display: flex;
  gap: 3px;
  margin: 0;
}
@media (max-width: 700px) {
  .shortcuts {
    columns: 1;
  }
}
</style>
