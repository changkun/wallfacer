# tally

A small time tracker for the command line. It needs no account and no server: the entries are in one file in your home folder.

```bash
tally start website "new front page"
tally stop
tally list
```

- [docs/usage.md](docs/usage.md) has every command.
- [specs/README.md](specs/README.md) has what is planned.

## Working on it

`make test` runs all tests. tally uses only the standard library of Go.
