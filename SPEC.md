# `wingmint` CLI Specification

## Overview

`wingmint` is the single-binary Go CLI for Wingmint flying clubs — built for both human club admins/pilots and unattended AI agents. It speaks HTTPS exclusively to `/api/v1/*` using club-scoped Bearer API keys (`wm_pk_live_…` personal keys or `wm_sk_live_…` service keys).

## Design Principles

- **Stdout = data, stderr = diagnostics.** Human tables, JSON, or TSV go to `stdout`. Prompts, progress, hints, colorized status, and errors go to `stderr` (or structured JSON error to `stderr` when `--json` is set).
- **Zero CGO (`CGO_ENABLED=0`).** Pure Go binary targeting macOS, Linux, and Windows with minimal boring dependencies.
- **Safe unattended execution.** Every write supports `--dry-run` (`-n`) and `Idempotency-Key` (auto-UUIDv4 if omitted). Destructive actions (`reservations cancel`) require `--force`/`--yes` in `--no-input` / non-TTY mode.
- **Untrusted input & response hygiene.** Resource IDs reject control characters, `..`, `/`, `\`, `?`, `#`, and `%`. Remote strings are sanitized of ANSI escape sequences and control characters before human/plain output. Bearer tokens are never written to config, logs, or output.

## Authentication Precedence

1. `--access-token` flag (explicit per-invocation override)
2. `WINGMINT_TOKEN` environment variable
3. OS Keychain (`wingmint-cli` service via `go-keyring`)
4. Encrypted file keyring fallback (`<user-config-dir>/wingmint/tokens/<profile>.enc`, mode `0600`, AES-256-GCM + PBKDF2-SHA256; forced via `WINGMINT_KEYRING_BACKEND=file` for headless hosts and hermetic tests)

Non-secret profile metadata (club slug, base URL, default profile) lives in `<user-config-dir>/wingmint/config.json` (`~/Library/Application Support/wingmint/` on macOS, `~/.config/wingmint/` on Linux, overridable via `WINGMINT_CONFIG_DIR`).

Each profile stores one versioned record containing the API key and the origin verified by a successful login. Stored keys require the same scheme, host and effective port. An explicit key applies to the selected origin for that command. The CLI blocks cross-origin redirects, including during login. An older key without a verified origin requires a [one-time login](skills/wingmint/SKILL.md#upgrade-an-existing-profile) (exit 4).

## Output Modes

| Mode             | Flags                          | Behavior                                                                                   |
| ---------------- | ------------------------------ | ------------------------------------------------------------------------------------------ |
| Human (default)  | _(none)_                       | Aligned table with TTY color (suppressed by `--no-color` or `NO_COLOR`)                    |
| JSON             | `--json`, `-j`, `--machine`    | Stable flat/structured JSON on stdout; auto-enabled when piped with `WINGMINT_AUTO_JSON=1` |
| Plain            | `--plain`, `-p`, `--tsv`       | Tab-separated values, no color                                                             |
| Results only     | `--results-only`               | Unwraps `{ "object": "list", "data": [...] }` to `[...]`                                   |
| Field projection | `--select a,b`, `--fields a,b` | Projects objects/arrays to requested fields (dot paths supported)                          |
| Quiet            | `--quiet`, `-q`                | Suppresses non-error stderr hints and status lines                                         |

## Exit Codes

Exposed via `wingmint exit-codes --json` and `wingmint schema exit-codes --json`:

| Code | Name            | Meaning                                                      |
| ---- | --------------- | ------------------------------------------------------------ |
| `0`  | `success`       | Operation completed successfully                             |
| `1`  | `error`         | General error                                                |
| `2`  | `usage`         | Invalid usage, flags, or API validation error (`400`, `422`) |
| `3`  | `empty`         | Query/list returned zero results                             |
| `4`  | `auth_required` | Missing, invalid, or revoked API key (`401`)                 |
| `5`  | `not_found`     | Resource not found (`404`)                                   |
| `6`  | `forbidden`     | Permission denied or inactive membership (`403`)             |
| `7`  | `rate_limited`  | Rate limit exceeded (`429`)                                  |
| `8`  | `retryable`     | Transient server/network error (`5xx`, timeout)              |
| `9`  | `domain_error`  | Domain conflict or booking gate block (`409`)                |
| `10` | `config_error`  | Local config or keyring error                                |

## Command Tree (Noun-Verb)

- `wingmint auth login [--profile <name>] [--base-url <url>] [--token-stdin]`
- `wingmint auth status`
- `wingmint auth logout [--profile <name>]`
- `wingmint auth list`
- `wingmint club show`
- `wingmint aircraft list [--status <status>] [--limit <n>] [--all]`
- `wingmint aircraft get <id>`
- `wingmint members list [--status <status>] [--role <role>] [--instructor <true|false>] [-s/--query <search>] [--limit <n>] [--all]`
- `wingmint members get <id>`
- `wingmint reservations list [--status <status>] [--aircraft-id <id> | --tail <tail>] [--member-id <id> | --pilot <query>] [--from <time>] [--to <time>] [--limit <n>] [--all]`
- `wingmint reservations get <id>`
- `wingmint reservations create (--aircraft-id <id> | --tail <tail>) [--member-id <id> | --pilot <query>] [--instructor-id <id> | --instructor <query>] --start <time> --end <time> --purpose <purpose> [--notes <text>] [--dry-run] [--idempotency-key <key>]`
- `wingmint reservations update <id> [--aircraft-id <id> | --tail <tail>] [--instructor-id <id> | --instructor <query> | --clear-instructor] [--start <time>] [--end <time>] [--purpose <purpose>] [--notes <text>] [--dry-run] [--idempotency-key <key>]`
- `wingmint reservations cancel <id> [--reason <text>] [--dry-run] [--force] [--idempotency-key <key>]`
- `wingmint flights list [--aircraft-id <id> | --tail <tail>] [--pilot-member-id <id> | --pilot <query>] [--limit <n>] [--all]`
- `wingmint flights get <id>`
- `wingmint flights log (--aircraft-id <id> | --tail <tail>) [--reservation-id <id>] --date <YYYY-MM-DD> [--hobbs-out <n>] [--hobbs-in <n>] [--tach-out <n>] [--tach-in <n>] [--deviation-note <text>] [--dry-run] [--idempotency-key <key>]`
- `wingmint flights update <id> (--aircraft-id <id> | --tail <tail>) --date <YYYY-MM-DD> [--hobbs-out <n>] [--hobbs-in <n>] [--tach-out <n>] [--tach-in <n>] [--dry-run] [--idempotency-key <key>]`
- `wingmint maintenance inspections list [--aircraft-id <id> | --tail <tail>] [--limit <n>] [--all]`
- `wingmint maintenance inspections get <id>`
- `wingmint maintenance squawks list [--aircraft-id <id> | --tail <tail>] [--status <open|resolved>] [--hazardous <true|false>] [--limit <n>] [--all]`
- `wingmint maintenance squawks get <id>`
- `wingmint maintenance squawks create (--aircraft-id <id> | --tail <tail>) --title <text> [--description <text>] [--origin <origin>] [--hazardous] [--dry-run] [--idempotency-key <key>]`
- `wingmint maintenance squawks resolve <id> [--notes <text>] [--dry-run] [--force] [--idempotency-key <key>]`
- `wingmint schema [command]` (including `wingmint schema exit-codes`)
- `wingmint exit-codes`
- `wingmint version`
