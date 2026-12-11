// The owner approves an agent's draft in Chromium: the last step of the end-to-end check, after tests/e2e (step mcp)
// left a draft of the map orders. It needs Playwright with Chromium:
//   npm install --no-save playwright@1.65.2 && npx playwright install chromium
//   node tests/e2e/browser.mjs http://127.0.0.1:8798
import { chromium } from 'playwright';

const CONDITION = 'The operator gave the reason for the refusal.'; // what mcp-client demo adds to the arrow e-declined
const url = (process.argv[2] || '').replace(/\/+$/, '');
if (!url) {
  console.error('usage: node tests/e2e/browser.mjs URL');
  process.exit(2);
}

function check(condition, message) {
  if (!condition) {
    console.error(`Failed: ${message}`);
    process.exit(1);
  }
}

async function state(project) {
  const response = await fetch(`${url}/api/state?project=${project}`);
  check(response.ok, `state of ${project}: HTTP ${response.status}`);
  return response.json();
}

const before = await state('orders');
const draft = before.proposals.find((item) => item.project_id === 'orders' && item.status === 'pending'
  && item.author !== before.me);
check(draft, 'no agent draft to review (run the step mcp of tests/e2e first)');
// A draft that belongs to a task is decided in the window of the task, others on the page of the draft.
const read = await fetch(`${url}/api/proposal?id=${encodeURIComponent(draft.id)}`);
check(read.ok, `draft ${draft.id}: HTTP ${read.status}`);
const taskId = (await read.json()).task_id;
const browser = await chromium.launch();
try {
  const page = await browser.newPage({ viewport: { width: 1440, height: 900 }, locale: 'en-US' });
  await page.goto(taskId
    ? `${url}/?${new URLSearchParams({ project: 'orders', page: 'board', task: String(taskId) })}`
    : `${url}/?project=orders&proposal=${draft.id}`);
  const approve = page.getByRole('button', { name: `Approve version ${draft.version}` });
  await approve.click({ timeout: 20_000 });
  await approve.waitFor({ state: 'detached', timeout: 20_000 });
} finally {
  await browser.close();
}
const after = await state('orders');
const edge = after.project.edges.find((item) => item.id === 'e-declined');
check(after.project.revision === before.project.revision + 1, 'approving did not raise the revision');
check((edge.condition || '').includes(CONDITION), 'the approved change did not reach the map');
console.log(`browser: the owner approved the agent's draft; the map orders is at revision ${after.project.revision}`);
