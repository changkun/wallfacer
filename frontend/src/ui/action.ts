// Everything a person does that reaches the server goes through an action. It
// runs once at a time, says so while it runs, and never fails without a word:
// the server's sentence is shown in a toast, or beside the form it came from.
import { reactive, readonly, ref, type Ref } from 'vue';
import { useToastStore, type ToastAction } from './toast';
import { t } from '../i18n';
import { sentences } from '../lib/format';

export interface ActionOptions<Args extends unknown[], T> {
  /** What did not happen, as in "The task was not started." */
  failed: string | ((...args: Args) => string);
  /** What happened, when the screen does not show it by itself. */
  done?: string | ((result: T, ...args: Args) => string);
  /** Offers to take it back, beside done. */
  undo?: (result: T, ...args: Args) => unknown;
  /** The way to what was made, beside done. */
  next?: (result: T, ...args: Args) => ToastAction;
  /** Shows the failure through error, beside the form, and not in a toast. */
  inline?: boolean;
  /** Tells apart the things a list acts on; each can be busy on its own. */
  key?: (...args: Args) => string;
}

export interface Action<Args extends unknown[]> {
  /** Whether it went through. False too for a second press while it runs. */
  run: (...args: Args) => Promise<boolean>;
  busy: (key?: string) => boolean;
  error: Readonly<Ref<string>>;
  clearError: () => void;
}

/** Ends an action without a word, because the person has changed their mind on the way. */
export class Dropped extends Error {}

/** The sentence to show for a failed request; the client puts it in the error. */
export function reason(e: unknown): string {
  return e instanceof Error && e.message ? e.message : String(e);
}

export function useAction<Args extends unknown[], T>(work: (...args: Args) => Promise<T>, options: ActionOptions<Args, T>): Action<Args> {
  const running = reactive(new Set<string>());
  const error = ref('');
  const toasts = useToastStore();

  async function run(...args: Args): Promise<boolean> {
    const key = options.key?.(...args) ?? '';
    if (running.has(key)) return false;
    running.add(key);
    error.value = '';
    let result: T;
    try {
      result = await work(...args);
    } catch (e) {
      if (e instanceof Dropped) return false;
      const failed = typeof options.failed === 'function' ? options.failed(...args) : options.failed;
      error.value = sentences(failed, reason(e));
      if (!options.inline) toasts.push(error.value, { kind: 'error' });
      return false;
    } finally {
      running.delete(key);
    }
    const done = typeof options.done === 'function' ? options.done(result, ...args) : options.done;
    if (!done) return true;
    const next = options.undo ? { label: t('Undo'), run: () => { void takeBack(result, args); } } : options.next?.(result, ...args);
    if (next) toasts.pushWithAction(done, next.label, next.run, { kind: 'success' });
    else toasts.push(done, { kind: 'success' });
    return true;
  }

  async function takeBack(result: T, args: Args) {
    try {
      await options.undo!(result, ...args);
    } catch (e) {
      toasts.push(sentences(t('Undo failed.'), reason(e)), { kind: 'error' });
    }
  }

  return {
    run,
    busy: (key) => (key === undefined ? running.size > 0 : running.has(key)),
    error: readonly(error),
    clearError: () => { error.value = ''; },
  };
}
