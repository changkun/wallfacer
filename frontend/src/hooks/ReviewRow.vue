<script setup lang="ts">
// How other agents review the work before it is merged: the method, and after a press what that
// method needs. Each change is saved at once.
import { computed, nextTick, ref } from 'vue';
import type { Hook, ReviewMethod } from '../api/types.gen';
import { count } from '../lib/format';
import ModelField from '../models/ModelField.vue';
import NumberSetting from '../settings/NumberSetting.vue';
import { useConfigStore } from '../stores/config';
import { useAction } from '../ui/action';
import AppIcon from '../ui/AppIcon.vue';
import AppSelect from '../ui/AppSelect.vue';
import AppSwitch from '../ui/AppSwitch.vue';
import { tidied } from './hooks';
import { LEAST, MOST, REVIEWS, reviewersOf, withReviewers } from './review';

const props = defineProps<{ /** Undefined while nobody reviews the work. */ hook?: Hook; save: (hook?: Hook) => Promise<unknown> }>();
const config = useConfigStore();

const OFF = 'off';
const methods = computed(() => [{ value: OFF, label: 'Off' }, ...REVIEWS.map(({ method, label, title }) => {
  const missing = method === 'debate' && config.server?.debate_supported === false;
  return { value: method, label, title, hint: missing ? 'Not available on Windows' : undefined, disabled: missing };
})]);

/** What a debate may use at most. Without a number it is what is usual, which the field shows. */
const LIMITS = [
  { id: 'rounds', label: 'Rounds', usual: count(1) },
  { id: 'tokens', label: 'Tokens', usual: count(50_000) },
] as const;

const saving = useAction((hook?: Hook) => props.save(hook), { failed: 'The review was not saved.', inline: true });
const changed = (change: Partial<Hook>) => tidied({ ...props.hook, ...change });
const choose = (to: string) => saving.run(to === OFF ? undefined : { review: to as ReviewMethod });

const open = ref(false);
const reviewers = computed(() => (props.hook ? reviewersOf(props.hook) : []));
const setReviewers = (models: string[]) => saving.run(withReviewers(props.hook!, models));
const add = ref<HTMLButtonElement | null>(null);
async function remove(at: number) {
  if (!await setReviewers(reviewers.value.toSpliced(at, 1))) return;
  await nextTick();
  add.value?.focus();
}
</script>

<template>
  <div class="row review-row" role="group" aria-label="Review">
    <span class="row-title review-row__name">Review</span>
    <button v-if="hook" type="button" class="btn quiet" :aria-expanded="open" @click="open = !open">Options</button>
    <AppSelect :model-value="hook?.review ?? OFF" :options="methods" aria-label="Review" @update:model-value="choose" />
    <p v-if="saving.error.value" class="review-row__error" role="alert">{{ saving.error.value }}</p>
    <div v-if="hook && open" class="review-row__options">
      <div class="review-row__option">
        <span class="row-title">{{ hook.review === 'one' ? 'Model' : 'Reviewers' }}</span>
        <ul class="review-row__reviewers">
          <li v-for="(model, i) in reviewers" :key="i">
            <ModelField framed :model-value="model" :label="hook.review === 'one' ? 'Model' : `Reviewer ${i + 1}`" none="Automatic" @update:model-value="setReviewers(reviewers.with(i, $event))" />
            <button v-if="reviewers.length > LEAST[hook.review!]" type="button" class="icon-btn sm" :aria-label="`Remove reviewer ${i + 1}`" title="Remove" @click="remove(i)"><AppIcon name="close" :size="13" /></button>
          </li>
          <li v-if="hook.review !== 'one' && reviewers.length < MOST"><button ref="add" type="button" class="btn quiet" aria-label="Add reviewer" @click="setReviewers([...reviewers, ''])"><AppIcon name="add" :size="13" /> Add</button></li>
        </ul>
      </div>
      <div v-if="hook.review === 'consensus'" class="review-row__option">
        <span class="row-title" title="Passes only when all reviewers agree">Unanimous</span>
        <AppSwitch :on="!!hook.all" label="Unanimous" hide-label :busy="saving.busy()" @change="saving.run(changed({ all: $event }))" />
      </div>
      <template v-if="hook.review === 'debate'">
        <NumberSetting
          v-for="l in LIMITS" :key="l.id" class="review-row__option" :label="l.label" :value="hook[l.id]" :min="1" :fallback="l.usual"
          :save="(n) => save(changed({ [l.id]: n }))" :clear="() => save(changed({ [l.id]: 0 }))"
        />
      </template>
    </div>
  </div>
</template>

<style scoped>
.review-row {
  flex-wrap: wrap;
  row-gap: 6px;
}
.review-row__name {
  flex: 1 0 auto;
}
.review-row__error {
  flex: 1 1 100%;
  margin: 0;
  color: var(--err-ink);
  font-size: var(--fs-sm);
}
.review-row__options {
  display: grid;
  flex: 1 1 100%;
  gap: 10px;
  padding: 6px 0 2px 14px;
}
.review-row__option {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  padding: 0;
  border: 0;
}
.review-row__option:has(li + li) {
  align-items: flex-start;
}
.review-row__option:has(li + li) > .row-title {
  line-height: 28px;
}
.review-row__reviewers {
  display: grid;
  justify-items: end;
  gap: 6px;
  min-width: 0;
  margin: 0;
  padding: 0;
  list-style: none;
}
.review-row__reviewers > li {
  display: flex;
  align-items: center;
  gap: 4px;
  max-width: 100%;
}
</style>
