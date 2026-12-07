import { test, expect, chromium, webkit, type Browser, type Page } from '@playwright/test';
import { spawn, type ChildProcess } from 'node:child_process';
import { readFileSync } from 'node:fs';
import { createRequire } from 'node:module';
import { mkdtempSync, rmSync, existsSync } from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..');
const dataDir = mkdtempSync(path.join(os.tmpdir(), 'wl-e2e-'));
const W = 'the-ashen-ascent';
let browser: Browser;
let server: ChildProcess | undefined;
let page: Page;
const TOKEN = 'e2e-' + Math.random().toString(36).slice(2);
const bin = path.join(root, 'go', 'bin', process.platform === 'win32' ? 'worldloom-server.exe' : 'worldloom-server');

/**
 * The desktop shell (Wails) uses the OS webview, which Playwright cannot drive; it has its own hidden smoke test
 * (go/desktop/smoke.sh). Here the same Go server + embedded UI runs headless in Chromium, with the token injected
 * the way the desktop bridge injects it.
 */
async function launch() {
  server = spawn(bin, ['-data', dataDir, '-port', '0', '-token', TOKEN, '-starters', path.join(root, 'starter-worlds')], { stdio: ['ignore', 'pipe', 'inherit'] });
  const port: number = await new Promise((resolve, reject) => {
    server!.once('error', reject);
    server!.stdout!.once('data', (d: Buffer) => resolve(JSON.parse(d.toString().split('\n')[0]!).port));
  });
  browser ??= await (process.env.E2E_BROWSER === 'webkit' ? webkit : chromium).launch({ channel: process.env.E2E_CHANNEL }); // webkit ~ the macOS desktop webview; E2E_CHANNEL=chrome uses an installed Chrome
  page = await browser.newPage({ viewport: { width: 1400, height: 900 } });
  await page.addInitScript((tok) => { (window as unknown as { worldloom: object }).worldloom = { baseUrl: '', token: tok }; }, TOKEN);
  await page.goto(`http://127.0.0.1:${port}/`);
}
async function stop() {
  await page?.close().catch(() => undefined);
  if (server && server.exitCode === null) {
    const done = new Promise((r) => server!.once('exit', r));
    server.kill();
    await done;
  }
}
const api = (p: string) => page.evaluate(async (path) => {
  const c = (window as unknown as { worldloom: { baseUrl: string; token: string } }).worldloom;
  const r = await fetch(`${c.baseUrl}/api/v1${path}`, { headers: { Authorization: `Bearer ${c.token}` } });
  return { status: r.status, text: await r.text() };
}, p);
const axeSource = readFileSync(createRequire(import.meta.url).resolve('axe-core/axe.min.js'), 'utf8');
// run axe in-page (CDP evaluate is not subject to the app's CSP)
const shot = async (name: string) => { if (process.env.SCREENSHOTS) await page.screenshot({ path: path.join(root, 'docs/screenshots', `${name}.png`) }); };
const a11y = async (label: string) => {
  await page.evaluate(axeSource);
  const r = await page.evaluate(async () => {
    const res = await (window as unknown as { axe: { run: (c: Document, o: object) => Promise<{ violations: Array<{ id: string; impact: string; nodes: Array<{ html: string }> }> }> } }).axe.run(document, { runOnly: { type: 'tag', values: ['wcag2a', 'wcag2aa'] } });
    return res.violations.map((v) => ({ id: v.id, impact: v.impact, nodes: v.nodes.map((n) => ({ html: n.html })) }));
  });
  const bad = r.filter((v) => v.impact === 'serious' || v.impact === 'critical');
  expect(bad.map((v) => `${label}: ${v.id} (${v.nodes.length}) ${v.nodes[0]?.html.slice(0, 160)}`), 'a11y violations').toEqual([]);
};

test.describe.configure({ mode: 'serial' });
test.afterAll(async () => { await stop(); await browser?.close(); rmSync(dataDir, { recursive: true, force: true }); });

