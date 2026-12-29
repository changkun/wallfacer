// What reviewers answer in the forms that the server reads, in words for a person.
import { HOOK_OUTCOME, REVIEW_FAULT_STATE } from '../lib/labels';

interface Verdict {
  verdict: string;
  requirements?: { number?: number; met?: boolean; why?: string }[];
  faults?: { file?: string; line?: number; says?: string }[];
}

const isVerdict = (value: Verdict | null) => typeof value?.verdict === 'string' && (Array.isArray(value.requirements) || Array.isArray(value.faults));

/** The verdict at the end of an answer, and where it begins. An agent that has worked for a while likes to talk before it. */
function verdictIn(text: string): { at: number; verdict: Verdict } | undefined {
  const whole = text.replace(/\s*(```\s*)?$/, '');
  if (!whole.endsWith('}') || !whole.includes('"verdict"')) return undefined;
  for (let at = whole.indexOf('{'); at >= 0; at = whole.indexOf('{', at + 1)) {
    try {
      const verdict = JSON.parse(whole.slice(at)) as Verdict | null;
      if (isVerdict(verdict)) return { at, verdict: verdict! };
    } catch { /* what begins here is something else */ }
  }
  return undefined;
}

/** As the server counts: who names a fault or a requirement that is not met has not passed the work. */
function wordsOf({ verdict, requirements = [], faults = [] }: Verdict): string {
  const against = [
    ...requirements.filter((r) => !r.met).map((r) => `- Requirement ${r.number ?? ''}: ${r.why || 'Not met'}`),
    ...faults.filter((f) => f.says).map((f) => `- ${f.file ? `\`${[f.file, f.line].filter(Boolean).join(':')}\`: ` : ''}${f.says}`),
  ];
  const passed = /^\W*pass/i.test(verdict) && !against.length;
  return [passed ? HOOK_OUTCOME.passed : HOOK_OUTCOME.failed, ...against].join('\n');
}

/** A reviewer in a debate writes a document with a header, a topic, and a section for each fault. */
const ROUND = /^# Critic\s+\d+\s+-\s+round\s+\d+\s+attacks[ \t]*\n+(?:aspect:[ \t]*(.*)\n*)?/m;
const FAULT = /^##[ \t]+c\d+-\d+[ \t]+\[(.+?)\](?:[ \t]+\((re-attack|withdraw)\))?[ \t]*$/gm;

const roundInWords = (text: string) => text
  .replace(ROUND, (_, topic?: string) => (/^## /m.test(text) ? '' : `No faults found${topic ? `: ${topic.trim()}` : ''}`))
  .replace(FAULT, (_, place: string, how?: string) => `**${place}**${how === 'withdraw' ? ` ${REVIEW_FAULT_STATE.withdrawn}` : ''}`)
  .replace(/^(claim|expected violation|reason):[ \t]*/gm, '')
  .replace(/^reproduction:[ \t]*/gm, 'To reproduce:\n')
  .trim();

/** Any other text stays as it is. */
export function reviewInWords(text: string): string {
  if (ROUND.test(text)) return roundInWords(text);
  const found = verdictIn(text);
  if (!found) return text;
  const before = text.slice(0, found.at).replace(/```\w*\s*$/, '').trim();
  return [before, wordsOf(found.verdict)].filter(Boolean).join('\n\n');
}
