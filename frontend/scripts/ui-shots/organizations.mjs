// The demo on a computer that has joined two organizations, or is about to join one.
const joined = (id, name, state) => ({ id: `https://${id}/1`, name, server: `https://${id}`, person_id: 'p1', person: 'Changkun Ou', computer: 'studio', state });
const TWO = [joined('wallfacer.example.com', 'Latere Labs', 'connected'), joined('board.example.org', 'Harbor Maps', 'refused')];
const JOINING = {
  server: 'https://wallfacer.example.com', code: 'BCDF-GHJK', page: 'https://wallfacer.example.com/connect?code=BCDF-GHJK',
  exposed: false, until: new Date(Date.now() + 9 * 60_000).toISOString(), failure: '',
};

const says = (here) => (page) => page.route('**/api/organizations', (route) => route.fulfill({ json: { on: true, organizations: [], latere: [], comments_in: [], computer: 'studio', ...here } }));
export const alone = says({});
export const joining = says({ joining: JOINING });

/** The workspace of the demo belongs to the first one, and there are others. */
export async function inTwo(page) {
  await says({ organizations: TWO })(page);
  const given = (ws) => ({ ...ws, organization: TWO[0].id });
  await page.route('**/api/workspaces', async (route) => {
    const answer = await route.fetch();
    const { workspaces: [demo], ...rest } = await answer.json();
    const other = (id, name, organization) => {
      const folder = `${demo.folders[0]}-${id}`;
      return { ...demo, id, name, folders: [folder], specs_at: { [folder]: demo.specs_at[demo.folders[0]] }, organization };
    };
    await route.fulfill({ response: answer, json: { ...rest, workspaces: [given(demo), other('charts', 'Charts', TWO[1].id), other('notes', 'Garden notes', ''), other('costs', 'Costs', TWO[0].id)] } });
  });
  await page.route('**/api/team/boards', (route) => route.fulfill({
    json: { boards: [{ id: 'b1', name: 'Tides', owner: 'p2', organization: TWO[1].id, repositories: ['github.com/harbor/tides'], workspace: '', missing: [] }] },
  }));
  await page.route('**/api/workspaces/open', (route) => route.fulfill({ status: 409, json: { error: { code: 'workspace_organization_needed', message: 'Say to whom it belongs.' } } }));
}
