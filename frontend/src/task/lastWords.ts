// What an agent leaves to the person who reads its answer: a question, or how it ended.
import { plainText } from '../lib/plainText';

export interface LastWords {
  text: string;
  /** It is a question, for which the agent waits. */
  asks: boolean;
}

const HEADING = /^#{1,6}\s/;
const LIST = /^\s*(?:[-*+]|\d+[.)])\s/;
/** What an agent that checks work writes at the end for Wallfacer. */
const VERDICT = /^(?:PASS|FAIL)$/;
const ASKS = /[?？][)»]*$/;
/** Code, and what somebody else has said or a program has printed. */
const QUOTED = /`[^`\n]+`|"[^"\n]{1,200}"|“[^”\n]{1,200}”/g;
const ENDS = '?？!！.。';
const HIDDEN = 0xe000; // characters that no text has

/** Hides what ends a sentence inside of code and quotations: the agent neither asks nor ends there. */
const hide = (text: string) => text.replace(QUOTED, (quoted) => quoted.replace(/[?？!！.。]/g, (c) => String.fromCharCode(HIDDEN + ENDS.indexOf(c))));
const unhide = (text: string) => text.replace(/[\ue000-\ue005]/g, (c) => ENDS[c.charCodeAt(0) - HIDDEN]);

const segmenter = new Intl.Segmenter(undefined, { granularity: 'sentence' });
const sentencesOf = (markdown: string) => [...segmenter.segment(plainText(hide(markdown)))].map((s) => s.segment.trim()).filter(Boolean);

/** "Done!", "Task complete!" */
const CHEER = /^\P{L}*[\p{L}'’]+(?:\s[\p{L}'’]+){0,2}\s?!$/u;
/** The first sentence that says something: a cheer and what introduces a list do not. */
const beginning = (blocks: readonly string[]) => blocks.filter((b) => !HEADING.test(b)).flatMap((b) => sentencesOf(b).map(unhide)).find((s) => !/[:：]$/.test(s) && !CHEER.test(s) && (s.includes(' ') || s.length > 12));

/**
 * The last question of an answer, when it ends with one, also when the choices are listed after
 * it. Without one, its last sentence. The last entry of a list says little without the others, so
 * an answer that ends with a list is told by the sentence with which it begins.
 */
export function lastWords(answer: string | null | undefined): LastWords | null {
  const blocks = (answer ?? '').replace(/```[\s\S]*?(?:```|$)/g, '').split(/\n\s*\n/).map((b) => b.trim()).filter((b) => b && !VERDICT.test(plainText(b)));
  const isList = (block: string) => block.split('\n').some((line) => LIST.test(line));
  const last = blocks.at(-1);
  if (!last) return null;
  const end = isList(last) ? blocks.findLast((b) => !isList(b)) ?? last : last;
  const question = [last, end].map((b) => sentencesOf(b).findLast((s) => ASKS.test(s))).find(Boolean);
  if (question) return { text: unhide(question), asks: true };
  const text = isList(last) ? beginning(blocks.filter((b) => !isList(b))) ?? sentencesOf(last.split('\n').at(-1)!).at(-1) : sentencesOf(last).at(-1);
  return text ? { text: unhide(text), asks: false } : null;
}
