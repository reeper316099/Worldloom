import { test, expect, chromium, type Browser, type Page } from '@playwright/test';
import { spawn, type ChildProcess } from 'node:child_process';
import { readFileSync, mkdirSync } from 'node:fs';
import { createRequire } from 'node:module';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

/**
 * Component kit check: serves the dev-only gallery (apps/web/gallery.html, which never ships) with Vite and runs
 * axe on every component and state in all five skins, both themes, five world accents and both densities (plus Plain mode). Reduced motion is on so
 * animations cannot flake the contrast measurement. SHOTS_DIR also saves a screenshot of each combination.
 */
const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..');
const axeSource = readFileSync(createRequire(import.meta.url).resolve('axe-core/axe.min.js'), 'utf8');
const PORT = 5199;
let vite: ChildProcess;
let browser: Browser;
let page: Page;

test.beforeAll(async () => {
  vite = spawn('npx', ['vite', '--port', String(PORT), '--strictPort', '--host', '127.0.0.1'], { cwd: path.join(root, 'apps/web'), stdio: 'ignore', shell: process.platform === 'win32' });
  vite.once('error', (e) => { throw e; });
  for (let i = 0; i < 100; i++) { // wait until the dev server answers
    if (await fetch(`http://127.0.0.1:${PORT}/gallery.html`).then((r) => r.ok, () => false)) break;
    await new Promise((r) => setTimeout(r, 200));
  }
  browser = await chromium.launch({ channel: process.env.E2E_CHANNEL });
  page = await browser.newPage({ viewport: { width: 1500, height: 1000 }, reducedMotion: 'reduce' });
});
test.afterAll(async () => { await browser?.close(); vite?.kill(); });

const COMBOS: Array<[string, string, string, string]> = [];
for (const skin of ['prime', 'noir', 'blueprint', 'retro', 'paper']) for (const theme of ['dark', 'light']) for (const accent of ['default', 'ember', 'tide', 'rose', 'gold']) COMBOS.push([theme, accent, 'comfortable', skin]);
for (const theme of ['dark', 'light']) COMBOS.push([theme, 'default', 'compact', 'prime']);
for (const skin of ['prime', 'paper']) COMBOS.push(['dark', 'default', 'comfortable', skin + '&plain=1']);

for (const [theme, accent, density, skin] of COMBOS) {
  test(`gallery: ${skin} / ${theme} / ${accent} / ${density}`, async () => {
    await page.goto(`http://127.0.0.1:${PORT}/gallery.html?theme=${theme}&accent=${accent}&density=${density}&skin=${skin}`);
    await expect(page.getByRole('heading', { name: 'Component gallery' })).toBeVisible();
    await page.waitForTimeout(300);
    if (process.env.SHOTS_DIR) { mkdirSync(process.env.SHOTS_DIR, { recursive: true }); await page.screenshot({ path: path.join(process.env.SHOTS_DIR, `gallery-${skin}-${theme}-${accent}-${density}.png`), fullPage: true }); }
    await page.evaluate(axeSource);
    const bad = await page.evaluate(async () => {
      const res = await (window as unknown as { axe: { run: (c: Document, o: object) => Promise<{ violations: Array<{ id: string; impact: string; nodes: Array<{ html: string }> }> }> } }).axe.run(document, { runOnly: { type: 'tag', values: ['wcag2a', 'wcag2aa'] } });
      return res.violations.filter((v) => v.impact === 'serious' || v.impact === 'critical').map((v) => `${v.id} (${v.nodes.length}) ${v.nodes.slice(0, 3).map((n) => n.html.slice(0, 110)).join(' | ')}`);
    });
    expect(bad, 'a11y').toEqual([]);
  });
}
