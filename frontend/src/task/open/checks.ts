// The lines of Checks in an open task. Requirements and hooks each are a
// source that gives such lines, and the list (TaskChecks.vue) draws them without knowing what they
// are. To add one, write a function that returns a CheckSource and name it in TaskChecks.vue.
import type { Component, ComputedRef } from 'vue';
import type { LogoName } from '../../ui/logos';
import type { Resource } from '../../ui/resource';

/**
 * How a check stands. `passed` and `failed` are for what Wallfacer has run itself; what an agent
 * shows for its own work is `shown`, because nobody has judged it.
 */
export type Standing = 'open' | 'running' | 'shown' | 'passed' | 'failed' | 'unclear';

/** The word for what was checked before the last change of an agent. */
export const OUTDATED = 'Outdated';

export interface Check {
  /** Tells it from the other lines of the list, also after it was loaded again. */
  key: string;
  /** Where it is, before the name: the line of a file, the folder of a command. */
  where?: { text: string; title?: string };
  /** What was checked, as plain text: a requirement, a command, "Review". */
  name: string;
  /** The rest of the line, where the state is not enough: a reason, the worst problem. */
  note?: string;
  /** Without it the line has no mark, as where all lines of a list stand the same. */
  standing?: Standing;
  /** Whose models have found it. */
  by?: { logo: LogoName; name: string }[];
  /** What stands before the mark: "Passed", "2 problems", "Screenshot". */
  word: string;
  /** It failed before the change, and does not any more. */
  fixed?: boolean;
  /** A small picture before the word. */
  picture?: string;
  /** What a press on the line opens below it. Without it the line does not open. */
  opens?: { is: Component; props: Record<string, unknown> };
}

export interface CheckSource {
  checks: ComputedRef<Check[]>;
  /** What the lines are loaded from, and the sentence for when that failed. */
  of?: Resource<unknown>;
  failed?: string;
  /** For how many lines there is room until they are loaded. */
  room?: () => number;
}
