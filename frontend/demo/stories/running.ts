// The line with the running entry, which waits with two problems of its review. After a message or
// a press on Resume its agent repairs both.
import type { Work } from '../agent';
import { changed, withFiles } from '../diff';

const PAGE = changed('web/app.js', 13, `
   }));
 }
 
+// Says what is running and for how long, once a minute and when somebody comes back to the page.
+async function showRunning() {
+  const line = document.querySelector('#running');
+  const res = await fetch('/api/running').catch(() => null);
+  line.hidden = res?.status !== 200;
+  if (line.hidden) return;
+  const { project, start } = await res.json();
+  const minutes = Math.floor((Date.now() - new Date(start)) / 60_000);
+  line.textContent = \`\${project}, for \${Math.floor(minutes / 60)} h \${minutes % 60} min\`;
+}
+
 showWeek();
+showRunning();
+setInterval(showRunning, 60_000);
+document.addEventListener('visibilitychange', showRunning);
`);

export const runningEntry: Work = {
  steps: [
    { read: 'web/app.js' },
    { say: 'Two things are open: the line stays when the server is gone, and it can be a minute late.' },
    { edit: 'web/app.js', from: "await fetch('/api/running')", to: "await fetch('/api/running').catch(() => null)" },
    { edit: 'web/app.js', from: 'setInterval(showRunning, 60_000);', to: "document.addEventListener('visibilitychange', showRunning);" },
    { run: 'curl -i localhost:7171/api/running', about: 'Ask while nothing is running', gives: 'HTTP/1.1 204 No Content' },
    { run: 'make test', about: 'Run all tests', gives: 'go vet ./...\ngo test ./...\nok  \tagentlog/internal/api\t0.204s\nok  \tagentlog/internal/report\t0.031s' },
  ],
  answer: 'Both problems are repaired:\n\n- When the server cannot be reached, the line goes away.\n- The page asks again as soon as somebody comes back to it, so the line is up to date when it is read.\n\nA long name of a project still takes two lines on a phone.',
  commit: 'web: show what is running',
  diff: (before) => withFiles(before, PAGE),
  evidence: [
    { says: 'The page says which project an agent is working on, and for how long.', by: 'picture', file: 'running.png' },
    { says: 'Nothing is shown while nothing is running.', by: 'output', run: 'curl -i localhost:7171/api/running', after: 'HTTP/1.1 204 No Content' },
  ],
};
