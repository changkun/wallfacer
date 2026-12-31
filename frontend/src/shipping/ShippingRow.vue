<script setup lang="ts">
// One line of the page Shipping: its mark, its name and the one fact that matters now, then
// what can be done. A press anywhere opens what it is about. What it has below the line comes
// with the arrow after the fact, and with a press on the line where it is about nothing that
// has a page.
import { computed, ref } from 'vue';
import type { RouteLocationRaw } from 'vue-router';
import { t } from '../i18n';
import AppIcon from '../ui/AppIcon.vue';
import { besideControls } from '../ui/besideControls';
import type { IconName } from '../ui/icons';
import PersonMark from '../ui/PersonMark.vue';
import StateGlyph from '../ui/StateGlyph.vue';
import { GLYPH_OF, type Dot, type Part } from './facts';

const props = defineProps<{
  dot?: Dot; state?: string; /** Its mark while no state has to be known. */ icon?: IconName; name: string; to?: RouteLocationRaw; href?: string;
  /** When it was, at the end of the line. */
  mark?: string;
  person?: string; /** What is known of the person, in place of the name. */ who?: string;
  fact?: string; /** The fact calls for a look. */ lacks?: boolean; hint?: string; /** What the line has below it. Without it there is nothing to open. */ opens?: Part;
}>();
/** What the arrow opens, as its tooltip and with the name of the line. */
const below = computed(() => {
  const { opens, name } = props;
  return opens && {
    checks: [t('Checks'), t('Checks of {0}', name)],
    reviews: [t('Reviews'), t('Reviews of {0}', name)],
    both: [t('Reviews and checks'), t('Reviews and checks of {0}', name)],
    changes: [t('Changes'), t('Changes of {0}', name)],
    details: [t('Details'), t('Details of {0}', name)],
    output: [t('Output'), t('Output of {0}', name)],
    reason: [t('Reason'), t('Reason of {0}', name)],
  }[opens];
});
const open = defineModel<boolean>('open', { default: false });
const toggle = () => { open.value = !open.value; };
const row = ref<HTMLElement | null>(null);
const press = besideControls(() => { if (props.to || props.href) row.value?.querySelector<HTMLElement>('a.ship-row__name')?.click(); else if (props.opens) toggle(); });
</script>

<template>
  <li ref="row" class="ship-row" :class="{ 'ship-row--open': open && opens, 'ship-row--opens': opens || to || href }" @click="press">
    <StateGlyph v-if="dot" class="ship-row__glyph" :glyph="GLYPH_OF[dot]" :label="state ?? ''" />
    <AppIcon v-else-if="icon" class="ship-row__glyph ship-row__glyph--plain" :name="icon" :size="16" />
    <span class="ship-row__text">
      <RouterLink v-if="to" class="ship-row__name" :to="to" :title="name">{{ name }}</RouterLink>
      <a v-else-if="href" class="ship-row__name" :href="href" target="_blank" rel="noopener" :title="name">{{ name }}</a>
      <span v-else class="ship-row__name" :title="name">{{ name }}</span>
      <span v-if="$slots.beside" class="ship-row__beside"><slot name="beside" /></span>
      <span v-if="fact || $slots.fact" class="ship-row__fact" :class="{ 'ship-row__fact--lacks': lacks }" :title="hint"><slot name="fact">{{ fact }}</slot></span>
    </span>
    <button v-if="below" type="button" class="icon-btn sm ship-row__arrow" :title="below[0]" :aria-label="below[1]" :aria-expanded="open" @click="toggle"><AppIcon name="chevron-down" :size="14" /></button>
    <span v-if="$slots.default" class="ship-row__action"><slot /></span>
    <span v-if="person || mark" class="ship-row__end">
      <span v-if="person" class="ship-row__person" :title="who ?? person"><PersonMark :name="person" :size="18" /></span>
      <span class="ship-row__mark" :title="hint">{{ mark }}</span>
    </span>
    <div v-if="open && opens" class="ship-row__below" @click.stop>
      <slot name="below" />
      <div v-if="$slots.acts" class="ship-row__acts"><slot name="acts" /></div>
    </div>
  </li>
