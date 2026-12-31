// Plays a film in the console, until it is over or somebody takes the console over.
import './film.css';
import { tell } from '../wayIn';
import type { Film } from './films';
import { Missed, Stage } from './stage';
import { holdFocus } from './still';

/** What is there at the end stays for a moment. */
const LAST_MS = 1800;

export interface Playing {
  hold: (on: boolean) => void;
  /** Ends it, and leaves the console to the person as it is now. */
  leave: () => void;
}

/** One that is held waits for the page to let it go: it was loaded while another one was playing. */
export function play(film: Film, held: boolean): Playing {
  const end = new AbortController();
  const giveFocus = holdFocus();
  let part = -1;
  const stage = new Stage(end.signal, () => { part += 1; tell({ demo: 'part', part, seconds: film.parts[part] }); });
  const leave = () => { end.abort(); giveFocus(); };
  if (held) stage.hold(true);
  stage.wait(1).then(() => { stage.part(); return film.play(stage); }).then(() => stage.wait(LAST_MS)).then(() => { tell({ demo: 'over' }); }, (e: unknown) => {
    if (end.signal.aborted) return;
    tell({ demo: 'over', missed: e instanceof Missed ? e.message : String(e) });
  }).finally(leave);
  return { hold: (on) => stage.hold(on), leave };
}
