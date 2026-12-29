// What reviewers have against the work, one line for each. What several of them name with the
// same words is one problem.
import type { HookOutcome, ReviewFaultState, WorkVerdict } from '../../api/types.gen';
import { REVIEW_FAULT_STATE } from '../../lib/labels';
import { basename } from '../../lib/paths';
import { plainText } from '../../lib/plainText';
import type { Check, Standing } from './checks';

/** A line of a problem, with the models of the reviewers that have named it. */
export type Problem = Check & { models: string[] };

const VOTE: Record<HookOutcome, Standing> = { passed: 'passed', failed: 'failed', impossible: 'unclear', stopped: 'unclear' };

function stateOf(state: ReviewFaultState | undefined): Pick<Check, 'word' | 'standing'> {
  return { word: state ? REVIEW_FAULT_STATE[state] : '', standing: state === 'withdrawn' ? 'dismissed' : 'failed' };
}

/** Those that a reviewer has taken back come last. */
export function problemsOf(verdict: WorkVerdict): Problem[] {
  const all = new Map<string, Problem>();
  for (const { model = '', outcome, says, requirements = [], faults = [] } of verdict.votes) {
    const add = (problem: Check) => {
      const known = all.get(problem.key);
      if (!known) all.set(problem.key, { ...problem, models: [model] });
      else if (!known.models.includes(model)) known.models.push(model);
    };
    for (const r of requirements.filter((one) => !one.met)) {
      add({ key: `requirement ${r.says}`, name: plainText(r.says), note: plainText(r.why), word: 'Not met', standing: 'failed' });
    }
    for (const f of faults) {
      const place = f.file && [f.file, f.line].filter(Boolean).join(':');
      add({
        key: `fault ${place} ${f.says}`, name: plainText(f.says), note: f.answer && `Agent: ${plainText(f.answer)}`, ...stateOf(f.state),
        where: place ? { text: basename(place), title: place } : undefined,
      });
    }
    // It is all that there is to know of this vote, whoever else has said the same.
    if (says && outcome !== 'passed') add({ key: `vote ${model} ${says}`, name: plainText(says), word: '', standing: VOTE[outcome] });
  }
  const problems = [...all.values()];
  return [...problems.filter((p) => p.standing !== 'dismissed'), ...problems.filter((p) => p.standing === 'dismissed')];
}
