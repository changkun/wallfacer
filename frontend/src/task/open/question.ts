// The question with which an agent ends, in its own words and with the choices that it lists.
import { plainText } from '../../lib/plainText';
import { asksIn, lastWords } from '../lastWords';

const FENCE = /^\s*(?:```|~~~)/;

/** The paragraphs of a Markdown text, each with its place. An empty line inside of code ends none. */
function paragraphs(text: string): { from: number; text: string }[] {
  const all: { from: number; text: string }[] = [];
  let [at, inCode, open] = [0, false, false];
  for (const line of text.split('\n')) {
    if (FENCE.test(line)) inCode = !inCode;
    if (!line.trim() && !inCode) open = false;
    else if (open) all.at(-1)!.text += `\n${line}`;
    else {
      all.push({ from: at, text: line });
      open = true;
    }
    at += line.length + 1;
  }
  return all;
}

/**
 * Parts an answer that ends with a question: what comes before it, and the question with all that
 * follows. asks is what the agent has said itself that it asks: what it writes after the question,
 * such as the choice that it recommends, belongs to it then.
 */
export function askedIn(answer: string | null | undefined, asks = ''): { before: string; question: string } | null {
  const last = lastWords(answer);
  if (!last?.asks && !asks) return null;
  const text = answer ?? '';
  const isIt = ({ text: one }: { text: string }) => (last?.asks ? plainText(one).includes(last.text) : !FENCE.test(one) && asksIn(one));
  const from = paragraphs(text).findLast(isIt)?.from ?? (last?.asks ? 0 : undefined);
  return from === undefined ? { before: text.trim(), question: asks } : { before: text.slice(0, from).trim(), question: text.slice(from).trim() };
}
