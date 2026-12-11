// "@" in the comment box of a task opens the list of the people to mention, in Chromium: each letter narrows it,
// the arrows move, Escape closes it, Enter or a click puts the full name in, and the sent comment shows the mention
// highlighted and holds it for list_mentions. It writes one comment on a task of the project (orders by default).
//   node tests/e2e/mentions.mjs http://127.0.0.1:8765 [project] [screenshot.png]
import { chromium } from 'playwright';

const url = (process.argv[2] || '').replace(/\/+$/, '');
const project = process.argv[3] || 'orders';
const shot = process.argv[4] || '';
if (!url) {
  console.error('usage: node tests/e2e/mentions.mjs URL [project] [screenshot.png]');
  process.exit(2);
}

function check(condition, message) {
  if (!condition) {
    console.error(`Failed: ${message}`);
    process.exit(1);
  }
}

async function state() {
  const response = await fetch(`${url}/api/state?project=${project}`);
  check(response.ok, `state of ${project}: HTTP ${response.status}`);
  return response.json();
}

const before = await state();
// TASK names the task to comment on; else the first one not done.
const task = before.project.tasks.find((item) => item.id === process.env.TASK)
  || before.project.tasks.find((item) => item.status !== 'done') || before.project.tasks[0];
check(task, `no task in ${project}`);
const people = before.members.filter((m) => !m.revoked && !m.internal && m.name !== before.me);
const agent = people.find((m) => m.kind === 'agent');
check(agent, 'no agent to mention');
// The shortest start of the agent's name that no other name starts with, at least two letters.
const fold = (text) => text.toLowerCase();
let query = agent.name.slice(0, 2);
while (query.length < agent.name.length
  && people.some((m) => m !== agent && fold(m.name).startsWith(fold(query)))) query = agent.name.slice(0, query.length + 1);

const browser = await chromium.launch();
try {
  const page = await browser.newPage({ viewport: { width: 1440, height: 900 } });
  await page.goto(`${url}/?project=${project}&page=board&task=${encodeURIComponent(task.id)}`);
  const box = page.locator('.cu-composer textarea');
  await box.waitFor();
  const options = page.locator('.cu-mention-list [role="option"]');
  const names = async () => (await options.locator('.sh-menu-label').allTextContents());

  // "@" opens the list with everyone one may mention.
  await box.click();
  await box.pressSequentially('Please look @');
  await options.first().waitFor();
  check((await names()).length === people.length, `"@" lists ${people.length} people, got ${await names()}`);
  check(await box.getAttribute('aria-controls'), 'the comment box points at the open list');

  // Escape closes the list and leaves the task window open.
  await page.keyboard.press('Escape');
  await options.first().waitFor({ state: 'detached' });
  check(await box.isVisible(), 'Escape closed the task window instead of the list');
  // More letters after Escape keep it closed; the @ typed again opens it.
  await box.pressSequentially('x');
  check(await options.count() === 0, 'the list stays closed after Escape');
  await page.keyboard.press('Backspace');
  await page.keyboard.press('Backspace');
  await box.pressSequentially('@');
  await options.first().waitFor();

  // Each letter narrows the list; the start of the agent's name leaves only the agent.
  await box.pressSequentially(query.slice(0, 1));
  await options.first().waitFor();
  const narrowed = await names();
  check(narrowed.length <= people.length && narrowed.includes(agent.name), `"@${query[0]}" keeps ${agent.name}: ${narrowed}`);
  await box.pressSequentially(query.slice(1));
  await page.waitForFunction((n) => document.querySelectorAll('.cu-mention-list [role="option"]').length === n, 1);
  check((await names())[0] === agent.name, `"@${query}" leaves only ${agent.name}, got ${await names()}`);
  if (shot) await page.screenshot({ path: shot.replace(/(\.png)?$/, '-lista.png') });

  // Enter puts the full name in, with a space after it, and closes the list.
  await page.keyboard.press('Enter');
  await options.first().waitFor({ state: 'detached' });
  check(await box.inputValue() === `Please look @${agent.name} `, `Enter put the name in: ${await box.inputValue()}`);
  check((await page.locator('.cu-mention-layer mark').allTextContents()).includes('@' + agent.name),
    'the mention is highlighted in the comment box');

  // The arrows move through the full list and a click picks too.
  await box.pressSequentially('and @');
  await options.first().waitFor();
  if (people.length > 1) {
    await page.keyboard.press('ArrowDown');
    check(await options.nth(1).getAttribute('aria-selected') === 'true', 'ArrowDown selects the second person');
    await page.keyboard.press('ArrowUp');
    check(await options.nth(0).getAttribute('aria-selected') === 'true', 'ArrowUp goes back to the first');
  }
  const clicked = (await names())[0];
  await options.first().click();
  check(await box.inputValue() === `Please look @${agent.name} and @${clicked} `, `a click put the name in: ${await box.inputValue()}`);
  if (shot) await page.screenshot({ path: shot.replace(/(\.png)?$/, '-pole.png') });

  // Sent, the comment shows the mention highlighted, and the server found it.
  await page.keyboard.press('Control+Enter');
  const saved = page.locator('.cu-comment-body .md-mention', { hasText: '@' + agent.name }).last();
  await saved.waitFor();
  if (shot) await page.screenshot({ path: shot.replace(/(\.png)?$/, '-komentarz.png') });
  const after = await state();
  const comment = after.project.tasks.find((item) => item.id === task.id);
  const events = (after.project.history || []).filter((e) => e.task_id === task.id && e.event === 'task_comment');
  const last = events.at(-1);
  check(comment && last?.mentions?.includes(agent.name), `the server took the mention of ${agent.name}: ${JSON.stringify(last)}`);
  console.log(`ok: @${query} → ${agent.name} on ${task.id}`);
} finally {
  await browser.close();
}
