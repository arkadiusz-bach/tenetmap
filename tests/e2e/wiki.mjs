// Check the list → document → list transition without a bound repository.
import { chromium } from 'playwright';

const browser = await chromium.launch();
try {
  const page = await browser.newPage();
  const doc = { path: 'README.md', title: 'Wiki introduction', language: 'markdown', lineCount: 3 };
  await page.route('**/api/atlas/repo?*', (route) => route.fulfill({ json: { rootPath: '/repo' } }));
  await page.route('**/api/atlas/files?*', (route) => route.fulfill({ json: [doc] }));
  await page.route('**/api/atlas/wiki/graph?*', (route) => route.fulfill({ json: { docs: [doc] } }));
  await page.route('**/api/atlas/file?*', (route) =>
    route.fulfill({ json: { ...doc, content: '# Wiki introduction\n\nWelcome to the wiki.' } }),
  );

  await page.goto(new URL('/?project=orders&page=atlas-wiki', process.argv[2]).href);
  const entry = page.getByRole('button', { name: /README\.md/ });
  await entry.click();
  await page.getByRole('article').getByText('Welcome to the wiki.').waitFor();
  await page.locator('.at-subbar').getByRole('button', { name: 'Repository docs', exact: true }).click();
  await entry.waitFor();
} finally {
  await browser.close();
}
