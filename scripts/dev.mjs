// Development: the Go API server (fixed dev token/port, ./.dev-data) plus Vite with hot reload for the UI.
// (Node is only needed for this hot-reload loop; building and running the app needs Go only.)
import { spawn, execFileSync } from 'node:child_process';
import net from 'node:net';

await new Promise((resolve) => {
  const probe = net.createServer().once('error', (e) => {
    if (e.code === 'EADDRINUSE') { console.error('\n[worldloom] Port 4777 is already in use: another dev session is running. Stop it first.\n'); process.exit(1); }
    resolve();
  }).once('listening', () => probe.close(resolve)).listen(4777, '127.0.0.1');
});
const exe = process.platform === 'win32' ? 'worldloom-server.exe' : 'worldloom-server';
execFileSync('go', ['build', '-o', `bin/${exe}`, './cmd/worldloom-server'], { cwd: 'go', stdio: 'inherit' });
const run = (cmd, args, cwd) => spawn(cmd, args, { stdio: 'inherit', cwd, shell: process.platform === 'win32' });
const api = run(`go/bin/${exe}`, ['-data', process.env.WORLDLOOM_DATA_DIR ?? '.dev-data', '-port', '4777', '-token', 'dev-token', '-starters', 'starter-worlds']);
const web = run('npx', ['vite'], 'apps/web');
const stop = () => { api.kill(); web.kill(); process.exit(0); };
process.on('SIGINT', stop); process.on('SIGTERM', stop);
api.on('exit', stop); web.on('exit', stop);
