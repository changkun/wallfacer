<script setup lang="ts">
// The number or the dot at the entry of a page. The name of the entry has it in words.
import type { PageSign } from './pageSigns';

defineProps<{ sign: PageSign }>();
</script>

<template>
  <span
    class="page-sign" :class="sign.count ? 'page-sign--count' : ['page-sign--dot', sign.tone && `page-sign--${sign.tone}`]"
    :title="sign.text" aria-hidden="true"
  >{{ sign.count }}</span>
</template>

<style scoped>
.page-sign {
  flex: none;
}
.page-sign--count {
  min-width: 16px;
  box-sizing: border-box;
  padding: 0 4px;
  border-radius: var(--r-sm);
  background: var(--gold);
  color: var(--gold-fg);
  font-size: var(--fs-9);
  font-weight: var(--fw-medium);
  font-variant-numeric: tabular-nums;
  line-height: 16px;
  text-align: center;
}
.page-sign--dot {
  width: 7px;
  height: 7px;
  border-radius: 50%;
  background: var(--accent);
}
.page-sign--wrong {
  background: var(--err);
}
.page-sign--waits {
  background: var(--gold);
}
</style>
