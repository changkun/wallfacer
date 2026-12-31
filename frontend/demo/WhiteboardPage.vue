<script setup lang="ts">
// The whiteboard without its tools, which have 17 MB of fonts: the drawing of the example is a
// picture, and a line below it says so. The bar, and what an agent makes of the drawing, are
// those of the console.
import drawing from './recording/drawing.svg?raw';
import { useChatWindowStore } from '../src/chat/chatWindow';
import { useSubject, useSubjectStore } from '../src/chat/subject';
import { listDrawings } from '../src/whiteboard/drawings';
import { t } from '../src/i18n';
import DrawingBar from '../src/whiteboard/DrawingBar.vue';
import { beginning, type Request } from '../src/whiteboard/requests';
import LoadState from '../src/ui/LoadState.vue';
import { useResource } from '../src/ui/resource';
import { useToastStore } from '../src/ui/toast';

const list = useResource(async (signal) => (await listDrawings(signal)).slice(0, 1));
const chat = useChatWindowStore();
const subject = useSubjectStore();
useSubject(() => (list.data.value ? { kind: 'drawing', id: list.data.value[0].id, name: list.data.value[0].name, give: async () => ({}) } : null));

function ask(what: Request) {
  subject.attach();
  chat.begin({ text: beginning(what, list.data.value![0].name, false) });
}
const toasts = useToastStore();
const refusal = () => t('The whiteboard cannot be used in the demo. Install Wallfacer to draw.');
const refuse = () => { toasts.push(refusal()); };
</script>

<template>
  <LoadState :of="list" failed="The demo could not be loaded.">
    <DrawingBar
      v-if="list.data.value" :drawing="list.data.value[0]" :drawings="list.data.value" state="saved" :saved-at="0" :saved-here="false" :empty="false" :selected="0" :shapes="false" :editing="undefined"
      @ask="ask" @act="refuse" @create="refuse" @file="refuse" @renamed="list.reload()"
    />
    <!-- eslint-disable-next-line vue/no-v-html -- the file is a part of the demo -->
    <div class="drawing" v-html="drawing" />
    <p class="refusal">{{ refusal() }}</p>
  </LoadState>
</template>

<style scoped>
.drawing {
  display: grid;
  flex: 1;
  place-items: center;
  min-height: 0;
  padding: 24px;
  background: #fff;
}
.drawing :deep(svg) {
  width: min(100%, 910px);
  height: auto;
}
.refusal {
  margin: 0;
  padding: 12px 16px;
  border-top: 1px solid var(--rule);
  color: var(--ink-3);
  font-size: var(--fs-sm);
  text-align: center;
}
/* As Excalidraw shows a drawing in the dark. */
:root[data-theme='dark'] .drawing {
  filter: invert(93%) hue-rotate(180deg);
}
</style>
