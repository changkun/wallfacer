<script setup lang="ts">
// Makes a release of what is on the branch. Everybody can see a tag and it is
// never moved, so the dialog says what will happen and only a person presses.
import { computed, ref } from 'vue';
import { api } from '../api/client';
import type { ReleaseRequest, ReleaseResult } from '../api/types.gen';
import { ago, plural } from '../lib/format';
import { useNow } from '../lib/useNow';
import { useAction } from '../ui/action';
import AppDialog from '../ui/AppDialog.vue';
import AppSegments from '../ui/AppSegments.vue';
import AppSelect from '../ui/AppSelect.vue';
import MarkdownField from '../ui/markdown/MarkdownField.vue';
import type { Repository } from './facts';
import { included, isTag, notesOf, releasable } from './release';

const props = defineProps<{ repository: Repository }>();
const emit = defineEmits<{ close: []; released: [] }>();

const OTHER = '';
const now = useNow();
const commit = ref(props.repository.releasable);
const commits = releasable(props.repository).map((c) => ({ value: c.commit, label: `${c.commit.slice(0, 8)}  ${c.title}`, hint: ago(c.at, now.value) }));
const choices = [...props.repository.next.map((v) => ({ value: v, label: v })), { value: OTHER, label: 'Another' }];
const chosen = ref(props.repository.next[0]);
const typed = ref('');
const version = computed(() => chosen.value || typed.value.trim());

const written = ref<string | null>(null);
const notes = computed({ get: () => written.value ?? notesOf(props.repository, commit.value), set: (text) => { written.value = text; } });
const work = computed(() => included(props.repository, commit.value));

const releasing = useAction(() => {
  const body: ReleaseRequest = { folder: props.repository.folder, commit: commit.value, version: version.value, notes: props.repository.command ? '' : notes.value };
  return api<ReleaseResult>('POST', '/api/shipping/release', body);
}, { failed: `${props.repository.name} was not released.`, inline: true, done: (made) => `${made.tag} is released` });
async function release() {
  if (await releasing.run()) emit('released');
}
</script>

<template>
  <AppDialog open :title="`Release ${repository.name}`" :before-close="() => !releasing.busy()" @close="emit('close')">
    <div class="release">
      <div class="release__field">
        <span class="release__label">Version</span>
        <AppSegments v-model="chosen" label="Version" :options="choices" />
        <input v-if="!chosen" v-model="typed" type="text" class="field" aria-label="Another version" placeholder="v1.0.0" autocomplete="off" spellcheck="false">
      </div>
      <div class="release__field">
        <span class="release__label">Commit</span>
        <AppSelect v-if="commits.length > 1" v-model="commit" aria-label="Commit" block :options="commits" />
        <p v-else class="release__text"><code>{{ commit.slice(0, 8) }}</code> {{ work[0]?.title }}</p>
      </div>
      <div v-if="repository.command" class="release__field">
        <span class="release__label">What happens</span>
        <p class="release__text">
          <code>{{ repository.command.replaceAll('{version}', version || '{version}') }}</code> runs in <code>{{ repository.folder }}</code>.
          It releases {{ plural(work.length, 'change') }}.
        </p>
      </div>
      <div v-else class="release__field">
        <span class="release__label">Notes</span>
        <MarkdownField v-model="notes" label="Notes" :rows="6" small />
      </div>
    </div>
    <template #foot>
      <p v-if="releasing.error.value" class="release__error" role="alert">{{ releasing.error.value }}</p>
      <button type="button" class="btn ghost" :disabled="releasing.busy()" @click="emit('close')">Cancel</button>
      <button type="button" class="btn" :disabled="!isTag(version) || releasing.busy()" @click="release">{{ releasing.busy() ? 'Releasing…' : `Release ${version}` }}</button>
    </template>
  </AppDialog>
</template>

<style scoped>
.release {
  display: flex;
  flex-direction: column;
  gap: 14px;
}
.release__field {
  display: flex;
  flex-direction: column;
  align-items: flex-start;
  gap: 6px;
}
.release__field > :deep(.md-field),
.release__field > .field {
  width: 100%;
}
.release__label {
  color: var(--ink-2);
  font-size: var(--fs-sm);
  font-weight: var(--fw-medium);
}
.release__text {
  margin: 0;
  color: var(--ink-2);
  font-size: var(--fs-base);
  line-height: 1.5;
}
.release__error {
  flex: 1 1 100%;
  margin: 0;
  color: var(--err-ink);
  font-size: var(--fs-base);
  white-space: pre-wrap;
}
</style>
