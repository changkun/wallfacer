# playwright.sh: puts these scripts and Playwright into a folder of their own, $tools. The
# scripts beside it read it with ".", and set $here before. SHELL_BIN names a browser that is
# there already, and PW_WITH_DEPS=1 also installs the system libraries that it needs (CI).
# The texts of the languages go along as names.json, see language.mjs.

# It must not be under frontend/, where the build of the pages would pick it up.
tools="${UI_SHOTS_TOOLS:-/tmp/wallfacer-ui-tools}"
echo "==> Preparing Playwright in $tools"
mkdir -p "$tools"
cp "$here"/*.mjs "$here/package.json" "$tools/"
bun "$here/../i18n/names.ts" >"$tools/names.json"
(cd "$tools" && npm install --silent --no-audit --no-fund >/dev/null)
if [ -z "${SHELL_BIN:-}" ]; then
  (cd "$tools" && npx playwright install ${PW_WITH_DEPS:+--with-deps} chromium-headless-shell >/dev/null)
fi
