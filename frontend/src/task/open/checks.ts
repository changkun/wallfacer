// The lines of Checks in an open task. Requirements and hooks each are a
// source that gives such lines, and the list (TaskChecks.vue) draws them without knowing what they
// are. To add one, write a function that returns a CheckSource and name it in TaskChecks.vue.
import type { Component, ComputedRef } from 'vue';
import { t } from '../../i18n';
import type { LogoName } from '../../ui/logos';
import type { Resource } from '../../ui/resource';
import type { TaskAction } from '../actions';

/**
 * How a check stands. `passed` and `failed` are for what Wallfacer has run itself; what an agent
 * shows for its own work is `shown`, because nobody has judged it.
 */
export type Standing = 'open' | 'running' | 'shown' | 'passed' | 'failed' | 'unclear';

/** The word for what was checked before the last change of an agent. */
export const OUTDATED = t('Outdated');

export interface Check {
  /** Tells it from the other lines of the list, also after it was loaded again. */
  key: string;
  /** Where it is, before the name: the line of a file, the folder of a command. */
  where?: { text: string; title?: string };
  /** What was checked, as plain text: a requirement, a command, "Review". */
  name: string;
  /** Markdown in place of the name, all of which is shown. */
  text?: string;
  /** The rest of the line, where the state is not enough: a reason, an answer. */
  note?: string;
  /** Without it the line has no mark, as where all lines of a list stand the same. */
  standing?: Standing;
  /** Whose models have found it. */
  by?: { logo: LogoName; name: string }[];
  /** What has come of it, after the name: "Passed", "2 problems", "Screenshot". */
  word: string;
  /** A small picture at the end of the line. */
  picture?: string;
  /** What a press on the line opens below it. Without it the line does not open. */
  opens?: { is: Component; props: Record<string, unknown> };
  /** What stands below the line without a press, because the person needs it to decide. */
  below?: { is: Component; props: Record<string, unknown> };
  /** What is wrong, in words that the agent is sent to put it right. */
  fix?: string;
  /** Checks it again, where the agent can do nothing about it. */
  again?: () => Promise<unknown>;
  /** What can be done with the task that settles it, by the name that it has here. */
  step?: { id: TaskAction; label: string; title?: string; merges?: boolean };
}

export interface CheckSource {
  checks: ComputedRef<Check[]>;
  /** What the lines are loaded from, and the sentence for when that failed. */
  of?: Resource<unknown>;
  failed?: string;
  /** How many lines have room until they are loaded, of those that are open and of all the others. */
  room?: () => { open: number; rest: number };
}

/** Whether a line is for the person to deal with now, and not one of those that are folded. */
export const isOpen = ({ standing }: Check) => standing === 'failed' || standing === 'unclear' || standing === 'running';

/** What the agent is sent to put right what is wrong. */
export const toFix = (checks: readonly Check[]) => [
  'Put this right, and check that it holds:',
  checks.flatMap((c) => c.fix ?? []).map((says) => `- ${says.trim().replaceAll('\n', '\n  ')}`).join('\n'),
].join('\n\n');
