`agentlog` can record how long agents work and add up the hours, but three things are missing for daily use. I read the commands, their tests and the open specs.

```task Say which project a running entry has
`agentlog status` prints only the time that has passed. Print the project and the start, too, as `agentlog week` does.

Add a test in `internal/report/status_test.go`.
```

```task Refuse an entry that ends before it begins
`agentlog add` takes `--from 11:00 --to 10:00` and stores minus one hour. Refuse it with one sentence that names both times.
```

```task Show how to back up the entries
The README does not say where the entries are. Add a section with the path of the file and one command that copies it.
```

The second is the smallest, and it prevents wrong sums. I would begin with it.
