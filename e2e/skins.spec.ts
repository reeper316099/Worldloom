import { test, expect, chromium, type Browser, type Page } from '@playwright/test';
import { spawn, type ChildProcess } from 'node:child_process';
import { readFileSync, mkdtempSync, rmSync, writeFileSync } from 'node:fs';
import { createRequire } from 'node:module';
import os from 'node:os';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

/**
 * Multiverse verification: every screen in every skin and both themes (and Plain mode) must have no serious accessibility
 * violations, and the layout must not change between skins (controls stay where they are). Demo world only.
 * axe cannot always measure text over gradients; those cases come back as "incomplete" and are counted and printed.
 */
const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..');
const dataDir = mkdtempSync(path.join(os.tmpdir(), 'wl-e2e-skins-'));
const W = 'the-ashen-ascent';
const TOKEN = 'e2e-' + Math.random().toString(36).slice(2);
const bin = path.join(root, 'go', 'bin', process.platform === 'win32' ? 'worldloom-server.exe' : 'worldloom-server');
const axeSource = readFileSync(createRequire(import.meta.url).resolve('axe-core/axe.min.js'), 'utf8');
const SKINS = ['prime', 'noir', 'blueprint', 'retro', 'paper'];
const SCREENS: Array<[string, string]> = [
  ['nexus', '#/'], ['settings', '#/settings'], ['home', `#/w/${W}`], ['page', `#/w/${W}/p/kael-marrow`], ['edit', `#/w/${W}/p/kael-marrow/edit`],
  ['compare-page', `#/w/${W}/p/kael-marrow/compare`], ['new', `#/w/${W}/new`], ['search', `#/w/${W}/search?q=ember`], ['timeline', `#/w/${W}/timeline`],
  ['graph', `#/w/${W}/graph`], ['tree', `#/w/${W}/tree`], ['tiers', `#/w/${W}/tiers`], ['compare', `#/w/${W}/compare`], ['boards', `#/w/${W}/boards`],
  ['canon', `#/w/${W}/canon`], ['types', `#/w/${W}/types`], ['data', `#/w/${W}/data`],
];
let browser: Browser; let server: ChildProcess; let page: Page; let base = '';

test.describe.configure({ mode: 'serial' });
test.beforeAll(async () => {
  server = spawn(bin, ['-data', dataDir, '-port', '0', '-token', TOKEN, '-starters', path.join(root, 'starter-worlds')], { stdio: ['ignore', 'pipe', 'inherit'] });
  const port: number = await new Promise((resolve, reject) => { server.once('error', reject); server.stdout!.once('data', (d: Buffer) => resolve(JSON.parse(d.toString().split('\n')[0]!).port)); });
  base = `http://127.0.0.1:${port}/`;
  browser = await chromium.launch({ channel: process.env.E2E_CHANNEL });
  page = await browser.newPage({ viewport: { width: 1400, height: 900 }, reducedMotion: 'reduce' });
  await page.addInitScript((tok) => { (window as unknown as { worldloom: object }).worldloom = { baseUrl: '', token: tok }; }, TOKEN);
  await page.goto(base);
  await page.locator('.card', { hasText: 'The Ashen Ascent' }).getByRole('button', { name: 'Open demo world' }).click();
  await expect(page.getByRole('heading', { name: 'The Ashen Ascent' })).toBeVisible();
});
test.afterAll(async () => {
  await browser?.close();
  if (server.exitCode === null) { const done = new Promise((r) => server.once('exit', r)); server.kill(); await done; }
  rmSync(dataDir, { recursive: true, force: true });
});

type Rect = [number, number, number, number];
const rects = () => page.evaluate(() => [...document.querySelectorAll('#root a, #root button, #root input, #root select, #root textarea')].filter((e) => (e as HTMLElement).offsetParent !== null).map((e) => { const r = e.getBoundingClientRect(); return [Math.round(r.x), Math.round(r.y), Math.round(r.width), Math.round(r.height)] as Rect; }));

