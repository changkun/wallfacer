// The agents and workflows that the person made, as the server stores them.
import { mkdirSync, writeFileSync } from 'node:fs';
import { join } from 'node:path';

const AGENTS = {
  planner: `slug: planner
title: Planner
icon: plan
description: Reads the code and writes down the steps, without changing a file.
prompt_tmpl: |-
  Read the code that the task is about. Write a plan of at most seven steps.
  Name the files of each step and how to tell that it is done. Change nothing.
capabilities:
  - workspace.read
`,
  'second-reader': `slug: second-reader
title: Second reader
icon: search
description: Reads the changes as somebody who has not seen the task.
prompt_tmpl: |-
  Read the changes in the working copy. Say what you do not understand, and
  what breaks when the input is empty, very large or wrong.
capabilities:
  - workspace.read
model: openai
`,
};

const WORKFLOWS = {
  'careful-change': `slug: careful-change
name: Careful change
description: A plan comes first, then the work, then a test that sends it back until it is right.
steps:
  - agent_slug: planner
  - agent_slug: impl
    input_from: planner
  - agent_slug: test
    back_to: impl
    at_most: 3
    run_in_parallel_with:
      - second-reader
  - agent_slug: second-reader
    optional: true
    run_in_parallel_with:
      - test
`,
};

export function writeAgents(config) {
  for (const [folder, files] of [['agents', AGENTS], ['flows', WORKFLOWS]]) {
    mkdirSync(join(config, folder), { recursive: true });
    for (const [name, text] of Object.entries(files)) writeFileSync(join(config, folder, `${name}.yaml`), text);
  }
}
