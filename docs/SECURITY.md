# Security

- **No network.** The only optional exception is the Lorekeeper link (see PRIVACY_AND_SYNC.md): off by default and limited to loopback addresses by the server. The page's CSP allows connections only to its own origin; nothing remote is loaded. There is no telemetry, update check or remote font/CDN.
- **Desktop shell.** The Wails app serves the UI and API in-process through its asset handler: **no TCP port is opened**. The page has no Node or file-system access; the only bridge is a few Go bindings (the API config, folder pickers, reveal data folder) and menu events.
- **API.** Every `/api` route requires a per-launch random bearer token (constant-time compare; a query token is accepted only for SSE, long-poll and asset GETs). The standalone `worldloom-server` binds `127.0.0.1` only. Every request body is validated; errors use one shape with a request id; logs never contain page content or query strings.
- **UI delivery.** Served same-origin with `default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data: blob:; connect-src 'self'; object-src 'none'; frame-ancestors 'none'` (no `unsafe-eval`); static file serving is traversal-safe.
- **Content.** Markdown is sanitized (no raw HTML, filtered protocols). Uploaded images are content-addressed, size-limited, type-sniffed by magic bytes; SVGs with scripts, external references, DOCTYPE/entities or `<use>/<image>` are rejected; assets are served with a sandboxing CSP and `nosniff`. Asset names are validated, never joined from user input.
- **Build supply chain.** The UI build (`go/cmd/webbuild`) downloads only https tarballs listed in `package-lock.json`, verifies each against its integrity hash, and fails if anything in the bundle came from outside that verified set.
- **Files.** Atomic writes, per-file mutex, quarantine + backup restore for corrupt files, zip backups before launch (>6 h), imports, bulk deletes and world deletion. Backup restore rejects path traversal.
- **Spoilers are a privacy boundary inside the app:** see SPOILERS.md; enforced and tested server-side.

Reporting: open an issue, or contact the maintainers privately for sensitive findings. Not yet audited; unsigned builds (see README).

- **Encryption at rest** (opt-in per world): AES-256-GCM with scrypt-wrapped data keys; see PRIVACY_AND_SYNC.md for scope and limits.
