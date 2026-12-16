// Control inventory: records every interactive element (role + accessible name) on every screen of a build,
// so two builds can be diffed to prove no feature was lost in a redesign. Demo worlds only.
// Usage:  node scripts/control-inventory.cjs <server-binary> <starters-dir> <out.json>
//         node scripts/control-inventory.cjs --diff <before.json> <after.json>
const fs = require('fs'), os = require('os'), path = require('path');

if (process.argv[2] === '--diff') {
  const a = JSON.parse(fs.readFileSync(process.argv[3], 'utf8')), b = JSON.parse(fs.readFileSync(process.argv[4], 'utf8'));
  let ta = 0, tb = 0;
  for (const k of Object.keys(a)) {
    const sa = new Set(a[k]), sb = new Set(b[k] || []);
    ta += sa.size; tb += sb.size;
    const removed = [...sa].filter((x) => !sb.has(x)), added = [...sb].filter((x) => !sa.has(x));
    console.log(`${k}: before ${sa.size}, after ${sb.size}, removed ${removed.length}, added ${added.length}`);
    removed.forEach((r) => console.log('   - ' + r)); added.forEach((r) => console.log('   + ' + r));
  }
  console.log(`total: before ${ta}, after ${tb}`);
  process.exit(0);
}

const { chromium } = require('@playwright/test');
const { spawn } = require('child_process');
(async () => {
  const [bin, starters, out] = process.argv.slice(2);
  const data = fs.mkdtempSync(path.join(os.tmpdir(), 'wl-inv-'));
  const TOKEN = 'inv';
  const srv = spawn(bin, ['-data', data, '-port', '0', '-token', TOKEN, '-starters', starters], { stdio: ['ignore', 'pipe', 'inherit'] });
  const port = await new Promise((r) => srv.stdout.once('data', (d) => r(JSON.parse(d.toString().split('\n')[0]).port)));
  const b = await chromium.launch({ channel: process.env.E2E_CHANNEL || undefined });
  const page = await b.newPage({ viewport: { width: 1600, height: 1000 }, reducedMotion: 'reduce' });
  await page.addInitScript((t) => { window.worldloom = { baseUrl: '', token: t }; }, TOKEN);
  const base = `http://127.0.0.1:${port}/`;
  const W = 'the-ashen-ascent';
  await page.goto(base);
  await page.locator('.card', { hasText: 'The Ashen Ascent' }).getByRole('button', { name: 'Open demo world' }).click();
  await page.getByRole('heading', { name: 'The Ashen Ascent' }).waitFor();
  const SCREENS = { library: '#/', settings: '#/settings', dashboard: `#/w/${W}`, page: `#/w/${W}/p/kael-marrow`, edit: `#/w/${W}/p/kael-marrow/edit`, compare1: `#/w/${W}/p/kael-marrow/compare`, new: `#/w/${W}/new`, search: `#/w/${W}/search?q=ember`, timeline: `#/w/${W}/timeline`, graph: `#/w/${W}/graph`, tree: `#/w/${W}/tree`, tiers: `#/w/${W}/tiers`, compare: `#/w/${W}/compare`, boards: `#/w/${W}/boards`, canon: `#/w/${W}/canon`, types: `#/w/${W}/types`, data: `#/w/${W}/data` };
  const res = {};
  for (const [k, h] of Object.entries(SCREENS)) {
    await page.goto(base + h); await page.reload(); await page.waitForTimeout(900);
    res[k] = await page.evaluate(() => {
      const name = (e) => (e.getAttribute('aria-label') || e.getAttribute('title') || (e.labels && e.labels[0] && e.labels[0].textContent) || e.textContent || e.getAttribute('placeholder') || e.getAttribute('value') || '').replace(/\s+/g, ' ').trim().slice(0, 60);
      const els = [...document.querySelectorAll('a[href], button, input, select, textarea, [role=button], [role=tab], [role=option]')].filter((e) => !e.closest('[aria-hidden=true]'));
      return [...new Set(els.map((e) => `${e.tagName.toLowerCase()}${e.type && e.tagName === 'INPUT' ? ':' + e.type : ''} | ${name(e)}`))].sort();
    });
  }
  fs.writeFileSync(out, JSON.stringify(res, null, 1));
  await b.close(); srv.kill(); await new Promise((r) => setTimeout(r, 800)); try { fs.rmSync(data, { recursive: true, force: true }); } catch {}
})();
