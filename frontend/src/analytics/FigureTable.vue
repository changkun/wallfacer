<script setup lang="ts" generic="R extends FigureRow">
// A titled table of numbers. The columns are as wide in every table that has as
// many of them, so tables below each other line up.
import type { RouteLocationRaw } from 'vue-router';
import type { Tone } from '../lib/labels';

export interface FigureRow {
  key: string;
  name: string;
  /** More about the row, for a tooltip. */
  about?: string;
  to?: RouteLocationRaw;
  tone?: Tone;
  cells: string[];
}

defineProps<{
  title: string;
  note?: string;
  /** The heading of the first column. */
  of: string;
  columns: readonly string[];
  rows: R[];
  total?: string[];
}>();
</script>

<template>
  <section class="group" :aria-label="title">
    <div class="group-head">
      <h2>{{ title }}</h2>
      <span v-if="note" class="figures-note">{{ note }}</span>
    </div>
    <div class="figures-scroll">
      <table class="figures" :class="{ many: columns.length > 5 }" :style="{ '--columns': columns.length }">
        <thead>
          <tr><th scope="col">{{ of }}</th><th v-for="c in columns" :key="c" scope="col" class="num">{{ c }}</th></tr>
        </thead>
        <tbody>
          <tr v-for="r in rows" :key="r.key">
            <th scope="row" :title="r.about">
              <RouterLink v-if="r.to" :to="r.to" class="figures-link">{{ r.name }}</RouterLink>
              <span v-else-if="r.tone" class="state" :class="`state-${r.tone}`">{{ r.name }}</span>
              <template v-else>{{ r.name }}</template>
            </th>
            <td v-for="(c, i) in r.cells" :key="i" class="num"><slot name="cell" :row="r" :column="i">{{ c }}</slot></td>
          </tr>
        </tbody>
        <tfoot v-if="total">
          <tr><th scope="row">Total</th><td v-for="(c, i) in total" :key="i" class="num">{{ c }}</td></tr>
        </tfoot>
      </table>
    </div>
  </section>
</template>

<style scoped>
.figures-note {
  font-size: var(--fs-sm);
  color: var(--ink-3);
}
.figures-scroll {
  margin-inline: 14px;
  overflow-x: auto;
}
.figures {
  --number: 104px;
  width: 100%;
  min-width: calc(150px + var(--columns) * var(--number));
  table-layout: fixed;
  border-collapse: separate;
  border-spacing: 0;
  font-size: var(--fs-base);
}
.figures th,
.figures td {
  padding: 6px;
  text-align: left;
  font-weight: 400;
}
.figures thead th {
  border-bottom: 1px solid var(--rule);
  color: var(--ink-3);
}
.figures th:first-child {
  padding-left: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.figures tr > :last-child {
  padding-right: 0;
}
.figures .num {
  width: var(--number);
  text-align: right;
  font-variant-numeric: tabular-nums;
}
.figures.many {
  --number: 90px;
}
.figures tfoot th,
.figures tfoot td {
  border-top: 1px solid var(--rule);
  font-weight: var(--fw-medium);
}
.figures-link {
  color: inherit;
}
.figures-link:hover {
  color: var(--ink);
  text-decoration: underline;
}
@media (max-width: 720px) {
  /* The name stays while the numbers are scrolled past it. */
  .figures th:first-child {
    position: sticky;
    left: 0;
    width: 130px;
    background: var(--bg);
  }
}
</style>
