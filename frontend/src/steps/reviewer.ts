// What reviewers answer in the forms that the server reads, in words for a person.
import { t } from '../i18n';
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
    ...requirements.filter((r) => !r.met).map((r) => `- ${r.number ? t('Requirement {0}: {1}', r.number, r.why || t('Not met')) : r.why || t('Not met')}`),
    ...faults.filter((f) => f.says).map((f) => `- ${f.file ? `\`${[f.file, f.line].filter(Boolean).join(':')}\`: ` : ''}${f.says}`),
  ];
  const passed = /^\W*pass/i.test(verdict) && !against.length;
  return [passed ? HOOK_OUTCOME.passed : HOOK_OUTCOME.failed, ...against].join('\n');
}

/** A reviewer in a debate answers in lines that begin with a word: each fault, where it is and how it is seen, and later what becomes of it. */
const NONE = /^[^\w\n]*NO FAULTS[^\w\n]*$/gm;
const POINT = /^[^\w\n]*(?:FAULT(?: F\d+)?:|(KEEP|WITHDRAW) F\d+(?::|$))[* \t]*(.*?)\**$/gm;

function roundInWords(text: string): string {
  if (text.search(POINT) < 0) return text.replace(NONE, t('No faults found'));
  return text
    .replace(NONE, '')
    .replace(POINT, (_, how: string | undefined, says: string) => (how === 'WITHDRAW' ? `\n**${REVIEW_FAULT_STATE.withdrawn}** ${says}\n` : `\n**${says || t('Kept', { as: 'objection' })}**\n`))
    .replace(/^[^\w\n]*WHERE:[*` \t]*(.*?)[*` \t]*$/gm, '\n`$1`\n')
    .replace(/^[^\w\n]*SHOWN:[* \t]*/gm, '\n')
    .replace(/\n{3,}/g, '\n\n')
    .trim();
}

/** Any other text stays as it is. */
export function reviewInWords(text: string): string {
  const found = verdictIn(text);
  if (!found) return roundInWords(text);
  const before = text.slice(0, found.at).replace(/```\w*\s*$/, '').trim();
  return [before, wordsOf(found.verdict)].filter(Boolean).join('\n\n');
}
