# Known problems

Problems that are understood and not solved yet. An entry goes when its fix lands; what was fixed is in the [changelog](CHANGELOG.md).

## Sign-in by redirect does not work on a fallback port

`wallfacer run` takes another port when the requested one is in use, for example by a second instance. The identity service accepts a redirect address only when it is registered exactly, port included, so on another port the sign-in that returns through `/login` and `/callback` cannot complete. The instance recognizes this after binding (`switchOffStrayRedirect` in `internal/cli/signin.go`): `/login` and a change of the organization answer `redirect_sign_in_unavailable`, and the console says why. Signing in with a device code works on any port, and so does an address set with `AUTH_REDIRECT_URL`.

Deriving the address from the bound port is not enough. The identity service allows any port only for an IP address of the own machine (RFC 8252), and the default address names `localhost`. The full fix has two parts: use `http://127.0.0.1:<port>/callback`, and register `http://127.0.0.1/callback` for the client `wallfacer` in the identity service.

## Reviews do not run on Windows

The review engine (`latere.ai/x/topos` v0.7.0) flushes the folder it writes to, which Windows does not allow, and later versions of the module no longer contain the engine. A review is refused there with `review_unsupported`, and the automation tests instead.
