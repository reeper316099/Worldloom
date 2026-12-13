import { test, expect, chromium, type Browser, type Page } from '@playwright/test';
import { spawn, type ChildProcess } from 'node:child_process';
import { mkdtempSync, rmSync, mkdirSync } from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

/**
 * Layout and keyboard verification for every screen: keyboard-only reach with a visible focus indicator,
 * 200% text size, and small, large and high-density (HiDPI) windows. Demo world only.
 * SHOTS_DIR also saves a few screenshots.
 */
const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..');
const dataDir = mkdtempSync(path.join(os.tmpdir(), 'wl-e2e-layout-'));
const W = 'the-ashen-ascent';
const TOKEN = 'e2e-' + Math.random().toString(36).slice(2);
const bin = path.join(root, 'go', 'bin', process.platform === 'win32' ? 'worldloom-server.exe' : 'worldloom-server');
let browser: Browser; let server: ChildProcess; let base = '';

const SCREENS: Array<[string, string]> = [
  ['library', '#/'], ['settings', '#/settings'], ['dashboard', `#/w/${W}`], ['page', `#/w/${W}/p/kael-marrow`], ['edit', `#/w/${W}/p/kael-marrow/edit`],
  ['compare-versions', `#/w/${W}/p/kael-marrow/compare`], ['new', `#/w/${W}/new`], ['search', `#/w/${W}/search?q=ember`], ['timeline', `#/w/${W}/timeline`],
  ['graph', `#/w/${W}/graph`], ['tree', `#/w/${W}/tree`], ['tiers', `#/w/${W}/tiers`], ['compare', `#/w/${W}/compare`], ['boards', `#/w/${W}/boards`],
  ['canon', `#/w/${W}/canon`], ['types', `#/w/${W}/types`], ['data', `#/w/${W}/data`],
];

async function open(viewport: { width: number; height: number }, deviceScaleFactor = 1): Promise<Page> {
  const ctx = await browser.newContext({ viewport, deviceScaleFactor, reducedMotion: 'reduce' });
  const page = await ctx.newPage();
  await page.addInitScript((tok) => { (window as unknown as { worldloom: object }).worldloom = { baseUrl: '', token: tok }; }, TOKEN);
  await page.goto(base);
  return page;
}
const visit = async (page: Page, hash: string) => { await page.goto(base + hash); await page.reload(); await page.waitForTimeout(500); };
/** Horizontal overflow of the scrolling content area (the tab bar is meant to scroll sideways). */
const overflow = (page: Page) => page.evaluate(() => { const m = document.querySelector('.main'); return m ? m.scrollWidth - m.clientWidth : 0; });

test.describe.configure({ mode: 'serial' });
test.beforeAll(async () => {
  server = spawn(bin, ['-data', dataDir, '-port', '0', '-token', TOKEN, '-starters', path.join(root, 'starter-worlds')], { stdio: ['ignore', 'pipe', 'inherit'] });
  const port: number = await new Promise((resolve, reject) => { server.once('error', reject); server.stdout!.once('data', (d: Buffer) => resolve(JSON.parse(d.toString().split('\n')[0]!).port)); });
  base = `http://127.0.0.1:${port}/`;
  browser = await chromium.launch({ channel: process.env.E2E_CHANNEL });
  const p = await open({ width: 1400, height: 900 });
  await p.locator('.card', { hasText: 'The Ashen Ascent' }).getByRole('button', { name: 'Open demo world' }).click();
  await expect(p.getByRole('heading', { name: 'The Ashen Ascent' })).toBeVisible();
  await p.context().close();
});
test.afterAll(async () => {
  await browser?.close();
  if (server.exitCode === null) { const done = new Promise((r) => server.once('exit', r)); server.kill(); await done; }
  rmSync(dataDir, { recursive: true, force: true });
});

