<script setup lang="ts">
// The path of a file on this computer, saved when the person leaves the field.
import { ref, watch } from 'vue';
import { t } from '../i18n';
import { useAction } from '../ui/action';

const props = defineProps<{ label: string; /** What the person has to do first. */ first?: string; value: string; placeholder: string; save: (path: string) => Promise<void> }>();
const typed = ref(props.value);
watch(() => props.value, (now) => { typed.value = now; });

const saving = useAction(props.save, { failed: t('Not saved.'), inline: true });
async function commit() {
  const path = typed.value.trim();
  if (path === props.value) return saving.clearError();
  await saving.run(path);
}
</script>

<template>
  <div class="row row-stacks">
    <span class="row-main">
      <span class="row-title">{{ label }}</span>
      <span v-if="saving.error.value" class="row-help speech-path__wrong" role="alert">{{ saving.error.value }}</span>
      <span v-else-if="first" class="row-help">{{ first }}</span>
    </span>
    <span v-if="$slots.default" class="row-end"><slot /></span>
    <input v-model="typed" class="row-end field" type="text" :aria-label="label" :placeholder="placeholder" autocomplete="off" spellcheck="false" @change="commit">
  </div>
</template>

<style scoped>
.speech-path__wrong {
  color: var(--err-ink);
}
</style>
