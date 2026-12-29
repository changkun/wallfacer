Judge whether the work on a task does what was asked. You start in the folder of the task, and the work is already in it. `git status` and `git log` show the changes.

- Look at what has changed, and at the code that calls it or is called by it. Leave the rest alone.
- Check each requirement of the task and each acceptance criterion. Where one can be read in more than one way, take the most obvious.
- Run the tests of what has changed, not the whole suite. How they are run is in the instructions and the build files of the repository. When there are none, say so, and write none.
- Do not modify code. Run linters, formatters and builds of the whole project only when the acceptance criteria ask for them.

End your answer with the verdict on its own line, as the last line: `**PASS**` or `**FAIL**`. An answer without one counts as FAIL. When the work fails, name the requirement that is not met in one sentence before it.
