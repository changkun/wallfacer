<script setup lang="ts">
// What the person allows when this computer is connected to latere.ai, in the words of the program
// that connects it. Nothing is connected before they agree.
import type { LatereTerms } from '../api/types.gen';
import { fromServer, t } from '../i18n';
import AppDialog from '../ui/AppDialog.vue';
import MarkdownText from '../ui/MarkdownText.vue';

defineProps<{ terms: LatereTerms; busy: boolean; wrong?: string }>();
const emit = defineEmits<{ agree: []; close: [] }>();
</script>

<template>
  <AppDialog open size="wide" :title="t('Connect this computer to {0}?', 'latere.ai')" @close="emit('close')">
    <div v-for="fact in terms.facts" :key="fact.text" class="terms__fact">
      <MarkdownText :text="fromServer(fact.text)" />
      <ul v-if="fact.items">
        <li v-for="item in fact.items" :key="item">{{ fromServer(item) }}</li>
      </ul>
      <p v-if="fact.note">{{ fromServer(fact.note) }}</p>
    </div>
    <p v-if="wrong" class="terms__wrong" role="alert">{{ wrong }}</p>
    <template #foot>
      <button type="button" class="btn ghost" @click="emit('close')">Cancel</button>
      <button type="button" class="btn" :disabled="busy" @click="emit('agree')">Connect</button>
    </template>
  </AppDialog>
</template>

<style scoped>
.terms__fact {
  line-height: 1.5;
}
.terms__fact + .terms__fact {
  margin-top: 12px;
}
.terms__fact > p {
  margin: 0;
}
.terms__fact > ul {
  display: flex;
  flex-wrap: wrap;
  gap: 2px 14px;
  margin: 2px 0;
  padding: 0;
  list-style: none;
  color: var(--ink-2);
  overflow-wrap: anywhere;
}
.terms__wrong {
  margin: 12px 0 0;
  color: var(--err-ink);
}
</style>
