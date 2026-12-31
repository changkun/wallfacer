// What stands in the place of the whiteboard, whose tools are not in the demo.
import { expect, it } from 'vitest';
import { serve, show, stores } from '../tests/page';
import WhiteboardPage from './WhiteboardPage.vue';

it('shows a drawing and says that nobody can draw here', async () => {
  const pinia = stores();
  serve({ 'GET /whiteboards': () => ({ drawings: [{ id: 'd1', name: 'Parts' }] }) });
  await show(WhiteboardPage, { pinia });
  expect(document.querySelector('.drawing svg')).not.toBeNull();
  expect(document.body.textContent).toContain('The whiteboard cannot be used in the demo.');
});