</template>

<style scoped>
/* Its ground reaches past the text, which stands at the edge of what is around it. */
.ship-row {
  display: grid;
  grid-template: minmax(var(--h-control), auto) auto / auto minmax(0, auto) auto minmax(0, 1fr) auto auto;
  align-items: center;
  margin: 0 -10px;
  padding: 0 10px;
  border-radius: var(--r-sm);
  color: var(--ink);
  font-size: var(--fs-base);
  transition: background-color var(--dur-hover);
}
.ship-row + .ship-row {
  margin-top: 2px;
}
.ship-row--opens:hover:not(.ship-row--open) {
  background: var(--bg-hover);
}
.ship-row--opens {
  cursor: pointer;
}
.ship-row__glyph {
  margin-right: 10px;
}
.ship-row__glyph--plain {
  color: var(--ink-3);
}
.ship-row__text {
  grid-column: 2;
  display: flex;
  align-items: baseline;
  gap: 10px;
  min-width: 0;
}
.ship-row__name {
  overflow: hidden;
  color: var(--ink);
  font-weight: var(--fw-medium);
  line-height: 20px;
  text-decoration: none;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.ship-row__beside {
  flex: none;
  color: var(--ink-3);
  font-size: var(--fs-sm);
}
/* What it is called matters more than the end of a long fact. */
.ship-row__fact {
  flex: 0 1000 auto;
  overflow: hidden;
  color: var(--ink-3);
  font-size: var(--fs-sm);
  text-overflow: ellipsis;
  white-space: nowrap;
}
.ship-row__fact--lacks {
  color: var(--warn-ink);
}
.ship-row__arrow {
  grid-column: 3;
  margin-left: 4px;
}
.ship-row__arrow > svg {
  transition: transform var(--dur-hover);
}
.ship-row__arrow[aria-expanded='true'] > svg {
  transform: rotate(180deg);
}
.ship-row__action {
  grid-column: 5;
  margin-left: 10px;
}
/* As wide in each row, so that people and times are two columns. */
.ship-row__end {
  grid-column: 6;
  display: flex;
  align-items: center;
  gap: 8px;
  min-width: 90px;
  margin-left: 14px;
}
.ship-row__mark {
  margin-left: auto;
  color: var(--ink-3);
  font-size: var(--fs-sm);
  font-variant-numeric: tabular-nums;
  text-align: right;
  white-space: nowrap;
}
.ship-row__below {
  grid-column: 2 / -1;
  min-width: 0;
  padding: 0 0 10px;
  color: var(--ink-2);
  line-height: 1.6;
  cursor: auto;
}
.ship-row__below :deep(> p) {
  margin: 0;
  overflow-wrap: anywhere;
}
.ship-row__below :deep(> p > a) {
  color: var(--ink);
}
.ship-row__below :deep(> ul) {
  margin: 0;
  padding: 0;
  list-style: none;
}
.ship-row__below :deep(> ul + ul) {
  margin-top: 2px;
}
.ship-row__acts {
  display: flex;
  flex-wrap: wrap;
  gap: 4px;
  margin: 2px 0 0 calc(-1 * var(--beside));
}
/* The fact stands right below the name, and what can be done beside both. */
@media (max-width: 600px) {
  .ship-row__text {
    flex-direction: column;
    align-items: stretch;
    gap: 0;
    padding-block: 6px;
  }
  .ship-row__fact {
    flex: none;
    line-height: 18px;
  }
  /* The page of the row has them. */
  .ship-row__beside,
  .ship-row__person {
    display: none;
  }
  .ship-row__end {
    min-width: 0;
    margin-left: 8px;
  }
}
</style>