test('first run: onboarding, demo world, progress, spoiler hiding', async () => {
  const t0 = Date.now();
  await launch();
  await expect(page.getByRole('heading', { name: 'Welcome to Worldloom' })).toBeVisible();
  console.log(`startup to first paint: ${Date.now() - t0} ms`);
  expect(Date.now() - t0).toBeLessThan(8000);
  await a11y('home');

  await page.locator('.card', { hasText: 'The Ashen Ascent' }).getByRole('button', { name: 'Open demo world' }).click();
  await expect(page.getByRole('heading', { name: 'The Ashen Ascent' })).toBeVisible();
  await shot('dashboard');
  await a11y('dashboard');

  // set progress: web novel chapter 60, then switch to reader mode
  await page.getByRole('button', { name: 'Progress' }).click();
  const ch = page.getByRole('dialog', { name: 'My progress' }).getByLabel(/Web Novel · Chapter/);
  await ch.fill('60');
  await ch.press('Tab');
  await page.getByRole('dialog', { name: 'My progress' }).getByRole('button', { name: 'Done' }).click();
  await page.getByRole('button', { name: /Author mode/ }).click();
  await expect(page.getByRole('button', { name: /Reader mode/ })).toBeVisible();

  // page view: gated block hidden, gated field masked, nothing leaks into the DOM
  await page.goto(`${page.url().split('#')[0]}#/w/${W}/p/kael-marrow`);
  const prose = page.locator('article.prose');
  await expect(prose).toContainText('Spoiler for wn 120');
  expect(await page.content()).not.toContain('splinter of the Cold Furnace');
  await expect(page.locator('.infobox-row.gated')).toBeVisible();
  await shot('page-reader-mode');
  await a11y('page');

  // search + palette must not find gated text
  await page.keyboard.press('Control+k');
  await page.getByRole('textbox', { name: 'Search' }).fill('splinter');
  await expect(page.getByRole('option', { name: /Kael Marrow/ })).toHaveCount(0);
  await page.keyboard.press('Escape');

  // graph/timeline APIs (what the canvas renders) contain no gated nodes or events
  const g = await api(`/worlds/${W}/graph?mode=reader`);
  expect(g.status).toBe(200);
  expect(g.text).not.toContain('Sable');
  expect(g.text).not.toContain('Hollow Flame');
  expect((await api(`/worlds/${W}/timeline?mode=reader`)).text).not.toContain('Orrin Vale falls');

  // reveal one block (undoable), then the secret is visible
  await prose.locator('.spoiler-hidden').first().click();
  await expect(prose).toContainText('splinter of the Cold Furnace');
});

test('editing: block editor, [[ autocomplete, autosave, rename with link rewrite, continuity switch', async () => {
  await page.getByRole('button', { name: /Reader mode/ }).click(); // back to author
  await page.goto(`${page.url().split('#')[0]}#/w/${W}/p/tamsin-quill/edit`);
  const editor = page.locator('.be-doc');
  await expect(editor).toBeVisible();
  await expect(page.getByText('Saved', { exact: true })).toBeVisible(); // opening a page is not an edit
  await editor.click();
  await page.keyboard.press('ControlOrMeta+End'); // end of the document
  await page.keyboard.press('Enter');
  await page.keyboard.type('She lives in [[Ashm');
  const opt = page.locator('.be-menu button.on');
  await expect(opt).toContainText('Ashmere');
  await opt.click();
  await expect(editor.locator('.be-wiki', { hasText: 'Ashmere' })).toBeVisible();
  // slash menu: a spoiler block, gated by default
  await page.keyboard.press('Enter');
  await page.keyboard.type('/spoil');
  await expect(page.locator('.be-menu button.on')).toContainText('Spoiler block');
  await page.keyboard.press('Enter');
  await page.keyboard.type('E2E hidden note');
  await expect(editor.locator('.be-directive', { hasText: 'E2E hidden note' })).toContainText('until');
  await expect(page.getByText('Saved', { exact: true })).toBeVisible({ timeout: 15_000 });
  const body = JSON.parse((await api(`/worlds/${W}/pages/tamsin-quill/raw?mode=author`)).text).body as string;
  expect(body).toContain('She lives in [[Ashmere]]');
  expect(body).toMatch(/:::spoiler\{src="wn" at=1\}\nE2E hidden note\n:::/);
  await a11y('editor');
  // the Source view still edits raw Markdown
  await page.getByRole('button', { name: 'Source', exact: true }).click();
  await expect(page.locator('.cm-content')).toContainText('E2E hidden note');
  await page.getByRole('button', { name: 'Blocks', exact: true }).click();

  // rename "Ember Ledger" -> "Ash Ledger" and rewrite inbound links
  await page.goto(`${page.url().split('#')[0]}#/w/${W}/p/ember-ledger`);
  await page.getByRole('button', { name: 'Rename' }).click();
  const dlg = page.getByRole('dialog', { name: 'Rename page' });
  await dlg.getByRole('textbox').fill('Ash Ledger');
  await dlg.getByRole('button', { name: 'Rename' }).click();
  await expect(page.getByRole('heading', { name: 'Ash Ledger' })).toBeVisible();
  const raw = await api(`/worlds/${W}/pages/cinder-guild/raw?mode=author`);
  expect(JSON.parse(raw.text).body).toContain('[[Ash Ledger]]');
  expect(JSON.parse(raw.text).body).not.toContain('[[Ember Ledger]]');

  // continuity switch changes content
  await page.goto(`${page.url().split('#')[0]}#/w/${W}/p/kael-marrow`);
  await page.getByLabel('Continuity').selectOption({ label: 'Adaptation' });
  await expect(page.locator('article.prose')).toContainText('still only');
  await page.getByLabel('Continuity').selectOption({ label: 'Web Novel' });
  await expect(page.locator('article.prose')).not.toContainText('still only');
});

