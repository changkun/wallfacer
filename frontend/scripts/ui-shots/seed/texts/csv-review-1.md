# Critic 1 - round 1 attacks

aspect: correctness

## c1-1 [internal/report/csv.go:22]

claim: The name of a project that begins with `=` runs as a formula when the file is opened in a spreadsheet.

expected violation: The hours go into the spreadsheet that the invoices are made from, so a name must stay a text.

reproduction:
```
tally start '=HYPERLINK("http://example.com")'
tally export
```

---

## c1-2 [internal/report/csv.go:20]

claim: The hours of an entry over midnight all count for the day on which it began.

expected violation: Each line has the hours of its day.

reproduction:
```
an entry from 23:00 to 01:00 gives one line with 2.00 hours
```
