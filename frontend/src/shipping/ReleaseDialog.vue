<script setup lang="ts">
// Makes a release of what is on the branch. Everybody can see a tag and it is
// never moved, so the dialog says what will happen and only a person presses.
import { computed, ref } from 'vue';
import { api, ApiError } from '../api/client';
import type { ReleaseRequest, ReleaseResult } from '../api/types.gen';
import { ago, plural } from '../lib/format';
import { useNow } from '../lib/useNow';
import { inWorkspace } from '../stores/openWorkspace';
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
// Before the first release nothing says what a version looks like here.
const chosen = ref(props.repository.next[0] ?? OTHER);
const typed = ref('');
const version = computed(() => chosen.value || typed.value.trim());

const reason = ref('');

const written = ref<string | null>(null);
const notes = computed({ get: () => written.value ?? notesOf(props.repository, commit.value), set: (text) => { written.value = text; } });
const work = computed(() => included(props.repository, commit.value));

/** What git or the command said when it failed. */
const said = ref('');
const releasing = useAction(async () => {
  said.value = '';
  const body: ReleaseRequest = { folder: props.repository.folder, commit: commit.value, version: version.value, notes: props.repository.command ? '' : notes.value, reason: reason.value.trim() };
  try {
    return await api<ReleaseResult>('POST', inWorkspace('/shipping/release'), body);
  } catch (e) {
    if (e instanceof ApiError && typeof e.details.output === 'string') said.value = e.details.output;
    throw e;
  }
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
        <AppSegments v-if="repository.next.length" v-model="chosen" label="Version" :options="choices" />
        <input v-if="!chosen" v-model="typed" type="text" class="field" :aria-label="repository.next.length ? 'Another version' : 'Version'" placeholder="v1.0.0" autocomplete="off" spellcheck="false">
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
      <label v-if="repository.by_owners" class="release__field">
        <span class="release__label">Why you release it</span>
        <input v-model="reason" type="text" class="field" maxlength="300" placeholder="No owner answers, and the fix is urgent">
        <span class="row-help">In your organization only owners make releases. The tag has your reason.</span>
      </label>
    </div>
    <template #foot>
      <div v-if="releasing.error.value" class="release__error" role="alert">
        <p>{{ releasing.error.value }}</p>
        <pre v-if="said" tabindex="0">{{ said }}</pre>
      </div>
      <button type="button" class="btn ghost" :disabled="releasing.busy()" @click="emit('close')">Cancel</button>
      <button type="button" class="btn" :disabled="!isTag(version) || (!!repository.by_owners && !reason.trim()) || releasing.busy()" @click="release">{{ releasing.busy() ? 'Releasing…' : `Release ${version}` }}</button>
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
  min-width: 0;
  font-size: var(--fs-base);
}
.release__error p {
  margin: 0;
  color: var(--err-ink);
}
.release__error pre {
  max-height: 180px;
  margin: 6px 0 0;
  padding: 8px 10px;
  overflow: auto;
  border-radius: var(--r-sm);
  background: var(--bg-sunk);
  color: var(--ink-2);
  font: var(--fs-sm) / 1.5 var(--font-mono);
  white-space: pre-wrap;
}
</style>
