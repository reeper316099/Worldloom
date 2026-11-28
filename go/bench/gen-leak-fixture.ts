// Exports the starter-world leak definitions (secrets + gated pages) for the Go leak suite.
import { writeFileSync } from 'node:fs';
import { SERIES } from '../../starter-worlds/src/series';
import { CAMPAIGN } from '../../starter-worlds/src/campaign';

const out = [SERIES, CAMPAIGN].map((d) => ({
  slug: d.slug,
  world: { sources: d.world.sources.map((s) => s.id), arcs: d.world.arcs.map((a) => a.id), tierSystems: d.world.tierSystems.map((t) => t.id), continuities: d.world.continuities.map((c) => c.id) },
  pages: d.pages.map((p) => ({ type: p.type, title: p.title, gated: !!p.reveal, dmOnly: !!p.dmOnly })),
  spoilerSecrets: d.spoilerSecrets, secrets: d.secrets, eventSecrets: d.eventSecrets ?? [],
}));
writeFileSync(process.argv[2]!, JSON.stringify(out, null, 1) + '\n');
