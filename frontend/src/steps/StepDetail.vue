<script setup lang="ts">
// What a step was given and what came of it, each part as what it is: a command, a change, code,
// a list, named values.
import { shallowRef } from 'vue';
import AppIcon from '../ui/AppIcon.vue';
import CopyButton from '../ui/CopyButton.vue';
import MarkdownText from '../ui/MarkdownText.vue';
import type { Part } from './use';

defineProps<{ parts: Part[] }>();

// The colors come after the text, which is there at once. A chat without code needs none.
const colored = shallowRef<(code: string, file: string) => string[] | null>(() => null);
void import('../lib/highlight').then(({ highlightLines }) => { colored.value = (code, file) => highlightLines(code.split('\n'), file); });
const htmlOf = (code: string, file: string) => colored.value(code, file)?.join('\n');
</script>

<template>
  <div class="detail">
    <template v-for="(part, i) in parts" :key="i">
      <div v-if="part.kind === 'command' || part.kind === 'code'" class="detail__code">
        <!-- The colors come from highlight.js, which escapes the code. -->
        <!-- eslint-disable-next-line vue/no-v-html -->
        <pre v-if="htmlOf(part.text, part.kind === 'code' ? part.path : 'command.sh')" class="hljs" v-html="htmlOf(part.text, part.kind === 'code' ? part.path : 'command.sh')" />
        <pre v-else>{{ part.text }}</pre>
        <CopyButton class="detail__copy" :text="part.text" :label="part.kind === 'command' ? t('Copy command') : t('Copy text')" />
      </div>
      <div v-else-if="part.kind === 'change'" class="detail__code">
        <div v-for="(line, n) in part.lines" :key="n" class="detail__line" :class="{ 'is-add': line.sign === '+', 'is-del': line.sign === '-' }"><span>{{ line.sign }}</span>{{ line.text }}</div>
      </div>
      <ul v-else-if="part.kind === 'list'" class="detail__list">
        <li v-for="(item, n) in part.items" :key="n" :class="`is-${item.state}`"><AppIcon v-if="item.state === 'done'" name="check" :size="13" /><span v-else class="detail__open" />{{ item.text }}</li>
      </ul>
      <dl v-else-if="part.kind === 'fields'" class="detail__fields">
        <template v-for="(field, n) in part.fields" :key="n"><dt>{{ field.name }}</dt><dd>{{ field.value }}</dd></template>
      </dl>
      <MarkdownText v-else-if="part.kind === 'words'" class="detail__words" :text="part.text" />
      <pre v-else class="detail__text" :class="{ 'detail__text--error': part.kind === 'error' }">{{ part.text }}</pre>
    </template>
  </div>
</template>

<style scoped>
.detail {
  display: flex;
  flex-direction: column;
  gap: 6px;
  margin: 4px 0 10px 28px;
}
.detail pre {
  margin: 0;
  font: var(--fs-xs) / 1.6 var(--font-mono);
  white-space: pre-wrap;
  overflow-wrap: anywhere;
}
.detail__code,
.detail__text,
.detail__fields {
  max-height: 360px;
  padding: 8px 12px;
  overflow: auto;
  border-radius: var(--r-sm);
  background: var(--tint-neutral);
}
.detail__code {
  position: relative;
  color: var(--ink);
}
.detail__code > pre {
  padding: 0 24px 0 0;
  background: none;
}
.detail__copy {
  position: absolute;
  top: 4px;
  right: 4px;
}
.detail__words {
  font-size: var(--fs-base);
  line-height: 1.55;
  color: var(--ink-2);
}
.detail__text {
  color: var(--ink-2);
}
.detail__text--error {
  background: var(--tint-red);
  color: var(--ink);
}
.detail__line {
  display: flex;
  margin: 0 -12px;
  padding: 0 12px;
  font: var(--fs-xs) / 1.6 var(--font-mono);
  white-space: pre-wrap;
  overflow-wrap: anywhere;
}
.detail__line > span {
  flex: none;
  width: 16px;
  color: var(--ink-3);
}
.detail__line.is-add {
  background: color-mix(in srgb, var(--ok) 14%, transparent);
}
.detail__line.is-del {
  background: color-mix(in srgb, var(--err) 12%, transparent);
}
.detail__list {
  display: flex;
  flex-direction: column;
  gap: 4px;
  margin: 0;
  padding: 0;
  list-style: none;
}
.detail__list > li {
  display: flex;
  align-items: center;
  gap: 8px;
}
.detail__list > .is-done {
  color: var(--ink-3);
}
.detail__list > .is-done > svg {
  color: var(--ok);
}
.detail__open {
  flex: none;
  width: 9px;
  height: 9px;
  margin: 2px;
  border: 1.5px solid var(--ink-4);
  border-radius: 50%;
}
.is-now > .detail__open {
  border-color: var(--run);
  background: var(--run);
}
.detail__fields {
  display: grid;
  grid-template-columns: minmax(80px, max-content) minmax(0, 1fr);
  gap: 4px 16px;
  margin: 0;
  font-size: var(--fs-sm);
}
.detail__fields > dt {
  color: var(--ink-3);
}
.detail__fields > dd {
  margin: 0;
  white-space: pre-wrap;
  overflow-wrap: anywhere;
}
</style>
