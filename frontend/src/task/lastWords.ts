// What an agent leaves to the person who reads its answer: a question, or how it ended.
import { plainText } from '../lib/plainText';

export interface LastWords {
  text: string;
  /** It is a question, for which the agent waits. */
  asks: boolean;
}

const LIST = /^\s*(?:[-*+]|\d+[.)])\s/;
/** What an agent that checks work writes at the end for Wallfacer. */
const VERDICT = /^(?:PASS|FAIL)$/;
const ASKS = /[?？]["'”’)»]*$/;

const segmenter = new Intl.Segmenter(undefined, { granularity: 'sentence' });
const sentencesOf = (text: string) => [...segmenter.segment(text)].map((s) => s.segment.trim()).filter(Boolean);

/**
 * The last question of an answer, when it ends with one, also when the choices are listed after
 * it. Without one, its last sentence.
 */
export function lastWords(answer: string | null | undefined): LastWords | null {
  const blocks = (answer ?? '').replace(/```[\s\S]*?(?:```|$)/g, '').split(/\n\s*\n/).map((b) => b.trim()).filter((b) => b && !VERDICT.test(plainText(b)));
  const isList = (block: string) => block.split('\n').some((line) => LIST.test(line));
  const last = blocks.at(-1);
  if (!last) return null;
  const end = isList(last) ? blocks.findLast((b) => !isList(b)) ?? last : last;
  const question = [last, end].map((b) => sentencesOf(plainText(b)).findLast((s) => ASKS.test(s))).find(Boolean);
  if (question) return { text: question, asks: true };
  const text = sentencesOf(plainText(isList(last) ? last.split('\n').at(-1)! : last)).at(-1);
  return text ? { text, asks: false } : null;
}
