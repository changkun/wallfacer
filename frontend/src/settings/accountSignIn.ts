// Signing in to an account. The program of the account does it, on the page of its provider
// in the browser of this computer, and keeps the sign-in. The server knows how far it is, and
// with what the agents get in now.
import { watch } from 'vue';
import type { AccountSignIn, ModelAccount } from '../api/types.gen';
import { call } from '../stores/call';
import { useAction } from '../ui/action';
import { keepFresh } from '../ui/keepFresh';
import { useResource } from '../ui/resource';
import { useWhileSeen } from '../ui/whileSeen';

const ASK_MS = 60_000;

/** changed is called when the agents get in with something else than before. */
export function useAccountSignIn(account: ModelAccount, changed: () => unknown) {
  const access = keepFresh(
    useResource((signal) => call('GET /api/auth/{account}/status', { account, signal })),
    (is) => is?.state === 'waiting',
  );
  // Somebody can sign in or out in a terminal, and comes back to this page.
  useWhileSeen(access.reload, ASK_MS);

  let known: AccountSignIn['by'];
  watch(() => access.data.value?.by, (by) => {
    if (!by) return; // while somebody signs in
    if (known && known !== by) void changed();
    known = by;
  });

  const starting = useAction(async () => {
    await call('POST /api/auth/{account}/start', { account });
    await access.reload();
  }, { failed: 'The sign-in did not start.', inline: true });
  const cancelling = useAction(async () => {
    await call('POST /api/auth/{account}/cancel', { account });
    await access.reload();
  }, { failed: 'The sign-in was not cancelled.', inline: true });
  return { access, starting, cancelling };
}
export type SigningIn = ReturnType<typeof useAccountSignIn>;
