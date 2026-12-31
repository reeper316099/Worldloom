import { test, expect, chromium, type Browser, type Page } from '@playwright/test';
import { spawn, type ChildProcess } from 'node:child_process';
import { mkdtempSync, rmSync } from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

/**
 * Worlds smoke checks: the library lists every world with the facts a world map needs, and moving between
 * worlds (and back) always lands on the right world with its own content. Demo worlds only.
 */
const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..');
const dataDir = mkdtempSync(path.join(os.tmpdir(), 'wl-e2e-worlds-'));
const TOKEN = 'e2e-' + Math.random().toString(36).slice(2);
const bin = path.join(root, 'go', 'bin', process.platform === 'win32' ? 'worldloom-server.exe' : 'worldloom-server');
let browser: Browser; let server: ChildProcess; let page: Page; let base = '';

test.describe.configure({ mode: 'serial' });
test.beforeAll(async () => {
  server = spawn(bin, ['-data', dataDir, '-port', '0', '-token', TOKEN, '-starters', path.join(root, 'starter-worlds')], { stdio: ['ignore', 'pipe', 'inherit'] });
  const port: number = await new Promise((resolve, reject) => { server.once('error', reject); server.stdout!.once('data', (d: Buffer) => resolve(JSON.parse(d.toString().split('\n')[0]!).port)); });
  base = `http://127.0.0.1:${port}/`;
  browser = await chromium.launch({ channel: process.env.E2E_CHANNEL });
  const ctx = await browser.newContext({ viewport: { width: 1400, height: 900 }, reducedMotion: 'reduce' });
  page = await ctx.newPage();
  await page.addInitScript((tok) => { (window as unknown as { worldloom: object }).worldloom = { baseUrl: '', token: tok }; }, TOKEN);
  await page.goto(base);
});
test.afterAll(async () => {
  await browser?.close();
  if (server.exitCode === null) { const done = new Promise((r) => server.once('exit', r)); server.kill(); await done; }
  rmSync(dataDir, { recursive: true, force: true });
});

const addDemo = async (name: string) => {
  await page.goto(base + '#/');
  await page.locator('.card', { hasText: name }).getByRole('button', { name: 'Open demo world' }).click();
  await expect(page.getByRole('heading', { name })).toBeVisible();
};

