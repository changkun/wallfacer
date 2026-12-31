`agentlog login` asks for a code once, and then asks for the token until the person has typed it:

```go
switch refusal {
case "authorization_pending":
case "slow_down":
	interval += 5 * time.Second // section 3.5
case "expired_token":
	return Token{}, ErrExpired
}
```

What the server answers decides how it goes on:

| Answer | What happens | Test |
| --- | --- | --- |
| `authorization_pending` | asks again after the interval | `TestPollTokenUntilTheCodeIsTyped` |
| `slow_down` | waits five seconds longer each time | `TestPollTokenSlowsDown` |
| `expired_token` | ends with `ErrExpired` | `TestPollTokenAfterTheCodeExpired` |

All three tests are in `internal/oauth/devicecode_test.go`.