test('keyboard only: every screen is reachable by Tab and every stop shows a focus indicator', async () => {
  const page = await open({ width: 1400, height: 900 });
  const report: string[] = [];
  for (const [label, hash] of SCREENS) {
    await visit(page, hash);
    const tabbable = await page.evaluate(() => [...document.querySelectorAll<HTMLElement>('a[href], button, input, select, textarea, [tabindex]:not([tabindex="-1"]), [contenteditable="true"]')]
      .filter((e) => !(e as HTMLButtonElement).disabled && e.getClientRects().length > 0 && getComputedStyle(e).visibility !== 'hidden' && !e.closest('[aria-hidden="true"], .cm-editor, .ProseMirror')).length);
    await page.evaluate(() => (document.activeElement as HTMLElement | null)?.blur());
    const seen = new Set<string>();
    for (let i = 0; i < tabbable + 12; i++) {
      await page.keyboard.press('Tab');
      const r = await page.evaluate(() => {
        const e = document.activeElement as HTMLElement | null;
        if (!e || e === document.body) return null;
        const cs = getComputedStyle(e);
        const outline = cs.outlineStyle !== 'none' && parseFloat(cs.outlineWidth) > 0;
        const shadow = cs.boxShadow !== 'none';
        const inEditor = !!e.closest('.cm-editor, .ProseMirror');
        const box = e.closest('.search-box'); // a search field shows its focus ring on the surrounding box
        const boxRing = !!box && getComputedStyle(box).outlineStyle !== 'none';
        const id = `${e.tagName}|${(e.getAttribute('aria-label') ?? e.textContent ?? '').trim().slice(0, 30)}|${Math.round(e.getBoundingClientRect().x)}|${Math.round(e.getBoundingClientRect().y)}`;
        return { id, visible: outline || shadow || inEditor || boxRing, name: id.split('|').slice(0, 2).join(' ') };
      });
      if (!r) continue;
      if (!r.visible) report.push(`${label}: no focus indicator on ${r.name}`);
      seen.add(r.id);
    }
    if (seen.size < Math.min(tabbable, 8)) report.push(`${label}: Tab reached only ${seen.size} of ${tabbable} controls (possible trap)`);
    // controls reachable by Tab, as a share of what is tabbable (some stay out because of roving focus or virtual lists)
    console.log(`keyboard ${label}: tabbable ${tabbable}, reached ${seen.size}`);
  }
  expect(report).toEqual([]);
  await page.context().close();
});

test('200% text size: no screen overflows sideways', async () => {
  const page = await open({ width: 1400, height: 900 });
  await page.addStyleTag({ content: 'html { font-size: 200% !important; } :root { --fs: 30px !important; }' });
  const bad: string[] = [];
  for (const [label, hash] of SCREENS) {
    await visit(page, hash);
    await page.addStyleTag({ content: 'html { font-size: 200% !important; } :root { --fs: 30px !important; }' });
    await page.waitForTimeout(200);
    const o = await overflow(page);
    if (o > 2) bad.push(`${label}: content is ${o}px wider than its area at 200% text`);
    if (process.env.SHOTS_DIR && ['dashboard', 'page', 'library'].includes(label)) { mkdirSync(process.env.SHOTS_DIR, { recursive: true }); await page.screenshot({ path: path.join(process.env.SHOTS_DIR, `text200-${label}.png`) }); }
  }
  expect(bad).toEqual([]);
  await page.context().close();
});

for (const [name, vp, dpr] of [['small 800x600', { width: 800, height: 600 }, 1], ['laptop 1366x768', { width: 1366, height: 768 }, 1], ['large 2560x1440', { width: 2560, height: 1440 }, 1], ['HiDPI 1440x900 @2x', { width: 1440, height: 900 }, 2]] as const) {
  test(`window size ${name}: no screen overflows sideways`, async () => {
    const page = await open(vp, dpr);
    const bad: string[] = [];
    for (const [label, hash] of SCREENS) {
      await visit(page, hash);
      await expect(page.getByRole('alert'), `${label} no crash screen`).toHaveCount(0);
      const o = await overflow(page);
      if (o > 2) bad.push(`${label}: ${o}px wider than its area`);
      if (process.env.SHOTS_DIR && ['dashboard', 'page'].includes(label)) { mkdirSync(process.env.SHOTS_DIR, { recursive: true }); await page.screenshot({ path: path.join(process.env.SHOTS_DIR, `size-${name.split(' ')[0]}-${label}.png`) }); }
    }
    expect(bad).toEqual([]);
    await page.context().close();
  });
}
