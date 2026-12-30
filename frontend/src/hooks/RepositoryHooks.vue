<script setup lang="ts">
// The file with hooks that a repository brings: whether it is allowed, and below it, after a
// press, all that it has run. Nothing of it runs before a person has read and allowed it.
import { computed, nextTick, ref, watch } from 'vue';
import type { HookFile } from '../api/types.gen';
import { fromServer, t } from '../i18n';
import { HOOK_MOMENT, REVIEW_METHOD } from '../lib/labels';
import { useAction } from '../ui/action';
import AppIcon from '../ui/AppIcon.vue';
import { factsOf, HOOK_FILE, sectionsOf } from './hookFiles';

const props = defineProps<{
  file: HookFile;
  /** The repository, where the workspace has several. */
  name?: string;
  answer: (answer: 'allowed' | 'never') => Promise<unknown>;
}>();

const open = defineModel<boolean>('open', { required: true });
const row = ref<HTMLButtonElement | null>(null);
const part = ref<HTMLElement | null>(null);
// A link opens it as well as a press on the row, and the part can end below the window.
watch(part, (opened) => {
  if (!opened) return;
  row.value?.focus();
  opened.scrollIntoView({ block: 'nearest' });
});

const asks = computed(() => props.file.state === 'asks');
const sections = computed(() => (props.file.fault ? [] : sectionsOf(props.file)));
const answering = useAction((answer: 'allowed' | 'never') => props.answer(answer), { failed: t('Your answer was not saved.'), inline: true });
async function answer(what: 'allowed' | 'never') {
  if (!await answering.run(what)) return;
  open.value = false;
  await nextTick();
  row.value?.focus();
}
</script>

<template>
  <button ref="row" type="button" class="row clickable repo-hooks" :aria-expanded="open" @click="open = !open">
    <AppIcon name="file" :size="14" />
    <span>{{ HOOK_FILE }}</span>
    <span v-if="name" class="repo-hooks__name">{{ name }}</span>
    <span v-if="asks" class="repo-hooks__state repo-hooks__state--asks">{{ file.fault ? t('Not valid') : t('Allow…') }}</span>
    <span v-else class="repo-hooks__state">{{ file.state === 'allowed' ? t('Allowed') : t('Ignored') }}</span>
    <AppIcon :name="open ? 'chevron-down' : 'chevron-right'" :size="13" />
  </button>
  <div v-if="open" ref="part" class="row repo-hooks__part" role="group" :aria-label="name ? t('{0} of {1}', { as: 'file' }, HOOK_FILE, name) : HOOK_FILE">
    <p v-if="file.fault" class="repo-hooks__fault">{{ fromServer(file.fault) }}</p>
    <section v-for="s in sections" :key="s.moment">
      <h4>{{ HOOK_MOMENT[s.moment] }}</h4>
      <p v-if="!s.lines.length" class="repo-hooks__none">None</p>
      <ol v-else>
        <li v-for="(line, i) in s.lines" :key="i" :class="line.change && `is-${line.change}`">
          <span v-if="line.change" class="repo-hooks__sign" role="img" :aria-label="line.change === 'added' ? t('Added') : t('Removed')"><AppIcon :name="line.change === 'added' ? 'add' : 'minus'" :size="12" /></span>
          <code v-if="line.hook.run">{{ line.hook.run }}</code>
          <span v-else-if="line.hook.ask" class="repo-hooks__ask"><span role="img" aria-label="Agent"><AppIcon name="robot" :size="13" /></span>{{ line.hook.ask }}</span>
          <span v-else-if="line.hook.review" class="repo-hooks__ask"><span role="img" aria-label="Review"><AppIcon name="review" :size="13" /></span>{{ REVIEW_METHOD[line.hook.review] }}</span>
          <span class="repo-hooks__facts"><span v-for="f in factsOf(line.hook)" :key="f.name">{{ t('{0}: {1}', f.name, f.value) }}</span></span>
        </li>
      </ol>
    </section>
    <p v-if="answering.error.value" class="repo-hooks__fault" role="alert">{{ answering.error.value }}</p>
    <div class="repo-hooks__foot">
      <button v-if="file.state !== 'never'" type="button" class="btn quiet" :class="{ 'at-end': file.fault }" :disabled="answering.busy()" @click="answer('never')">Ignore</button>
      <button v-if="file.state !== 'allowed' && !file.fault" type="button" class="btn" :class="{ ghost: !asks }" :disabled="answering.busy()" @click="answer('allowed')">Allow</button>
    </div>
  </div>
</template>

<style scoped>
.repo-hooks {
  width: 100%;
  background: none;
  text-align: left;
}
.repo-hooks__name {
  overflow: hidden;
  color: var(--ink-3);
  text-overflow: ellipsis;
  white-space: nowrap;
}
.repo-hooks__state {
  flex: none;
  margin-left: auto;
  margin-right: -8px; /* nearer to the arrow, which is of the same thing */
  color: var(--ink-3);
}
.repo-hooks__state--asks {
  padding: 1px 8px;
  border-radius: var(--r-sm);
  background: var(--gold);
  color: var(--gold-fg);
}
.repo-hooks__part {
  flex-direction: column;
  align-items: stretch;
  gap: 12px;
  padding-block: 4px 16px;
  font-size: var(--fs-base);
  scroll-margin-top: 40px; /* the row */
}
h4 {
  margin: 0 0 4px;
  color: var(--ink-2);
  font-size: var(--fs-base);
  font-weight: 400;
}
ol {
  margin: 0;
  padding: 0;
  overflow: hidden;
  border-radius: var(--r-sm);
  background: var(--tint-neutral);
  list-style: none;
}
li {
  position: relative;
  display: grid;
  gap: 2px;
  padding: 6px 10px;
}
.is-added,
.is-removed {
  padding-left: 28px;
}
.is-added {
  background: color-mix(in srgb, var(--ok) 14%, transparent);
}
.is-removed {
  background: var(--tint-red);
}
.repo-hooks__sign {
  position: absolute;
  top: 6px;
  left: 9px;
}
.repo-hooks__sign,
.repo-hooks__ask > span {
  display: flex;
  align-items: center;
  height: calc(var(--fs-sm) * 1.5);
}
code {
  font: var(--fs-sm) / 1.5 var(--font-mono);
  white-space: pre-wrap;
  overflow-wrap: anywhere;
}
.repo-hooks__ask {
  display: flex;
  gap: 6px;
  font-size: var(--fs-sm);
  line-height: 1.5;
  white-space: pre-wrap;
  overflow-wrap: anywhere;
}
.repo-hooks__facts {
  display: flex;
  flex-wrap: wrap;
  gap: 0 14px;
  color: var(--ink-2);
  font-size: var(--fs-sm);
  overflow-wrap: anywhere;
}
.repo-hooks__none {
  margin: 0;
  color: var(--ink-3);
}
.repo-hooks__fault {
  margin: 0;
  color: var(--err-ink);
}
.repo-hooks__foot {
  display: flex;
  flex-wrap: wrap;
  justify-content: flex-end;
  gap: 8px;
}
</style>