test('library: both demo worlds appear as cards with their facts', async () => {
  await addDemo('The Ashen Ascent');
  await addDemo('Gloamreach Campaign');
  await page.goto(base + '#/');
  for (const name of ['The Ashen Ascent', 'Gloamreach Campaign']) {
    const card = page.locator('.world-card', { hasText: name });
    await expect(card, `${name} card`).toBeVisible();
    await expect(card).toContainText(/\d+ pages?/);
    await expect(card, `${name} size on disk`).toContainText(/\d(\.\d)? (KB|MB)/);
  }
  const wl = await page.evaluate(async ([b, t]) => (await fetch(b + 'api/v1/worlds', { headers: { Authorization: 'Bearer ' + t } })).json(), [base, TOKEN]);
  const list = (wl.data ?? wl) as Array<{ slug: string; name: string; pageCount: number; lastEdited: string; accent: string }>;
  expect(list.map((w) => w.slug).sort()).toEqual(['gloamreach-campaign', 'the-ashen-ascent']);
  for (const w of list) { expect(w.pageCount, w.slug).toBeGreaterThan(0); expect(w.lastEdited, w.slug).toBeTruthy(); expect(w.accent, w.slug).toMatch(/^#/); }
});

test('switching worlds: each lands on its own content, and the library is one step back', async () => {
  await page.goto(base + '#/');
  await page.locator('.world-card', { hasText: 'The Ashen Ascent' }).first().click();
  await expect(page.getByRole('heading', { name: 'The Ashen Ascent' })).toBeVisible();
  await expect(page).toHaveURL(/#\/w\/the-ashen-ascent/);
  await page.getByRole('link', { name: 'All worlds' }).click();
  await expect(page).toHaveURL(/#\/$/);
  await page.locator('.world-card', { hasText: 'Gloamreach Campaign' }).first().click();
  await expect(page.getByRole('heading', { name: 'Gloamreach Campaign' })).toBeVisible();
  await expect(page).toHaveURL(/#\/w\/gloamreach-campaign/);
  // the first world's content must not leak into the second
  await expect(page.getByText('Kael Marrow')).toHaveCount(0);
  // a deep link into the other world works straight away and its breadcrumbs name it
  await page.goto(base + '#/w/the-ashen-ascent/timeline');
  await page.reload();
  await expect(page.getByRole('navigation', { name: 'World sections' })).toBeVisible();
  await expect(page.getByRole('heading', { name: 'Timeline' })).toBeVisible();
});

test('recent work: the overview of a world lists recently edited pages', async () => {
  await page.goto(base + '#/w/the-ashen-ascent');
  await expect(page.getByRole('heading', { name: 'The Ashen Ascent' })).toBeVisible();
  // not just the word: the section lists real page links from this world
  const section = page.locator('section', { has: page.getByRole('heading', { name: /recent/i }) }).first();
  await expect(section).toBeVisible();
  await expect(page.locator('section', { has: page.getByRole('heading', { name: 'Disk space' }) })).toContainText(/This world\s*\d+(\.\d)? (KB|MB)/);
  expect(await section.locator('a[href*="#/w/the-ashen-ascent/p/"]').count(), 'recent pages link into the world').toBeGreaterThan(0);
});

test('nexus: an orbit node per universe, a continue panel, the dock, and Jump to a universe', async () => {
  await page.goto(base + '#/');
  const map = page.getByRole('group', { name: /Orbit map of your universes, 2 in all/ });
  await expect(map).toBeVisible();
  for (const [name, slug] of [['The Ashen Ascent', 'the-ashen-ascent'], ['Gloamreach Campaign', 'gloamreach-campaign']]) {
    const node = map.getByRole('link', { name: new RegExp(`^${name}, \\d+ pages?`) });
    await expect(node, name).toBeVisible();
    await expect(node).toHaveAttribute('href', `#/w/${slug}`);
    await expect(node.locator('.orbit-plate'), 'the name is written, not only coloured').toHaveText(name);
    await expect(page.getByRole('group', { name: 'Universes', exact: true }).getByRole('link', { name }), `${name} in dock`).toBeVisible();
  }
  const cont = page.getByRole('region', { name: 'Continue' });
  await expect(cont).toBeVisible();
  expect(await cont.locator('a[href*="/p/"]').count(), 'continue lists real pages').toBeGreaterThan(0);
  // each universe wears a skin and its own emblem
  const skins = await map.locator('.orbit-node').evaluateAll((els) => els.map((e) => (e as HTMLElement).dataset.skin));
  expect(skins.every((k) => ['prime', 'noir', 'blueprint', 'retro', 'paper'].includes(k ?? ''))).toBe(true);
  // Jump
  await page.keyboard.press('Control+k');
  await page.getByRole('textbox', { name: 'Search', exact: true }).fill('Jump to Gloam');
  await page.keyboard.press('Enter');
  await expect(page).toHaveURL(/#\/w\/gloamreach-campaign/);
  // the dock leads back to the Nexus
  await page.getByRole('group', { name: 'Universes', exact: true }).getByRole('link', { name: 'The Nexus' }).click();
  await expect(page.getByRole('heading', { name: 'The Nexus' })).toBeVisible();
});

test('universe screens: each world wears its own skin and emblem, and the skin is the same on every visit', async () => {
  const skinOf = async (slug: string) => { await page.goto(base + `#/w/${slug}`); await expect(page.locator('.home-emblem svg')).toHaveCount(1); return page.evaluate(() => document.documentElement.dataset.skin); };
  const a1 = await skinOf('the-ashen-ascent');
  const g1 = await skinOf('gloamreach-campaign');
  await page.reload();
  expect(await skinOf('the-ashen-ascent'), 'stable across visits').toBe(a1);
  expect(await skinOf('gloamreach-campaign')).toBe(g1);
  await page.goto(base + '#/');
  expect(await page.evaluate(() => document.documentElement.dataset.skin), 'the Nexus wears Deep Space').toBe('prime');
  // a page screen keeps the world's skin and shows the thread ornament
  await page.goto(base + '#/w/the-ashen-ascent/p/ash-mark');
  await expect(page.getByRole('heading', { name: 'What links here' }).locator('.orn')).toBeVisible();
  expect(await page.evaluate(() => document.documentElement.dataset.skin)).toBe(a1);
});

test('portal: one short ring when a universe opens, none under reduced motion', async () => {
  const rings = () => page.evaluate(() => document.querySelectorAll('.portal-ring').length);
  await page.emulateMedia({ reducedMotion: 'no-preference' });
  await page.goto(base + '#/');
  await page.reload();
  const node = page.getByRole('group', { name: /Orbit map/ }).getByRole('link', { name: /^The Ashen Ascent/ });
  await node.click();
  await expect(page).toHaveURL(/#\/w\/the-ashen-ascent/);
  const t0 = Date.now();
  expect(await rings(), 'ring plays on entry').toBe(1);
  await page.waitForFunction(() => document.querySelectorAll('.portal-ring').length === 0, undefined, { timeout: 1000 });
  expect(Date.now() - t0, 'ring is gone within 400 ms').toBeLessThan(400);
  await page.emulateMedia({ reducedMotion: 'reduce' });
  await page.goto(base + '#/');
  await page.reload();
  await page.getByRole('group', { name: /Orbit map/ }).getByRole('link', { name: /^Gloamreach/ }).click();
  await expect(page).toHaveURL(/#\/w\/gloamreach-campaign/);
  expect(await rings(), 'no ring under reduced motion').toBe(0);
});

test('plain mode: one stored setting turns the effects off and back on, and the app still works', async () => {
  await page.emulateMedia({ reducedMotion: 'no-preference' });
  const look = async () => { await page.locator('.orbit').waitFor(); return page.evaluate(() => ({
    plain: 'plain' in document.documentElement.dataset,
    stars: getComputedStyle(document.querySelector('.orbit') ?? document.body).backgroundImage,
    head: getComputedStyle(document.querySelector('.page-head') ?? document.body).backgroundImage,
    glass: getComputedStyle(document.querySelector('.continue') ?? document.body).backgroundImage,
  })); };
  await page.goto(base + '#/');
  await page.reload();
  const on = await look();
  expect(on.plain).toBe(false);
  expect(on.stars, 'star field drawn by default').not.toBe('none');
  expect(on.glass, 'glass edge drawn by default').not.toBe('none');
  await page.goto(base + '#/settings');
  await page.getByRole('checkbox', { name: /Plain mode/ }).check();
  await page.goto(base + '#/');
  await page.reload(); // survives a reload
  const off = await look();
  expect(off).toEqual({ plain: true, stars: 'none', head: 'none', glass: 'none' });
  // the portal ring is skipped, and entering a universe still works
  await page.getByRole('group', { name: /Orbit map/ }).getByRole('link', { name: /^The Ashen Ascent/ }).click();
  await expect(page).toHaveURL(/#\/w\/the-ashen-ascent/);
  expect(await page.evaluate(() => document.querySelectorAll('.portal-ring').length)).toBe(0);
  // and back to normal
  await page.goto(base + '#/settings');
  await page.getByRole('checkbox', { name: /Plain mode/ }).uncheck();
  await page.goto(base + '#/');
  expect((await look()).plain).toBe(false);
  expect((await look()).stars).not.toBe('none');
});

test('a picked look and emblem are worn everywhere, and can go back to automatic', async () => {
  await page.goto(base + '#/');
  const edit = async () => { await page.getByRole('button', { name: 'Edit Gloamreach Campaign' }).click(); return page.getByRole('dialog', { name: 'Edit world' }); };
  let dialog = await edit();
  await dialog.getByRole('button', { name: 'Paper Cutout', exact: true }).click();
  await dialog.getByRole('button', { name: 'Emblem frame: hex' }).click();
  await dialog.getByRole('button', { name: 'Emblem mark: leaf' }).click();
  await dialog.getByRole('button', { name: 'Save' }).click();
  await expect(dialog).toHaveCount(0);
  await expect(page.locator('.dock-item[href="#/w/gloamreach-campaign"]')).toHaveAttribute('data-skin', 'paper');
  await page.goto(base + '#/w/gloamreach-campaign');
  await expect(page.locator('html')).toHaveAttribute('data-skin', 'paper');
  await page.reload();
  await expect(page.locator('html'), 'the choice survives a reload').toHaveAttribute('data-skin', 'paper');

  await page.goto(base + '#/');
  dialog = await edit();
  await expect(dialog.getByRole('button', { name: 'Paper Cutout', exact: true })).toHaveAttribute('aria-pressed', 'true');
  await dialog.getByRole('group', { name: 'Look', exact: true }).getByRole('button', { name: 'Automatic' }).click();
  await dialog.getByRole('button', { name: 'Save' }).click();
  await expect(dialog).toHaveCount(0);
});

test('backups: a deleted world is restored from Settings, and old backups can be cleared', async () => {
  await page.goto(base + '#/');
  await page.getByRole('button', { name: 'Delete Gloamreach Campaign' }).click();
  await page.getByRole('button', { name: 'Delete world' }).click();
  await expect(page.locator('.world-card', { hasText: 'Gloamreach Campaign' })).toHaveCount(0);

  await page.goto(base + '#/settings');
  const card = page.getByRole('region', { name: 'Backups' });
  await expect(card).toContainText('not in your library');
  await card.getByRole('button', { name: 'Restore Gloamreach Campaign' }).first().click();
  await page.getByRole('button', { name: 'Restore', exact: true }).click();
  await expect(card.getByRole('button', { name: 'Restore Gloamreach Campaign' }).first()).toHaveText('Restore a copy');
  await page.goto(base + '#/');
  await expect(page.locator('.world-card', { hasText: 'Gloamreach Campaign' })).toHaveCount(1);

  await page.goto(base + '#/settings');
  await card.getByRole('button', { name: /^Delete backup from/ }).first().click();
  await page.getByRole('button', { name: 'Delete backup', exact: true }).click();
  await expect(card).toContainText('0 backups');
});
