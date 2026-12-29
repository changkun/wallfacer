<script setup lang="ts">
// A Markdown file as it is read.
import { computed, ref, watch } from 'vue';
import { enhanceMermaid } from '../ui/diagram/diagrams';
import { useWideTables } from '../ui/goesOn';
import { useChips } from '../ui/named';
import { readFile } from './file';
import { markdownPage } from './markdownPage';

const props = defineProps<{ text: string; folder: string; path: string }>();
const emit = defineEmits<{ open: [path: string] }>();

const host = ref<HTMLElement | null>(null);
const html = computed(() => markdownPage(props.text, props.folder, props.path));
useChips(host, () => html.value);
useWideTables(host, () => html.value);

watch([html, host], (_now, _before, onCleanup) => {
  if (!host.value) return;
  void enhanceMermaid(host.value);
  const made: string[] = [];
  let over = false;
  onCleanup(() => {
    over = true;
    made.forEach((address) => URL.revokeObjectURL(address));
  });
  /** One that cannot be read leaves the words that stand for it. */
  async function draw(picture: HTMLImageElement) {
    const file = await readFile({ workspace: props.folder, path: picture.dataset.file! }).catch(() => null);
    const content = file?.kind === 'text' && /\.svg$/i.test(picture.dataset.file!) ? new Blob([file.text], { type: 'image/svg+xml' }) : file?.kind === 'binary' && file.picture;
    if (over || !content) return;
    picture.src = URL.createObjectURL(content);
    made.push(picture.src);
  }
  for (const picture of host.value.querySelectorAll<HTMLImageElement>('img[data-file]')) void draw(picture);
}, { flush: 'post' });

function onClick(e: MouseEvent) {
  const link = (e.target as Element).closest('a');
  const to = link?.getAttribute('href') ?? '';
  if (link?.dataset.file) emit('open', link.dataset.file);
  else if (to.startsWith('#')) host.value?.querySelector(`[id="${CSS.escape(decodeURIComponent(to.slice(1)))}"]`)?.scrollIntoView();
  else return;
  e.preventDefault();
}
</script>

<template>
  <div class="markdown-file" tabindex="0">
    <!-- eslint-disable-next-line vue/no-v-html -- made by renderDocument -->
    <div ref="host" class="prose-content is-file markdown-file__text" @click="onClick" v-html="html" />
  </div>
</template>

<style scoped>
.markdown-file {
  flex: 1;
  min-height: 0;
  padding: 24px 32px calc(48px + var(--foot-room));
  overflow-y: auto;
}
.markdown-file__text {
  max-width: 760px;
  margin: 0 auto;
  overflow-wrap: break-word;
}
@media (max-width: 900px) {
  .markdown-file {
    padding: 16px 16px calc(40px + var(--foot-room));
  }
}
</style>
