// A pull request of somebody else in the repository of the demo, and what agents found in it.
const ago = (minutes) => new Date(Date.now() - minutes * 60_000).toISOString();
const head = '4be1c02d'.repeat(5);

const diff = `diff --git a/internal/report/page.go b/internal/report/page.go
--- a/internal/report/page.go
+++ b/internal/report/page.go
@@ -14,11 +14,19 @@ type Page struct {
 	Weeks []Week
 }
${' '}
-// Render writes the report as a page.
-func (p *Page) Render(w io.Writer) error {
-	return page.Execute(w, p)
+// Render writes the report as a page, in the colors that the reader has chosen.
+func (p *Page) Render(w io.Writer, theme string) error {
+	if theme == "" {
+		theme = "system"
+	}
+	return page.Execute(w, view{Page: p, Theme: theme})
 }
${' '}
+type view struct {
+	*Page
+	Theme string
+}
+
 // Total returns the time of all weeks.
 func (p *Page) Total() time.Duration {
 	var sum time.Duration
diff --git a/internal/report/page.css b/internal/report/page.css
--- a/internal/report/page.css
+++ b/internal/report/page.css
@@ -1,6 +1,14 @@
 :root {
   --ink: #1d1d1f;
   --paper: #ffffff;
+  color-scheme: light dark;
+}
+
+@media (prefers-color-scheme: dark) {
+  :root {
+    --ink: #e8e8ea;
+    --paper: #161618;
+  }
 }
${' '}
 body {
diff --git a/internal/server/report.go b/internal/server/report.go
--- a/internal/server/report.go
+++ b/internal/server/report.go
@@ -31,7 +31,7 @@ func (s *Server) report(w http.ResponseWriter, r *http.Request) {
 		http.Error(w, "The report could not be read.", http.StatusInternalServerError)
 		return
 	}
-	if err := page.Render(w); err != nil {
+	if err := page.Render(w, r.URL.Query().Get("theme")); err != nil {
 		s.log.Error("write the report", "error", err)
 	}
 }
`;

const pull = {
  number: 39, title: 'Dark colors for the report', url: 'https://github.example/mara/tally/pull/39', author: 'chen', head, mine: false, diff,
  text: 'The report follows the colors of the system. `?theme=dark` and `?theme=light` choose one.\n\nTried in Firefox and Safari.',
};

const done = {
  head, state: 'done', since: ago(4), refuted: 2,
  summary: 'The report gets dark colors when the system asks for them, and an address can choose a theme.',
  findings: [
    { path: 'internal/report/page.go', line: 22, title: 'The choice has no effect', text: 'The template gets `Theme`, but `page.html` never reads it, and the colors in `page.css` only follow the system. So `?theme=dark` shows a light page on a light system.' },
    { path: 'internal/server/report.go', line: 34, title: 'Any text is taken as a theme', text: 'A value other than `dark`, `light` or `system` goes into the page. Refuse it, or fall back to `system`.' },
  ],
};

const reviews = (reading, over) => async (browserPage) => {
  await browserPage.route(/\/api\/.*\/shipping\/review(\?|$)/, (route) => route.fulfill({ json: { ...pull, ...over } }));
  await browserPage.route(/\/api\/.*\/shipping\/review\/reading(\?|$)/, (route) => route.fulfill({ json: { reading } }));
};
export const REVIEW = '/shipping/review?folder=/tally&number=39';
export const toReview = reviews(null);
export const isRead = reviews({ ...done, state: 'checking', since: ago(3), summary: '', findings: [], refuted: 0 });
export const wasRead = reviews(done);
export const isFine = reviews({ ...done, findings: [], refuted: 3 });
/** The author has pushed after the agents have read it: the line of the first problem is another one now. */
export const wasPushed = reviews({ ...done, head: '7d20aa91'.repeat(5) }, { diff: diff.replace('\tTheme string\n', '\tTheme template.CSS\n') });

const NAMES = ['clock', 'day', 'entry', 'export', 'hours', 'month', 'pause', 'project', 'report', 'round', 'start', 'stop', 'tag', 'total', 'week', 'zone'];
const FOLDERS = ['internal/report', 'internal/store', 'internal/server', 'cmd/tally'];
/** One name in forty files. */
const renamed = Array.from({ length: 40 }, (_, i) => `${FOLDERS[i % 4]}/${NAMES[i % 16]}${i < 16 ? '' : `_${NAMES[(i * 5) % 16]}`}.go`).sort().map((path, i) => `diff --git a/${path} b/${path}
--- a/${path}
+++ b/${path}
@@ -${i + 8},4 +${i + 8},4 @@ package ${path.split('/').at(-2)}
 // The time that it took.
-func (e *Entry) Took() time.Duration {
+func (e *Entry) Duration() time.Duration {
 	return e.End.Sub(e.Start)
 }
`).join('');
export const isLarge = reviews(null, { title: 'Call the time of an entry its duration', text: '', diff: renamed });
