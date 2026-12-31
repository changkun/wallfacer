# agentlog

Keeps how long agents worked, and on which project. It works without an account and without a server: the entries are in one file in your home folder.

An agent begins an entry when its run begins, and ends it when it is done:

```bash
agentlog start website "new front page"
agentlog stop
agentlog list
```

- [docs/usage.md](docs/usage.md) has every command.
- [specs/README.md](specs/README.md) has what is planned.

## Working on it

`make test` runs all tests. agentlog uses only the standard library of Go.
