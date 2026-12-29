// The question with which an agent ends, in its own words and with the choices that it lists.
import { plainText } from '../../lib/plainText';
import { lastWords } from '../lastWords';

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

/** Parts an answer that ends with a question: what comes before it, and the question with all that follows. */
export function askedIn(answer: string | null | undefined): { before: string; question: string } | null {
  const last = lastWords(answer);
  if (!answer || !last?.asks) return null;
  const from = paragraphs(answer).findLast((p) => plainText(p.text).includes(last.text))?.from ?? 0;
  return { before: answer.slice(0, from).trim(), question: answer.slice(from).trim() };
}
