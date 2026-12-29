All four requirements hold.

| Requirement | How it was checked |
| --- | --- |
| Five seconds longer | `TestPollTokenSlowsDown` waits 5, 10 and 15 seconds |
| Expired code | `TestPollTokenAfterTheCodeExpired`, and by hand with a server that refuses |
| No real waiting | `go test ./internal/oauth` takes 0.04 s |
| Nothing secret printed | read all calls of `Fprint` in `internal/cli` |

**PASS**
