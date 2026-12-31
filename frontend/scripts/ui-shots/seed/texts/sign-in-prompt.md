Add `agentlog login`, so that a person can sign in with a Latere account on a computer without a browser. It follows RFC 8628.

## What it does

- Asks the identity server for a code with `POST /device/code`.
- Prints the address and the code, in one line.
- Asks for the token every `interval` seconds until the person has typed the code.
- Saves the token with `oauth.Save`.

The spec is [Sign in with a device code](specs/api/device-sign-in.md).
