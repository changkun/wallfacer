`agentlog login` signs a person in to their Latere account with a code that is typed on any other device.

- `internal/oauth/devicecode.go` asks for the code and then for the token.
- `internal/cli/auth.go` prints the address and the code, and saves the token.
- The tests replace the waiting, so all of them take 40 milliseconds.

| Answer of the server | What happens |
| --- | --- |
| `authorization_pending` | asks again after the interval |
| `slow_down` | waits five seconds longer each time |
| `expired_token` | ends with "the code has expired, sign in again" |

A token lasts for 30 days. It is not renewed, as the spec says.
