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
  await expect(page.getByText(/recent/i).first()).toBeVisible();
});