test('timeline and graph render; restart persists everything', async () => {
  await page.goto(`${page.url().split('#')[0]}#/w/${W}/timeline`);
  await expect(page.getByRole('group', { name: 'Timeline' })).toBeVisible();
  expect(await page.locator('svg g.ev').count()).toBeGreaterThan(3);
  await shot('timeline');
  await a11y('timeline');
  await page.goto(`${page.url().split('#')[0]}#/w/${W}/graph`);
  await expect(page.locator('.graph-canvas canvas').first()).toBeAttached();
  await expect(page.getByText(/\d+ nodes · \d+ edges/)).toBeVisible();
  await page.waitForTimeout(1500);
  await shot('graph');
  await a11y('graph');
  await page.goto(`${page.url().split('#')[0]}#/w/${W}/tiers`);
  await expect(page.locator('.ladder .tier').first()).toBeVisible();

  await stop();
  expect(existsSync(path.join(dataDir, 'worlds', W, 'pages', 'item', 'ash-ledger.md'))).toBe(true);
  await launch();
  await expect(page.getByRole('heading', { name: 'Your worlds' })).toBeVisible();
  await page.goto(`${page.url().split('#')[0]}#/w/${W}/p/ash-ledger`);
  await expect(page.getByRole('heading', { name: 'Ash Ledger' })).toBeVisible();
  const prog = JSON.parse((await api(`/worlds/${W}/progress`)).text);
  expect(prog.sources.wn).toBe(60);
  expect(prog.revealed.length).toBe(1);
  // security: the API refuses requests without the per-launch token
  const noAuth = await page.evaluate(async () => (await fetch(`${(window as unknown as { worldloom: { baseUrl: string } }).worldloom.baseUrl}/api/v1/worlds`)).status);
  expect(noAuth).toBe(401);
  // the page has no Node globals
  expect(await page.evaluate(() => typeof (window as unknown as { require?: unknown }).require + typeof (window as unknown as { process?: unknown }).process)).toBe('undefinedundefined');
});