test('every screen x 5 skins x 2 themes: no serious accessibility violations, and the layout is the same in every skin', async () => {
  test.setTimeout(600_000);
  const bad: string[] = []; const layout: string[] = []; let runs = 0; let incomplete = 0;
  const worst: Record<string, number> = {};
  for (const [label, hash] of SCREENS) {
    await page.goto(base + hash); await page.reload();
    await page.locator('#main').waitFor(); await page.waitForTimeout(500);
    await page.evaluate(axeSource);
    for (const theme of ['dark', 'light']) {
      let ref: Rect[] | undefined;
      for (const skin of SKINS) {
        await page.evaluate(([t, s]) => { document.documentElement.dataset.theme = t; document.documentElement.dataset.skin = s; }, [theme, skin]);
        await page.waitForTimeout(60);
        const res = await page.evaluate(async () => {
          const r = await (window as unknown as { axe: { run: (c: Document, o: object) => Promise<{ violations: Array<{ id: string; impact: string; nodes: Array<{ html: string }> }>; incomplete: Array<{ id: string; nodes: unknown[] }> }> } }).axe.run(document, { runOnly: { type: 'tag', values: ['wcag2a', 'wcag2aa'] } });
          return { v: r.violations.filter((x) => x.impact === 'serious' || x.impact === 'critical').map((x) => `${x.id} (${x.nodes.length}) ${x.nodes[0]?.html.slice(0, 100)}`), inc: r.incomplete.filter((x) => x.id === 'color-contrast').reduce((n, x) => n + x.nodes.length, 0) };
        });
        runs++; incomplete += res.inc;
        if (res.v.length) bad.push(`${label}/${skin}/${theme}: ${res.v.join('; ')}`);
        const now = await rects();
        if (!ref) ref = now;
        else {
          const n = Math.min(ref.length, now.length);
          let max = Math.abs(ref.length - now.length) ? 999 : 0;
          for (let i = 0; i < n; i++) for (let k = 0; k < 4; k++) max = Math.max(max, Math.abs(ref[i]![k]! - now[i]![k]!));
          worst[skin] = Math.max(worst[skin] ?? 0, max);
          if (max > 2) layout.push(`${label}/${skin}/${theme}: controls moved up to ${max}px (${ref.length} vs ${now.length} controls)`);
        }
      }
    }
  }
  console.log(`skins: ${runs} axe runs, ${incomplete} text-over-gradient spots axe could not measure; worst control shift vs Deep Space, px: ${JSON.stringify(worst)}`);
  writeFileSync(path.join(os.tmpdir(), 'wl-layout-identity.txt'), layout.join('\n'));
  expect(bad, 'a11y').toEqual([]);
  expect(layout, 'layout identity').toEqual([]);
});

test('Plain mode: every screen has no serious accessibility violations', async () => {
  test.setTimeout(300_000);
  await page.evaluate(() => localStorage.setItem('wl.plain', 'true'));
  const bad: string[] = [];
  for (const [label, hash] of SCREENS) {
    await page.goto(base + hash); await page.reload();
    await page.locator('#main').waitFor(); await page.waitForTimeout(400);
    expect(await page.evaluate(() => 'plain' in document.documentElement.dataset), `${label} is plain`).toBe(true);
    await page.evaluate(axeSource);
    const v = await page.evaluate(async () => (await (window as unknown as { axe: { run: (c: Document, o: object) => Promise<{ violations: Array<{ id: string; impact: string }> }> } }).axe.run(document, { runOnly: { type: 'tag', values: ['wcag2a', 'wcag2aa'] } })).violations.filter((x) => x.impact === 'serious' || x.impact === 'critical').map((x) => x.id));
    if (v.length) bad.push(`${label}: ${v.join(',')}`);
  }
  await page.evaluate(() => localStorage.removeItem('wl.plain'));
  expect(bad).toEqual([]);
});
