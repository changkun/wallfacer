// The title and the text of an open note while a person writes them. They are saved
// by themselves. A file that somebody else has changed meanwhile is not
// overwritten: the person then chooses between the two.
import { computed, onScopeDispose, ref, shallowRef, watch, type Ref } from 'vue';
import { useRouter } from 'vue-router';
import { ApiError } from '../api/client';
import { t } from '../i18n';
import { onReturn } from '../lib/connection';
import { useUnsaved } from '../settings/unsaved';
import { call } from '../stores/call';
import { here } from '../stores/openWorkspace';
import { useAction } from '../ui/action';
import type { Note } from './server';

/** How long somebody has to stop writing before the text is saved. */
const PAUSE_MS = 800;

/** For a component that shows one note for as long as it is mounted. onSaved gets the note as it is then. */
export function useNoteText(note: Ref<Note>, onSaved: (note: Note) => void) {
  const { id } = note.value;
  const within = here(); // Another workspace may be open when the last of it is saved.
  const title = ref(note.value.title);
  const text = ref(note.value.text);
  /** What the server has, and in which version. */
  const known = ref({ title: note.value.title, text: note.value.text, version: note.value.version });
  /** What somebody else wrote while this person did, until one of both is chosen. */
  const other = shallowRef<Note | null>(null);
  const changed = computed(() => title.value !== known.value.title || text.value !== known.value.text);

  function take(now: Note) {
    title.value = now.title;
    text.value = now.text;
    known.value = { title: now.title, text: now.text, version: now.version };
    other.value = null;
  }

  async function send() {
    const sent = { title: title.value, text: text.value };
    let now: Note;
    try {
      now = await call('PUT /notes/{note}', { within, note: id, body: { ...sent, version: known.value.version } });
    } catch (e) {
      if (!(e instanceof ApiError && e.code === 'note_changed')) throw e;
      other.value = e.details.note as Note;
      return;
    }
    // When an agent was done meanwhile, what it wrote is before what was typed.
    const typed = sent.text.trim();
    const before = now.text.endsWith(typed) ? now.text.slice(0, now.text.length - typed.length) : '';
    if (before) text.value = before + (text.value === sent.text ? typed : text.value);
    if (title.value === sent.title && now.title !== sent.title.trim()) title.value = now.title;
    known.value = { title: now.title === sent.title.trim() ? sent.title : now.title, text: before ? before + typed : sent.text, version: now.version };
    onSaved(now);
  }
  const saving = useAction(send, { failed: t('The note was not saved.'), inline: true });
  const lastSaving = useAction(send, { failed: t('Your last changes to the note were not saved.') });

  let going: Promise<void> | null = null;
  /** Saves what was typed, and then what was typed meanwhile. */
  function save(): Promise<void> {
    going ??= (async () => {
      while (changed.value && !other.value && await saving.run()) { /* Once more. */ }
    })().finally(() => { going = null; });
    return going;
  }

  let timer: ReturnType<typeof setTimeout> | undefined;
  watch([title, text], () => {
    clearTimeout(timer);
    if (changed.value) timer = setTimeout(() => { void save(); }, PAUSE_MS);
  });
  watch(note, (now) => {
    if (now.version !== known.value.version && !changed.value && !saving.busy()) take(now);
  });
  onReturn(() => { void save(); });

  // Before a person is asked whether they want to lose it, it is saved.
  const stop = useRouter().beforeEach(async (to, from) => { if (to.path !== from.path) await save(); });
  useUnsaved(() => changed.value, t('Your last changes to the note will be lost.'));
  onScopeDispose(() => {
    stop();
    clearTimeout(timer);
    if (changed.value && !other.value && !going) void lastSaving.run();
  });

  return {
    title, text, changed, other, save,
    error: saving.error,
    /** Writes what this person has over what the other one wrote. */
    keepMine() {
      if (!other.value) return;
      known.value = { title: other.value.title, text: other.value.text, version: other.value.version };
      other.value = null;
      void save();
    },
    keepOther() { if (other.value) take(other.value); },
    /** The note is gone, and with it what was typed. */
    drop() { known.value = { ...known.value, title: title.value, text: text.value }; },
  };
}
