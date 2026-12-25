// What the agents of a task print. While one works the server sends it as it
// comes, after the output of the earlier turns; otherwise it sends what it has
// kept.
import { onScopeDispose, ref, shallowRef, watch, type Ref } from 'vue';
import type { Task } from '../../api/types';
import { createTurnParser, type ActivityRow, type OutputReader } from '../../harness/claudeOutput';
import { createNormalizedParser } from '../../harness/normalizedOutput';
import { startStreamingFetch, type StreamingFetchHandle } from '../../lib/useStreamingFetch';
import { reason } from '../../ui/action';

export type View = 'steps' | 'raw';

export interface Transcript {
  rows: Ref<ActivityRow[]>;
  answer: Ref<string>;
  /** The output as it is, up to its last RAW_LIMIT characters. */
  raw: Ref<string>;
  /** Whether something has been left out at the front of raw. */
  shortened: Ref<boolean>;
  /** The server has cut off the output of a turn, which was too long to keep. */
  cut: Ref<boolean>;
  loading: Ref<boolean>;
  error: Ref<string>;
  reload: () => void;
}

const RAW_LIMIT = 400_000;
/** What the server puts in place of the rest. */
const CUT = '"subtype":"truncation_notice"';
/** The codes for colours in a terminal, which mean nothing here. */
// eslint-disable-next-line no-control-regex
const COLOURS = /\u001b\[[0-9;]*[A-Za-z]/g;
/** How often the page follows the output. */
const FOLLOW_MS = 150;
/** An agent that is about to begin has no output yet; asked again after this. */
const AGAIN_MS = 2000;

const works = (task: Task) => task.status === 'in_progress' || task.status === 'committing';

export function useTranscript(task: () => Task, view: Ref<View>): Transcript {
  const rows = shallowRef<ActivityRow[]>([]);
  const answer = ref('');
  const raw = ref('');
  const shortened = ref(false);
  const cut = ref(false);
  const loading = ref(true);
  const error = ref('');

  let stream: StreamingFetchHandle | null = null;
  let follow: ReturnType<typeof setTimeout> | undefined;
  let again: ReturnType<typeof setTimeout> | undefined;

  function stop() {
    stream?.abort();
    stream = null;
    clearTimeout(follow);
    clearTimeout(again);
    follow = undefined;
  }

  let turns = 0;
  function start() {
    stop();
    // The task has begun again from nothing, and what is on the page is gone.
    if (task().turns < turns) { rows.value = []; answer.value = ''; raw.value = ''; }
    turns = task().turns;
    // The server reads the output of every agent but Claude Code, whose steps
    // are richer than what it passes on.
    const claude = (task().sandbox || task().environment?.sandbox || 'claude') === 'claude';
    const steps = view.value === 'steps';
    const reader: OutputReader | null = steps ? (claude ? createTurnParser() : createNormalizedParser()) : null;
    let text = '';
    let [long, broken, over] = [false, false, false];

    // The output is read from its beginning each time. What is on the page
    // stays there until as much has arrived again.
    function show() {
      follow = undefined;
      if (reader) {
        if (!over && reader.rows().length < rows.value.length) return;
        rows.value = [...reader.rows()];
        answer.value = reader.answer();
      } else {
        if (!over && text.length < raw.value.length) return;
        raw.value = text;
        shortened.value = long;
      }
      cut.value = broken;
      loading.value = false;
    }

    loading.value = !(steps ? rows.value.length || answer.value : raw.value);
    let tail = '';
    stream = startStreamingFetch({
      url: `/api/tasks/${task().id}/logs${steps && !claude ? '?format=normalized' : ''}`,
      onChunk: (chunk) => {
        broken ||= (tail + chunk).includes(CUT);
        tail = chunk.slice(-CUT.length);
        reader?.push(chunk);
        if (!reader) {
          text += chunk.replace(COLOURS, '');
          if (text.length > RAW_LIMIT) { text = text.slice(-RAW_LIMIT); long = true; }
        }
        follow ??= setTimeout(show, FOLLOW_MS);
      },
      onDone: () => {
        over = true;
        clearTimeout(follow);
        reader?.finalize();
        show();
        error.value = '';
        if (works(task())) again = setTimeout(start, AGAIN_MS);
      },
      onError: (e) => {
        clearTimeout(follow);
        loading.value = false;
        error.value = reason(e);
      },
    });
  }

  // Another turn, and the end of the work, are a new output.
  watch(() => [task().id, task().status, task().turns, view.value].join(), start, { immediate: true });
  onScopeDispose(stop);
  return { rows, answer, raw, shortened, cut, loading, error, reload: start };
}
