# Metaphor map (Worldloom → Multiverse)

Rule: only real app concepts become multiverse things. Parity rows refer to the numbered rows in [../redesign/PARITY.md](../redesign/PARITY.md).

| Real thing in Worldloom | Multiverse name | Plain label | Flavor subtitle | Parity rows |
| --- | --- | --- | --- | --- |
| Library (all worlds, folders, categories, tags, search/sort) | **Nexus** | Worlds | "Every universe, one map" | 1, 2, 17 |
| A world (wiki) | **Universe** | the world's own name | category + page count | 2, 3 |
| A world's folder | **Cluster** | Folder | "A group of universes" | 1 |
| Locked (encrypted) world | **Sealed universe** | Locked | "Sealed until unlocked" | 10, 17 |
| World dashboard | **Universe home** | Overview | "Where you left off" | 3 |
| Page | **Entity** (keeps "page" in labels) | Page | the page type | 4, 5, 6 |
| Pinned pages on a dashboard (`featured`) | **Anchors** (per universe, gold star) | Pinned | "Anchors" | 3 |
| `[[links]]`, backlinks, relations inside a world | **Threads** | Links / Backlinks | "Threads" | 4, 7 |
| Graph | **Constellation** | Graph | "Threads of this universe" | 7 |
| Continuities (Web Novel vs Anime ...) | **Realities** inside a universe (the continuity picker) | Continuity | "Which reality are you reading?" | 12 |
| Compare continuities / tiers / compare many | Compare | Compare | "Side by side" | 4, 8 |
| Page history + restore | **Timeline** (linear; no branches, see below) | History | "Timeline" | 4, 5 |
| Timeline screen | **Chronicle** (to avoid clashing with page history) | Timeline | "The story in order" | 7 |
| Trees, Tiers, Tier lists | **Orbits / Ladders** only as subtitles | Trees, Tiers, Tier lists | unchanged | 7, 8 |
| Canon (continuities, sources, arcs), Types | **Constants of this universe** (subtitle only) | Canon, Types | "The rules here" | 9 |
| Import / Export, share, sync, encryption | **Gateways** (subtitle only) | Import / Export | "Bring things in or out" | 10 |
| Settings | **Constants** | Settings | "Constants" | 11 |
| Search + command palette | **Jump** | Search | "Jump anywhere" | 15 |
| Author / reader (spoiler) mode, progress | stays plain (it protects spoilers) | Author mode / Reader mode | none | 12 |
| Theme, density | Theme | Theme | none | 13 |
| About | **Origin**: no such screen exists today, so it is an Approval List item | About | "Origin" | none |
| Trash / Void | **dropped**: no page trash and no restore-from-backup in the UI (deleting a world saves a zip, but there is no way back inside the app) | n/a | n/a | none |
| Bridges between universes | **dropped**: worlds cannot link to each other, so a Bridges list would be invented | n/a | n/a | none |
| Branches | **dropped for history** (history is linear). Continuities are the real parallel versions, so they carry the "realities" idea instead | n/a | n/a | none |

## Skin assignment
Universes get a skin from a stable hash of the world's id. Real worlds change by user, so the two demo worlds are the only fixed examples:

| World | Skin (proposed) | Why |
| --- | --- | --- |
| The Ashen Ascent (demo) | Retro Future or Neon Noir (decided in Phase 2) | warm ember accent |
| Gloamreach Campaign (demo) | Blueprint or Watercolor Dusk (decided in Phase 2) | cool coast accent |
| Any other world | hash of id | stable between launches |

A world's own accent colour (a saved setting) stays: it becomes the skin's `--primary`, re-derived for contrast, so the skin changes texture, emblem and header while the accent the user picked still shows.

## What would need invented data (and is therefore not built)
Cross-universe bridges, a trash "Void", branching history, any "activity" glow beyond real last-edited time, and any global favorites (anchors are per universe).
