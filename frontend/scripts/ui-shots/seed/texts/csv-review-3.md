# Critic 1 - round 3 attacks

aspect: correctness

## c1-1 [internal/report/csv.go:22] (re-attack)

claim: The name of a project that begins with `=` still runs as a formula. It was conceded, and the file has not changed.

expected violation: A name must stay a text.

reproduction:
```
tally start '=1+1' && tally export | tail -1
```

---

## c1-2 [internal/report/csv.go:20] (withdraw)

reason: The spec asks for the hours that `tally week` prints.
