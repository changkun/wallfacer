`agentlog login` works against a test server. It prints the address and the code, and saves the token once the code is typed.

One thing to decide: the tests wait five seconds for real in the case of `slow_down`. Should I replace the clock in the tests?
