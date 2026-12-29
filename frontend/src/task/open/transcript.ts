// What the agents of a task do, and what they print. While one works the server sends it as it
// comes, after the output of the earlier turns; otherwise it sends what it has
// kept. The steps are asked for from the last turn on that is there, and of the output as it is
// only the end.
import { onScopeDispose, ref, shallowRef, watch, type Ref } from 'vue';
import type { Task } from '../../api/types';
import { NOT_BEGUN, type Now } from '../../steps/events';
import { createTurnsReader, CUT, type TurnDone } from '../../steps/turns';
import { followText } from '../../lib/followText';
import { reason } from '../../ui/action';
import { inWorkspace } from '../../stores/openWorkspace';
import { isAgentAtWork } from '../parts';

export type View = 'steps' | 'timeline' | 'raw';

export interface Transcript {
  turns: Ref<TurnDone[]>;
  /** What the agent is at. */
  now: Ref<Now>;
  /** How many tokens the agents have used so far. */
  used: Ref<number>;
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
/** What the server puts before the end of an output that is longer. */
const LEFT_OUT = '{"type":"system","subtype":"earlier_left_out"}\n';
/** The codes for colours in a terminal, which mean nothing here. */
// eslint-disable-next-line no-control-regex
const COLOURS = /\u001b\[[0-9;]*[A-Za-z]/g;
/** How often the page follows the output. */
const FOLLOW_MS = 150;
/** An agent that is about to begin has no output yet; asked again after this. */
const AGAIN_MS = 2000;

const stepsIn = (turns: TurnDone[]) => turns.reduce((n, t) => n + t.rows.length, 0);

export function useTranscript(task: () => Task, view: Ref<View>): Transcript {
  const turns = shallowRef<TurnDone[]>([]);
  const now = shallowRef(NOT_BEGUN);
  const used = ref(0);
  const raw = ref('');
  const shortened = ref(false);
  const cut = ref(false);
  const loading = ref(true);
  const error = ref('');

  let unfollow = () => {};
  let follow: ReturnType<typeof setTimeout> | undefined;
  let again: ReturnType<typeof setTimeout> | undefined;

  function stop() {
    unfollow();
    clearTimeout(follow);
    clearTimeout(again);
    follow = undefined;
  }

  let steps = createTurnsReader();
  /** Which run of which task the steps are of. */
  const run = () => `${task().id} ${task().execution_attempt}`;
  let ofRun = run();

  function start() {
    stop();
    if (run() !== ofRun) { // the task has begun again from nothing
      ofRun = run();
      steps = createTurnsReader();
      turns.value = [];
      raw.value = '';
      now.value = NOT_BEGUN;
      used.value = 0;
    }
    if (view.value === 'raw') followRaw();
    else followSteps();
  }

  /** Follows the output that query chooses. show is called a few times a second, and when all is there. */
  function read(query: string, onText: (chunk: string) => void, show: (over: boolean) => void) {
    const shown = (over: boolean) => {
      follow = undefined;
      show(over);
      loading.value = false;
    };
    unfollow = followText(inWorkspace(`/tasks/${task().id}/logs?${query}`), {
      onText: (chunk) => {
        onText(chunk);
        follow ??= setTimeout(() => shown(false), FOLLOW_MS);
      },
      onEnd: () => {
        clearTimeout(follow);
        shown(true);
        error.value = '';
        if (isAgentAtWork(task())) again = setTimeout(start, AGAIN_MS);
      },
      onRefused: (why) => {
        clearTimeout(follow);
        loading.value = false;
        error.value = reason(why);
      },
      onLost: start,
    });
  }

  function followSteps() {
    loading.value = !turns.value.length;
    steps.begin();
    read(`format=events&after=${steps.whole()}`, steps.push, (over) => {
      if (over) steps.finalize();
      const read = steps.turns();
      // The last turn is read again from its beginning. What is on the page stays there until as
      // much has arrived.
      if (!over && stepsIn(read) < stepsIn(turns.value)) return;
      turns.value = read;
      now.value = steps.now();
      used.value = steps.used();
      cut.value = steps.cut();
    });
  }

  function followRaw() {
    loading.value = !raw.value;
    let text = '';
    let long = false;
    read(`last=${RAW_LIMIT}`, (chunk) => {
      text += chunk.replace(COLOURS, '');
      if (text.startsWith(LEFT_OUT)) { text = text.slice(LEFT_OUT.length); long = true; }
      if (text.length > RAW_LIMIT) { text = text.slice(-RAW_LIMIT); long = true; }
    }, (over) => {
      if (!over && text.length < raw.value.length) return;
      raw.value = text;
      shortened.value = long;
      cut.value = text.includes(CUT);
    });
  }

  // Another turn, and the end of the work, are a new output. An agent goes on after its parts.
  watch(() => [run(), task().status, isAgentAtWork(task()), task().turns, view.value === 'raw'].join(), start, { immediate: true });
  onScopeDispose(stop);
  return { turns, now, used, raw, shortened, cut, loading, error, reload: start };
}