test('encrypted world: encrypt, lock, unlock (UI), files unreadable on disk', async () => {
  const base = page.url().split('#')[0];
  await page.goto(`${base}#/w/${W}/data`);
  await expect(page.getByRole('heading', { name: /Encryption/ })).toBeVisible();
  await a11y('data');
  await page.getByLabel('Passphrase', { exact: true }).fill('e2e passphrase 123');
  await page.getByLabel('Repeat passphrase').fill('e2e passphrase 123');
  await page.getByLabel('Name shown while locked').fill('My private lore');
  await page.getByRole('button', { name: 'Encrypt this world' }).click();
  await expect(page.getByRole('heading', { name: /Encryption 🔒 on/ })).toBeVisible({ timeout: 20_000 });
  const pagesDir = path.join(dataDir, 'worlds', W, 'pages', 'character');
  const { readdirSync, readFileSync } = await import('node:fs');
  expect(readdirSync(pagesDir).every((f) => /^p_|^st_/.test(f))).toBe(true);
  expect(readFileSync(path.join(pagesDir, readdirSync(pagesDir)[0]!)).includes(Buffer.from('Kael'))).toBe(false);

  await page.getByRole('button', { name: 'Lock now' }).click();
  await expect(page.getByRole('heading', { name: 'Your worlds' })).toBeVisible();
  const card = page.locator('.card', { hasText: 'My private lore' });
  await expect(card).toContainText('Locked');
  await card.click();
  const dlg = page.getByRole('dialog', { name: 'Unlock world' });
  await expect(dlg).toBeVisible();
  await a11y('unlock');
  await dlg.getByLabel('Passphrase').fill('wrong wrong wrong');
  await dlg.getByRole('button', { name: 'Unlock' }).click();
  await expect(dlg.getByRole('alert')).toContainText('Wrong passphrase');
  await page.waitForTimeout(1200); // throttle window
  await dlg.getByLabel('Passphrase').fill('e2e passphrase 123');
  await dlg.getByRole('button', { name: 'Unlock' }).click();
  await expect(page.getByRole('heading', { name: 'The Ashen Ascent' })).toBeVisible();
  await page.goto(`${base}#/w/${W}/p/kael-marrow`);
  await expect(page.getByRole('heading', { name: 'Kael Marrow' })).toBeVisible();
});

test('world folders: nest, move by drag and drop and by menu, survive restart', async () => {
  const base = page.url().split('#')[0];
  await page.goto(`${base}#/`);
  await page.getByRole('button', { name: 'All worlds' }).first().click();
  await page.getByRole('button', { name: 'New folder', exact: true }).click();
  await page.getByLabel('Folder name').fill('Series');
  await page.keyboard.press('Enter');
  await page.getByRole('button', { name: '📁 Series', exact: true }).click();
  await page.getByRole('button', { name: 'New folder', exact: true }).click();
  await page.getByLabel('Folder name').fill('Manhwa');
  await page.keyboard.press('Enter');
  await expect(page.getByRole('treeitem', { name: '📁 Manhwa' })).toBeVisible();
  await a11y('folders');
  // move by drag and drop onto the nested folder
  await page.getByRole('button', { name: 'All worlds' }).first().click();
  const card = page.locator('.world-card').first();
  const name = (await card.locator('h3').textContent())!.replace(/^[🔒🔓] /u, '');
  await card.dragTo(page.locator('.ft-row', { hasText: 'Manhwa' }));
  await page.getByRole('button', { name: '📁 Manhwa', exact: true }).click();
  await expect(page.locator('.world-card', { hasText: name })).toBeVisible();
  await expect(page.locator('.folder-crumbs')).toContainText('Series');
  // and back out with the keyboard-friendly menu
  await page.locator('.world-card', { hasText: name }).getByLabel('Move to folder').selectOption({ label: 'No folder' });
  await expect(page.locator('.world-card', { hasText: name })).toHaveCount(0);
  const folders = JSON.parse((await api('/folders')).text) as { folders: Array<{ name: string; parentId?: string }> };
  const series = folders.folders.find((f) => f.name === 'Series')!;
  expect(folders.folders.find((f) => f.name === 'Manhwa')?.parentId).toBeTruthy();
  expect(series.parentId).toBeUndefined();
  await stop();
  await launch();
  expect(JSON.parse((await api('/folders')).text).folders.map((f: { name: string }) => f.name).sort()).toEqual(['Manhwa', 'Series']);
});

test('delete: confirm in the app, cancel keeps the world, delete removes it', async () => {
  await page.getByRole('button', { name: '＋ New world' }).click();
  const form = page.getByRole('dialog', { name: 'New world' });
  await form.getByLabel('Name').fill('Throwaway');
  await form.getByRole('button', { name: 'Create' }).click();
  await page.getByRole('link', { name: 'All worlds' }).click();
  const remove = page.getByRole('button', { name: 'Delete Throwaway' });
  const ask = page.getByRole('alertdialog');
  await remove.click();
  await ask.getByRole('button', { name: 'Cancel' }).click();
  await expect(remove).toBeVisible();
  await remove.click();
  await ask.getByRole('button', { name: 'Delete world' }).click();
  await expect(remove).toHaveCount(0);
});
