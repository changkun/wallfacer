// The steps of a task, and the switches that take them over from a person. The
// page is built with it, and its script uses it when a switch is pressed.

export type SwitchId = 'implement' | 'test' | 'review' | 'submit' | 'catchup' | 'repair' | 'revise';
export type StepId = 'write' | 'start' | 'check' | 'sync' | 'accept' | 'repair' | 'revise' | 'failed';
export type Doer = 'you' | 'wallfacer' | 'nobody';

/** Nothing takes over the steps that are missing here. */
const TAKES_OVER: Partial<Record<StepId, SwitchId[]>> = {
  start: ['implement'], check: ['test', 'review'], sync: ['catchup'], accept: ['submit'], repair: ['repair'], revise: ['revise'],
};

/** Who does a step when these switches are on. */
export function doerOf(step: StepId, on: readonly string[]): Doer {
  if (TAKES_OVER[step]?.some((id) => on.includes(id))) return 'wallfacer';
  // Submit merges a finished task whether or not somebody has looked at it.
  return step === 'check' && on.includes('submit') ? 'nobody' : 'you';
}
