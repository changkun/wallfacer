// What an agent leaves to the person who reads its answer: a question, or how it ended.
import { plainText } from '../lib/plainText';

export interface LastWords {
  text: string;
  /** It is a question, for which the agent waits. */
  asks: boolean;
}

const HEADING = /^#{1,6}\s/;
const LIST = /^\s*(?:[-*+•✓✔]|\d+[.)])\s/;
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

/** The last question in a paragraph, or nothing. */
const questionIn = (block: string) => sentencesOf(block).findLast((s) => ASKS.test(s));
/** Whether a paragraph asks something. */
export const asksIn = (block: string) => !!questionIn(block);

/** "Done!", "Task complete!" */
const CHEER = /^\P{L}*[\p{L}'’]+(?:\s[\p{L}'’]+){0,2}\s?!$/u;
const COLON = /\s*[:：]$/;
/** "Changes made:", "It now:" */
const introduces = (sentence: string) => COLON.test(sentence) && sentence.split(' ').length < 6;
/** The first sentence that says something, outside of lists. */
const beginning = (blocks: readonly string[]) => blocks.filter((b) => !HEADING.test(b))
  .flatMap((b) => sentencesOf(b.split('\n').filter((line) => !LIST.test(line)).join('\n')))
  .find((s) => !introduces(s) && !ASKS.test(s) && !CHEER.test(unhide(s)) && (s.includes(' ') || s.length > 12))?.replace(COLON, '.');

/**
 * The last question of an answer, when it ends with one, also when the choices are listed after
 * it. Without one, the sentence with which it begins: agents write there what they have done, and
 * at the end that their tests pass.
 */
export function lastWords(answer: string | null | undefined): LastWords | null {
  const blocks = (answer ?? '').replace(/```[\s\S]*?(?:```|$)/g, '').split(/\n\s*\n/).map((b) => b.trim()).filter((b) => b && !VERDICT.test(plainText(b)));
  const isList = (block: string) => block.split('\n').some((line) => LIST.test(line));
  const last = blocks.at(-1);
  if (!last) return null;
  const end = isList(last) ? blocks.findLast((b) => !isList(b)) ?? last : last;
  const question = [last, end].map(questionIn).find(Boolean);
  if (question) return { text: unhide(question), asks: true };
  const text = beginning(blocks) ?? sentencesOf(last.split('\n').at(-1)!).at(-1);
  return text ? { text: unhide(text), asks: false } : null;
}
