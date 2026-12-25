# Critic 1 - round 1 attacks

aspect: correctness

## c1-1 [web/app.js:27]

claim: The page goes on saying that a project is running after the server was stopped.

expected violation: Nothing is shown while nothing is running.

reproduction:
```
open the page while an entry runs, stop `tally serve`, wait two minutes
```
