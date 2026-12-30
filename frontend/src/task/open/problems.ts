// What reviewers have against the work, one line for each. What several of them name with the
// same words is one problem.
import type { WorkVerdict } from '../../api/types.gen';
import { fromServer, t } from '../../i18n';
import { REVIEW_FAULT_STATE } from '../../lib/labels';
import { basename } from '../../lib/paths';
import { plainText } from '../../lib/plainText';
import type { Check } from './checks';

/** A line of a problem, with the models of the reviewers that have named it. */
export type Problem = Check & { models: string[]; /** The reviewer has taken it back. */ withdrawn?: boolean };

/** Those that a reviewer has taken back come last. */
export function problemsOf(verdict: WorkVerdict): Problem[] {
  const all = new Map<string, Problem>();
  for (const { model = '', outcome, says, requirements = [], faults = [] } of verdict.votes) {
    const add = (problem: Omit<Problem, 'models'>) => {
      const known = all.get(problem.key);
      if (!known) all.set(problem.key, { ...problem, models: [model] });
      else if (!known.models.includes(model)) known.models.push(model);
    };
    for (const r of requirements.filter((one) => !one.met)) {
      add({ key: `requirement ${r.says}`, name: plainText(r.says), note: plainText(r.why), word: t('Not met'), fix: `“${r.says}” is not met.${r.why ? ` ${r.why}` : ''}` });
    }
    for (const f of faults) {
      const place = f.file && [f.file, f.line].filter(Boolean).join(':');
      const key = `fault ${place} ${f.says}`;
      add({
        key, name: plainText(f.says), note: f.answer && t('Agent: {0}', plainText(f.answer)), word: f.state ? REVIEW_FAULT_STATE[f.state] : '',
        where: place ? { text: basename(place), title: place } : undefined, fix: place ? `\`${place}\`: ${f.says}` : f.says,
        withdrawn: f.state === 'withdrawn',
      });
    }
    // It is all that there is to know of this vote, whoever else has said the same.
    if (says && outcome !== 'passed') add({ key: `vote ${model} ${says}`, name: plainText(fromServer(says)), word: '' });
  }
  return [...all.values()].sort((a, b) => Number(!!a.withdrawn) - Number(!!b.withdrawn));
}
