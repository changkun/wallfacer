// The steps of a task, and the switches that take them over from a person. The
// page is built with it, and its script uses it when a switch is pressed.

export type SwitchId = 'implement' | 'test' | 'review' | 'submit' | 'catchup' | 'repair' | 'revise';
export type StepId = 'start' | 'write' | 'sync' | 'check' | 'accept' | 'repair' | 'revise';
export type Doer = 'you' | 'wallfacer' | 'agent' | 'nobody';

const TAKES_OVER: Record<Exclude<StepId, 'write'>, SwitchId[]> = {
  start: ['implement'], sync: ['catchup'], check: ['test', 'review'], accept: ['submit'], repair: ['repair'], revise: ['revise'],
};

/** Who does a step when these switches are on. */
export function doerOf(step: StepId, on: readonly string[]): Doer {
  if (step === 'write') return 'agent';
  if (TAKES_OVER[step].some((id) => on.includes(id))) return 'wallfacer';
  // Submit merges a finished task whether or not somebody has looked at it.
  return step === 'check' && on.includes('submit') ? 'nobody' : 'you';
}
