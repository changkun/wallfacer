# Going back to an earlier copy

agentlog copies the file of the entries before each change and keeps the last ten copies beside it.

1. Stop `agentlog serve` if it is running.
2. Find the copy: `ls ~/.agentlog/entries.json.*.bak`. The name has the date and the time in UTC.
3. Put it in place: `cp ~/.agentlog/entries.json.20260302-091500.000.bak ~/.agentlog/entries.json`.
4. Check it with `agentlog list`.

The next change makes a copy of the file that you put in place, so nothing is lost by trying.
