import { test, expect, chromium, type Browser, type Page } from '@playwright/test';
import { spawn, type ChildProcess } from 'node:child_process';
import { mkdtempSync, rmSync } from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

/**
 * Wiki import and update: import an (invented) wiki export, then update the same pages in place from a newer export.
 */
const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..');
const dataDir = mkdtempSync(path.join(os.tmpdir(), 'wl-e2e-wikiupd-'));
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

// ---- importing a wiki, then updating it from a newer export (invented wiki)
const wikiV1 = `<mediawiki xmlns="http://www.mediawiki.org/xml/export-0.11/"><siteinfo><sitename>Saltmarsh Wiki</sitename><base>https://saltmarsh.example/wiki/Main</base></siteinfo>
<page><title>Orla Vance</title><ns>0</ns><revision><text>{{Character Template
| name = Orla Vance
| trade = Lampwright
}}
Orla keeps the lamps of Tidewall.
[[Category:Lampwrights]]</text></revision></page>
<page><title>Tidewall</title><ns>0</ns><revision><text>{{Place Template
| name = Tidewall
}}
A town.</text></revision></page></mediawiki>`;
const wikiV2 = wikiV1.replace('keeps the lamps', 'tends the lamps').replace('A town.', 'A walled town.').replace('</mediawiki>', '<page><title>Low Ferry</title><ns>0</ns><revision><text>{{Place Template\n| name = Low Ferry\n}}\nA crossing.</text></revision></page></mediawiki>');

test('wiki import, then update in place from a newer export', async () => {
  await page.goto(base + '#/');
  await page.locator('.card', { hasText: 'Gloamreach Campaign' }).getByRole('button', { name: 'Open demo world' }).click();
  await expect(page.getByRole('heading', { name: 'Gloamreach Campaign' })).toBeVisible();
  await page.goto(base + '#/w/gloamreach-campaign/data');
  await page.reload();
  const section = page.getByRole('region', { name: 'Import from a Fandom wiki' });
  const choose = (xml: string) => section.locator('input[type=file]').setInputFiles({ name: 'wiki.xml', mimeType: 'text/xml', buffer: Buffer.from(xml) });
  await choose(wikiV1);
  await expect(section.getByText('Saltmarsh Wiki')).toBeVisible();
  await expect(section.getByText(/You imported this wiki before/)).toHaveCount(0);
  for (const sel of await section.locator('.wiki-kinds select').all()) await sel.selectOption({ index: 1 }); // the first real type
  await section.getByRole('button', { name: 'Preview wiki import' }).click();
  await section.getByRole('button', { name: 'Import wiki pages' }).click();
  await expect(page.getByText(/Imported: 2 created/)).toBeVisible();
  const raw = (slug: string) => page.evaluate(async ([b, t, sl]) => { const r = await fetch(`${b}api/v1/worlds/gloamreach-campaign/pages/${sl}/raw?mode=author`, { headers: { Authorization: 'Bearer ' + t } }); const j = await r.json(); return (j.data ?? j) as { id: string; body: string }; }, [base, TOKEN, slug]);
  const idBefore = (await raw('orla-vance')).id;
  // you edit Tidewall yourself, so the update must leave it alone
  const tide = await raw('tidewall');
  await page.evaluate(async ([b, t, id, body]) => { await fetch(`${b}api/v1/worlds/gloamreach-campaign/pages/${id}`, { method: 'PATCH', headers: { Authorization: 'Bearer ' + t, 'Content-Type': 'application/json' }, body: JSON.stringify({ body: body + '\nMy own note.\n' }) }); }, [base, TOKEN, tide.id, tide.body]);
  // a newer export: the earlier import is recognised and updated in place
  await page.goto(base + '#/w/gloamreach-campaign/data');
  await page.reload();
  await choose(wikiV2);
  await expect(section.getByText(/You imported this wiki before \(2 pages/)).toBeVisible();
  await expect(section.getByLabel('If a wiki page already exists')).toHaveValue('update');
  await section.getByRole('button', { name: 'Preview wiki import' }).click();
  await expect(section.getByText('update: 1')).toBeVisible();
  await expect(section.getByText('kept: 1')).toBeVisible();
  await expect(section.getByText('create: 1')).toBeVisible();
  await section.getByRole('button', { name: 'Update wiki pages' }).click();
  await expect(page.getByText(/Updated: 1 created, 1 updated, 1 of your edited pages kept/)).toBeVisible();
  const orla = await raw('orla-vance');
  expect(orla.id).toBe(idBefore);
  expect(orla.body).toContain('tends the lamps');
  const tide2 = await raw('tidewall');
  expect(tide2.body).toContain('My own note.');
  expect(tide2.body).not.toContain('walled');
  expect((await raw('low-ferry')).body).toContain('A crossing.');
});
