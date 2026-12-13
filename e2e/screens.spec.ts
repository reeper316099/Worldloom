import { test, expect, chromium, webkit, type Browser, type Page } from '@playwright/test';
import { spawn, type ChildProcess } from 'node:child_process';
import { readFileSync, mkdtempSync, rmSync, mkdirSync } from 'node:fs';
import { createRequire } from 'node:module';
import os from 'node:os';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

/**
 * Screen smoke suite: every screen of the app, in both themes, must open without a crash screen,
 * console errors or serious accessibility violations. It is the safety net for the redesign: it checks
 * that each destination is still reachable, not what it looks like. With SHOTS_DIR set it also saves
 * a screenshot of each screen (demo world only) for before/after comparison.
 */
const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..');
const dataDir = mkdtempSync(path.join(os.tmpdir(), 'wl-e2e-screens-'));
const W = 'the-ashen-ascent';
const TOKEN = 'e2e-' + Math.random().toString(36).slice(2);
const bin = path.join(root, 'go', 'bin', process.platform === 'win32' ? 'worldloom-server.exe' : 'worldloom-server');
const axeSource = readFileSync(createRequire(import.meta.url).resolve('axe-core/axe.min.js'), 'utf8');
let browser: Browser;
let server: ChildProcess;
let page: Page;
let base = '';
const problems: string[] = [];

/** [label, hash route, text that proves the screen rendered] */
const SCREENS: Array<[string, string, RegExp | string]> = [
  ['library', '#/', 'Your worlds'],
  ['settings', '#/settings', 'Settings'],
  ['dashboard', `#/w/${W}`, 'The Ashen Ascent'],
  ['page', `#/w/${W}/p/kael-marrow`, 'Kael Marrow'],
  ['page-edit', `#/w/${W}/p/kael-marrow/edit`, /Save|Saved|Kael Marrow/],
  ['page-compare', `#/w/${W}/p/kael-marrow/compare`, /Compare|Kael Marrow/],
  ['new-page', `#/w/${W}/new`, /New page|Create/],
  ['search', `#/w/${W}/search?q=ember`, /result|Ember|No /i],
  ['timeline', `#/w/${W}/timeline`, /Timeline/],
  ['graph', `#/w/${W}/graph`, /Graph|Relationship/i],
  ['tree', `#/w/${W}/tree`, /Tree/i],
  ['tiers', `#/w/${W}/tiers`, /Tier/i],
  ['compare', `#/w/${W}/compare`, /Compare/i],
  ['boards', `#/w/${W}/boards`, /Tier list/i],
  ['canon', `#/w/${W}/canon`, /Continuit|Canon/i],
  ['types', `#/w/${W}/types`, /Type/i],
  ['data', `#/w/${W}/data`, /Import|Export/i],
];

async function a11y(label: string) {
  await page.evaluate(axeSource);
  const bad = await page.evaluate(async () => {
    const res = await (window as unknown as { axe: { run: (c: Document, o: object) => Promise<{ violations: Array<{ id: string; impact: string; nodes: Array<{ html: string }> }> }> } }).axe.run(document, { runOnly: { type: 'tag', values: ['wcag2a', 'wcag2aa'] } });
    return res.violations.filter((v) => v.impact === 'serious' || v.impact === 'critical').map((v) => `${v.id} (${v.nodes.length}) ${v.nodes[0]?.html.slice(0, 120)}`);
  });
  expect(bad, `a11y on ${label}`).toEqual([]);
}

test.describe.configure({ mode: 'serial' });

test.beforeAll(async () => {
  server = spawn(bin, ['-data', dataDir, '-port', '0', '-token', TOKEN, '-starters', path.join(root, 'starter-worlds')], { stdio: ['ignore', 'pipe', 'inherit'] });
  const port: number = await new Promise((resolve, reject) => {
    server.once('error', reject);
    server.stdout!.once('data', (d: Buffer) => resolve(JSON.parse(d.toString().split('\n')[0]!).port));
  });
  base = `http://127.0.0.1:${port}/`;
  browser = await (process.env.E2E_BROWSER === 'webkit' ? webkit : chromium).launch({ channel: process.env.E2E_CHANNEL });
  page = await browser.newPage({ viewport: { width: 1400, height: 900 } });
  await page.addInitScript((tok) => { (window as unknown as { worldloom: object }).worldloom = { baseUrl: '', token: tok }; }, TOKEN);
  page.on('console', (m) => { if (m.type() === 'error' && !/Failed to load resource/.test(m.text())) problems.push(m.text()); });
  page.on('response', (r) => { if (r.status() >= 400) problems.push(`${r.status()} ${r.url().replace(base, '/')}`); });
  page.on('pageerror', (e) => problems.push(e.message));
  await page.goto(base);
  await page.locator('.card', { hasText: 'The Ashen Ascent' }).getByRole('button', { name: 'Open demo world' }).click();
  await expect(page.getByRole('heading', { name: 'The Ashen Ascent' })).toBeVisible();
});

