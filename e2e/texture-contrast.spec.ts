import { test, expect, chromium, type Browser, type Page } from '@playwright/test';
import { spawn, type ChildProcess } from 'node:child_process';
import { mkdtempSync, rmSync } from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

/**
 * Contrast measured from real pixels. axe cannot measure text over gradients (it reports them as "incomplete"), so for the
 * areas where textures and gradients exist (Continue panel, screen headers, banners, cards) this hides every glyph, takes a
 * screenshot, and measures the worst contrast between each text colour and the pixels actually behind its box.
 * Needs 4.5:1 everywhere (3:1 for text 24px and up).
 */
const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..');
const dataDir = mkdtempSync(path.join(os.tmpdir(), 'wl-e2e-tex-'));
const W = 'the-ashen-ascent';
const TOKEN = 'e2e-' + Math.random().toString(36).slice(2);
const bin = path.join(root, 'go', 'bin', process.platform === 'win32' ? 'worldloom-server.exe' : 'worldloom-server');
let browser: Browser; let server: ChildProcess; let page: Page; let base = '';
const SKINS = ['prime', 'noir', 'blueprint', 'retro', 'paper'];
const SCREENS: Array<[string, string]> = [['nexus', '#/'], ['home', `#/w/${W}`], ['page', `#/w/${W}/p/kael-marrow`], ['timeline', `#/w/${W}/timeline`], ['settings', '#/settings'], ['types', `#/w/${W}/types`]];
const AREAS = '.continue, .page-head, .page-hero, .home-banner, .uni-card, .orbit, .band, .infobox-title';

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

test('text over textures, gradients and glass keeps its contrast, measured on pixels, in every skin and theme', async () => {
  test.setTimeout(600_000);
  let measured = 0; let lowest = 99; let lowestAt = '';
  const fails: string[] = [];
  for (const [label, hash] of SCREENS) {
    await page.goto(base + hash); await page.reload();
    await page.locator('#main').waitFor(); await page.waitForTimeout(500);
    for (const theme of ['dark', 'light']) for (const skin of SKINS) {
      await page.evaluate(([t, s]) => { document.documentElement.dataset.theme = t; document.documentElement.dataset.skin = s; }, [theme, skin]);
      await page.waitForTimeout(60);
      // 1. every text-bearing element inside a decorated area: where it is, what colour, how big
      const items = await page.evaluate((areas) => {
        const out: Array<{ x: number; y: number; w: number; h: number; c: string; big: boolean; t: string }> = [];
        for (const el of document.querySelectorAll(areas)) {
          for (const n of [el, ...el.querySelectorAll('*')]) {
            const cs = getComputedStyle(n);
            if (cs.visibility === 'hidden') continue;
            for (const tn of [...n.childNodes].filter((c) => c.nodeType === 3 && (c.textContent ?? '').trim())) {
              const range = document.createRange(); range.selectNodeContents(tn);
              for (const r of range.getClientRects()) { // one box per line of text: only where glyphs are
                if (r.width < 2 || r.height < 2 || r.bottom < 0 || r.top > innerHeight || r.right > innerWidth) continue;
                out.push({ x: r.x, y: r.y, w: r.width, h: r.height, c: cs.color, big: parseFloat(cs.fontSize) >= 24 || (parseFloat(cs.fontSize) >= 18.66 && Number(cs.fontWeight) >= 700), t: (tn.textContent ?? '').trim().slice(0, 24) });
              }
            }
          }
        }
        return out;
      }, AREAS);
      if (!items.length) continue;
      // 2. hide all glyphs, photograph the page, and read the pixels behind each box
      await page.addStyleTag({ content: '#root, #root * { color: transparent !important; -webkit-text-fill-color: transparent !important; text-shadow: none !important; } #root svg * { stroke: transparent !important; }' }).then(async (h) => {
        const png = (await page.screenshot()).toString('base64');
        const res = await page.evaluate(async ({ png, items }) => {
          const img = new Image(); img.src = 'data:image/png;base64,' + png; await img.decode();
          const cv = document.createElement('canvas'); cv.width = img.width; cv.height = img.height; const g = cv.getContext('2d')!; g.drawImage(img, 0, 0);
          const k = img.width / innerWidth;
          const lum = (r: number, gg: number, b: number) => { const f = (v: number) => { v /= 255; return v <= 0.03928 ? v / 12.92 : ((v + 0.055) / 1.055) ** 2.4; }; return 0.2126 * f(r) + 0.7152 * f(gg) + 0.0722 * f(b); };
          return items.map((it) => {
            const m = /rgba?\((\d+), (\d+), (\d+)/.exec(it.c) ?? ['', '0', '0', '0'];
            const lt = lum(+m[1]!, +m[2]!, +m[3]!);
            const x = Math.max(0, Math.floor(it.x * k)); const y = Math.max(0, Math.floor(it.y * k));
            const w = Math.max(1, Math.min(img.width - x, Math.floor(it.w * k))); const hh = Math.max(1, Math.min(img.height - y, Math.floor(it.h * k)));
            const d = g.getImageData(x, y, w, hh).data; let worst = 99;
            for (let i = 0; i < d.length; i += 4) { const lb = lum(d[i]!, d[i + 1]!, d[i + 2]!); const r = (Math.max(lt, lb) + 0.05) / (Math.min(lt, lb) + 0.05); if (r < worst) worst = r; }
            return { worst, big: it.big, t: it.t };
          });
        }, { png, items });
        await h.evaluate((s) => s.remove());
        for (const r of res) {
          measured++;
          const need = r.big ? 3 : 4.5;
          if (r.worst < lowest) { lowest = r.worst; lowestAt = `${label}/${skin}/${theme} "${r.t}"`; }
          if (r.worst < need) fails.push(`${label}/${skin}/${theme} "${r.t}" ${r.worst.toFixed(2)} (needs ${need})`);
        }
      });
    }
  }
  console.log(`texture contrast: ${measured} text boxes measured on real pixels; lowest ${lowest.toFixed(2)}:1 at ${lowestAt}`);
  expect(fails.slice(0, 25), `${fails.length} failing text boxes`).toEqual([]);
});
