// What a rule of the organization refuses goes through all the same when the person says
// why, unless an owner allows no exception from it. The server decides both.
import { ApiError } from '../api/client';
import type { RuleExcuse, RuleName } from '../api/types.gen';
import { fromServer, t } from '../i18n';
import { Dropped } from '../ui/action';
import { useDialogStore } from '../ui/dialog';

export type Excused<B extends object = object> = B & { anyway?: RuleExcuse[] };

/** Asks why a rule does not count this once, and answers null when the person changes their mind. */
export async function excuse(rule: RuleName, title: string, message: string): Promise<RuleExcuse | null> {
  const reason = await useDialogStore().prompt({
    title, message: `${message}\n\n${t('Enter a reason. It is recorded in the commit.')}`, placeholder: t('The site is down'), confirmLabel: t('Bypass'),
  });
  return reason === null ? null : { rule, reason };
}

/** Sends a request that a rule can be against, and once more with each reason that the person gives. */
export async function orAnyway<T, B extends object>(send: (body: Excused<B>) => Promise<T>, body: Excused<B>): Promise<T> {
  try {
    return await send(body);
  } catch (e) {
    if (!(e instanceof ApiError) || !e.details.excusable) throw e;
    const said = await excuse(e.details.rule as RuleName, t('Bypass rule?'), typeof e.details.why === 'string' ? fromServer(e.details.why) : e.message);
    if (!said) throw new Dropped();
    return orAnyway(send, { ...body, anyway: [...(body.anyway ?? []), said] });
  }
}