test.afterAll(async () => {
  await page?.close().catch(() => undefined);
  await browser?.close();
  if (server.exitCode === null) { const done = new Promise((r) => server.once('exit', r)); server.kill(); await done; }
  rmSync(dataDir, { recursive: true, force: true });
});

for (const theme of ['dark', 'light'] as const) {
  test(`every screen opens cleanly in ${theme} theme`, async () => {
    await page.emulateMedia({ colorScheme: theme, reducedMotion: 'reduce' });
    await page.evaluate((t) => localStorage.setItem('wl.theme', JSON.stringify(t)), theme);
    for (const [label, hash, proof] of SCREENS) {
      await page.goto(base + hash);
      await page.reload();
      await expect(page.locator('main, #root').first().getByText(proof).first(), `${label} renders`).toBeVisible();
      await expect(page.getByRole('alert'), `${label} has no crash screen`).toHaveCount(0);
      await page.waitForTimeout(350);
      if (process.env.SHOTS_DIR) {
        mkdirSync(process.env.SHOTS_DIR, { recursive: true });
        await page.screenshot({ path: path.join(process.env.SHOTS_DIR, `${label}-${theme}.png`) });
      }
      await a11y(`${label} (${theme})`);
    }
    // two known baseline quirks (reported in the redesign audit, not fixed here): a world lookup with an empty slug
    // on non-world screens, and an empty-query suggest call. Anything else is a new failure.
    const known = /^(404 \/api\/v1\/worlds\/\?|400 \/api\/v1\/worlds\/[^/]+\/suggest\?)/;
    expect(problems.filter((x) => !known.test(x)), 'new console/network errors').toEqual([]);
  });
}

test('keyboard shortcuts and overlays still work', async () => {
  await page.goto(base + `#/w/${W}`);
  await page.keyboard.press('Control+k');
  await expect(page.getByRole('textbox', { name: 'Search', exact: true })).toBeVisible();
  await page.keyboard.press('Escape');
  await page.keyboard.press('Control+p');
  await expect(page.getByRole('textbox', { name: 'Search', exact: true })).toBeVisible();
  await page.keyboard.press('Escape');
  await page.keyboard.press('?');
  await expect(page.getByRole('dialog', { name: 'Keyboard shortcuts' })).toBeVisible();
  await page.keyboard.press('Escape');
  await page.keyboard.press('g');
  await expect(page).toHaveURL(/#\/w\/the-ashen-ascent\/graph/);
  await page.keyboard.press('t');
  await expect(page).toHaveURL(/#\/w\/the-ashen-ascent\/timeline/);
  await page.goto(base + `#/w/${W}/p/kael-marrow`);
  await page.keyboard.press('Control+e');
  await expect(page).toHaveURL(/\/edit$/);
  await page.keyboard.press('Control+e');
  await expect(page).toHaveURL(/kael-marrow$/);
});

test('tabs reach every section of a world, and the rail leads back to the library', async () => {
  await page.goto(base + `#/w/${W}`);
  const nav = page.getByRole('navigation', { name: 'World sections' });
  for (const name of ['Overview', 'Timeline', 'Graph', 'Trees', 'Tiers', 'Compare', 'Tier lists', 'Canon', 'Types', 'Import / Export']) {
    await expect(nav.getByRole('link', { name }), name).toBeVisible();
  }
  await page.getByRole('navigation', { name: 'World', exact: true }).getByRole('link', { name: 'All worlds' }).click();
  await expect(page.getByRole('heading', { name: 'Your worlds' })).toBeVisible();
});

test('motion: plays by default and is completely off under reduced motion', async () => {
  const running = () => page.evaluate(() => document.getAnimations().filter((a) => a.playState === 'running' || a.playState === 'pending').length);
  await page.emulateMedia({ reducedMotion: 'no-preference' });
  await page.goto(base + `#/w/${W}`);
  await page.reload();
  await page.getByRole('heading', { name: 'The Ashen Ascent' }).waitFor();
  // animations are short (220ms at most): sample right after navigating
  await page.evaluate((h) => { location.hash = h; }, `#/w/${W}/timeline`);
  const during = await page.evaluate(() => document.getAnimations().length);
  expect(during, 'animations run when motion is allowed').toBeGreaterThan(0);
  await page.emulateMedia({ reducedMotion: 'reduce' });
  await page.goto(base + `#/w/${W}`);
  await page.reload();
  await page.getByRole('heading', { name: 'The Ashen Ascent' }).waitFor();
  await page.evaluate((h) => { location.hash = h; }, `#/w/${W}/graph`);
  await page.keyboard.press('Control+k');
  expect(await page.evaluate(() => document.getAnimations().length), 'no animations under reduced motion').toBe(0);
  expect(await running()).toBe(0);
  await page.keyboard.press('Escape');
});
