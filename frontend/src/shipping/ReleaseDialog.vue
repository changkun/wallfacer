<script setup lang="ts">
// Makes a release of what is on the branch. Everybody can see a tag and it is
// never moved, so the dialog says what will happen and only a person presses.
import { computed, ref } from 'vue';
import { useRouter } from 'vue-router';
import { ApiError } from '../api/client';
import { fromServer, t } from '../i18n';
import { ago } from '../lib/format';
import { hookFileLink } from '../lib/links';
import { useNow } from '../lib/useNow';
import { FIRST, useProjectsStore } from '../projects/projects';
import { call } from '../stores/call';
import { useAction } from '../ui/action';
import AppDialog from '../ui/AppDialog.vue';
import AppSegments from '../ui/AppSegments.vue';
import AppSelect from '../ui/AppSelect.vue';
import LoadState from '../ui/LoadState.vue';
import MarkdownField from '../ui/markdown/MarkdownField.vue';
import { useResource } from '../ui/resource';
import { useToastStore } from '../ui/toast';
import { amountOf } from './answer';
import type { Repository } from './facts';
import { included, isTag, releasable } from './release';

const props = defineProps<{ repository: Repository }>();
const emit = defineEmits<{ close: []; released: [] }>();

const toasts = useToastStore();
const router = useRouter();

const OTHER = '';
const now = useNow();
const commit = ref(props.repository.releasable);
const commits = releasable(props.repository).map((c) => ({ value: c.came_with, label: `${c.came_with.slice(0, 8)}  ${c.title}`, hint: ago(c.at, now.value) }));
const choices = [...props.repository.next.map((v) => ({ value: v, label: v })), { value: OTHER, label: t('Another') }];
/** What the release begins with. A version that was chosen and notes that were written stay when the commit is another one. */
const draft = useResource((signal) => call('GET /shipping/release', { query: { folder: props.repository.folder, commit: commit.value }, signal }), { reloadOn: [commit] });
const picked = ref<string | null>(null);
const chosen = computed({ get: () => picked.value ?? (draft.data.value?.version || OTHER), set: (is) => { picked.value = is; } });
const typed = ref('');
const version = computed(() => chosen.value || typed.value.trim());

const reason = ref('');

const written = ref<string | null>(null);
const notes = computed({ get: () => written.value ?? draft.data.value?.notes ?? '', set: (text) => { written.value = text; } });
const work = computed(() => included(props.repository, commit.value));
/** It takes all that has landed in the repository, also what is of other projects than the one it is made for. */
const projects = useProjectsStore();
const goingOut = computed(() => {
  const of = new Set(work.value.flatMap(({ task }) => (task ? [task.project ?? FIRST] : [])));
  return of.size > 1 ? projects.all.filter((p) => of.has(p.id)).map((p) => p.name) : [];
});

/** What git or the command said when it failed. */
const said = ref('');
/** The repository has hooks for after a release, which the person has not allowed. */
const held = ref(false);
const releasing = useAction(async () => {
  said.value = '';
  held.value = false;
  const { folder, command } = props.repository;
  try {
    const made = await call('POST /shipping/release', { body: { folder, commit: commit.value, version: version.value, notes: command ? '' : notes.value, reason: reason.value.trim() } });
    if (made.problem) toasts.push(fromServer(made.problem), { kind: 'error' });
    return made;
  } catch (e) {
    held.value = e instanceof ApiError && e.code === 'hooks_not_allowed';
    if (e instanceof ApiError && typeof e.details.output === 'string') said.value = e.details.output;
    throw e;
  }
}, { failed: t('{0} was not released.', props.repository.name), inline: true, done: (made) => t('{0} is released', made.tag) });
function allow() {
  emit('close');
  void router.push(hookFileLink(props.repository.folder));
}
async function release() {
  if (await releasing.run()) emit('released');
}
</script>

<template>
  <AppDialog open size="wide" sheet :title="t('Release {0}', repository.name)" :before-close="() => !releasing.busy()" @close="emit('close')">
    <LoadState :of="draft" failed="The version and the notes could not be loaded." :lines="10">
      <div class="release">
        <div class="release__field">
          <span class="release__label">Version</span>
          <AppSegments v-if="repository.next.length" v-model="chosen" label="Version" :options="choices" />
          <input v-if="!chosen" v-model="typed" type="text" class="field" :aria-label="repository.next.length ? t('Another version') : t('Version')" placeholder="v1.0.0" autocomplete="off" spellcheck="false">
        </div>
        <div class="release__field">
          <span class="release__label">Commit</span>
          <AppSelect v-if="commits.length > 1" v-model="commit" aria-label="Commit" block :options="commits" />
          <p v-else class="release__text"><code>{{ commit.slice(0, 8) }}</code> {{ work[0]?.title }}</p>
        </div>
        <div v-if="goingOut.length" class="release__field">
          <span class="release__label">Projects</span>
          <p class="release__text">{{ goingOut.join(t(', ')) }}</p>
        </div>
        <div v-if="repository.command" class="release__field">
          <span class="release__label">Command</span>
          <p class="release__text">
            <code>{{ repository.command.replaceAll('{version}', version || '{version}') }}</code> runs in <code>{{ repository.folder }}</code>
            and releases {{ amountOf(work) }}.
          </p>
        </div>
        <div v-else class="release__field">
          <span class="release__label">{{ t('Notes', { as: 'of a release' }) }}</span>
          <MarkdownField v-model="notes" kind="release" :label="t('Notes', { as: 'of a release' })" :rows="14" class="release__notes" />
          <span v-if="repository.waiting_next" class="row-help">Older changes are not listed.</span>
        </div>
        <div v-if="repository.by_owners" class="release__field">
          <span class="release__label">Reason</span>
          <input v-model="reason" type="text" class="field" aria-label="Reason" maxlength="300" placeholder="No owner answers, and the fix is urgent" aria-describedby="release-reason-why">
          <span id="release-reason-why" class="row-help">Only owners can release. Your reason is recorded in the tag.</span>
        </div>
      </div>
    </LoadState>
    <template #foot>
      <div v-if="releasing.error.value" class="release__error" role="alert">
        <p>{{ releasing.error.value }}</p>
        <pre v-if="said" tabindex="0">{{ said }}</pre>
        <button v-if="held" type="button" class="btn quiet at-edge" @click="allow">Allow…</button>
      </div>
      <button type="button" class="btn" :disabled="draft.loading.value || !!draft.error.value || !isTag(version) || (!!repository.by_owners && !reason.trim()) || releasing.busy()" @click="release">{{ releasing.busy() ? t('Releasing…') : t('Release {0}', version) }}</button>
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
  background: var(--tint-neutral);
  color: var(--ink-2);
  font: var(--fs-sm) / 1.5 var(--font-mono);
  white-space: pre-wrap;
}
</style>
